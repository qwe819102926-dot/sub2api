package handler

import (
	"bytes"
	"math"
	"net/http"
	"strings"

	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
	"github.com/tidwall/gjson"
)

// GatewayPublicErrors runs inside the ops recorder so the captured client body
// matches the wire response. Upstream diagnostics are stored separately.
func GatewayPublicErrors(maxLineSize int) gin.HandlerFunc {
	const defaultLimit = 500 * 1024 * 1024
	maxFrameSize := defaultLimit
	if maxLineSize > 0 && maxLineSize <= math.MaxInt-4096 {
		maxFrameSize = maxLineSize + 4096
	}
	return func(c *gin.Context) {
		original := c.Writer
		writer := &gatewayPublicErrorWriter{ResponseWriter: original, context: c, maxFrameSize: maxFrameSize}
		c.Writer = writer
		defer func() { c.Writer = original }()
		c.Next()
		if len(writer.pending) > 0 {
			_, _ = writer.writeEvent(writer.pending)
		}
	}
}

type gatewayPublicErrorWriter struct {
	gin.ResponseWriter
	context       *gin.Context
	pending       []byte
	maxFrameSize  int
	discardedHTTP bool
	streamErr     error
}

func (w *gatewayPublicErrorWriter) Unwrap() http.ResponseWriter { return w.ResponseWriter }

func (w *gatewayPublicErrorWriter) WriteString(text string) (int, error) {
	return w.Write([]byte(text))
}

func (w *gatewayPublicErrorWriter) Write(body []byte) (int, error) {
	if len(body) == 0 {
		return w.ResponseWriter.Write(body)
	}
	if w.discardedHTTP {
		return len(body), nil
	}
	if w.streamErr != nil {
		return 0, w.streamErr
	}
	header := w.Header()
	status := w.Status()
	contentType := header.Get("Content-Type")
	if status < 400 && strings.HasPrefix(contentType, "text/event-stream") {
		header.Del("Content-Length")
		return w.writeSSE(body)
	}
	if status < 400 && !strings.Contains(contentType, "json") {
		return w.ResponseWriter.Write(body)
	}
	upstreamStatus := w.context.GetInt(service.OpsUpstreamStatusCodeKey)
	diagnostic := w.context.GetString(service.OpsUpstreamErrorMessageKey)
	if event := lastGatewayUpstreamError(w.context); upstreamStatus == 0 && event != nil {
		upstreamStatus, diagnostic = event.UpstreamStatusCode, event.Message
	}
	err := gjson.GetBytes(body, "error")
	hasError := err.IsObject() || err.Type == gjson.String
	errorType := err.Get("type").String()
	imageTaskPoll := strings.HasSuffix(w.context.FullPath(), "/images/tasks/:task_id")
	museTaskPoll := w.context.GetBool(museVideoTaskStatusContextKey)
	if status >= 500 || (status >= 400 && upstreamStatus > 0) || errorType == "upstream_error" ||
		(status < 400 && hasError && !imageTaskPoll && !museTaskPoll) {
		if diagnostic == "" && hasError {
			service.SetOpsUpstreamError(w.context, upstreamStatus, service.ExtractUpstreamErrorMessage(body), "")
		}
		filterGatewayErrorHeaders(header)
		w.discardedHTTP = true
		_, err := w.ResponseWriter.Write(service.PublicGatewayHTTPError(w.context.FullPath(), status, body, diagnostic))
		if err != nil {
			return 0, err
		}
		return len(body), nil
	}
	return w.ResponseWriter.Write(body)
}

func lastGatewayUpstreamError(c *gin.Context) *service.OpsUpstreamErrorEvent {
	value, _ := c.Get(service.OpsUpstreamErrorsKey)
	events, _ := value.([]*service.OpsUpstreamErrorEvent)
	if len(events) == 0 {
		return nil
	}
	return events[len(events)-1]
}

func filterGatewayErrorHeaders(header http.Header) {
	for key := range header {
		switch http.CanonicalHeaderKey(key) {
		case "Access-Control-Allow-Origin", "Access-Control-Allow-Credentials", "Access-Control-Expose-Headers",
			"Vary", "X-Client-Request-Id", "X-Content-Type-Options", "X-Frame-Options", "Cache-Control", "X-Video-Task-Id",
			"Strict-Transport-Security", "Content-Security-Policy", "Referrer-Policy", "Permissions-Policy":
			continue
		case "Retry-After":
			if isSafeRetryAfter(header.Get(key)) {
				continue
			}
		}
		delete(header, key)
	}
	header.Set("Content-Type", "application/json; charset=utf-8")
}

func (w *gatewayPublicErrorWriter) writeSSE(body []byte) (int, error) {
	consumed := len(body)
	if len(w.pending) != 0 {
		body = append(w.pending, body...)
		w.pending = nil
	}
	// Wait for the empty line that terminates an SSE event. Every field is
	// available for classification even when Gin writes it in several chunks.
	start, lineStart := 0, 0
	for line := range bytes.Lines(body) {
		lineStart += len(line)
		if !bytes.Equal(line, []byte("\n")) && !bytes.Equal(line, []byte("\r\n")) {
			continue
		}
		if _, err := w.writeEvent(body[start:lineStart]); err != nil {
			w.streamErr = err
			return 0, err
		}
		start = lineStart
	}
	if len(body)-start > w.maxFrameSize {
		w.streamErr = http.ErrContentLength
		return 0, w.streamErr
	}
	w.pending = append(w.pending, body[start:]...)
	return consumed, nil
}

func (w *gatewayPublicErrorWriter) writeEvent(frame []byte) (int, error) {
	var event string
	var payload []byte
	var joined bytes.Buffer
	for line := range bytes.Lines(frame) {
		line = bytes.TrimRight(line, "\r\n")
		if field, value, ok := bytes.Cut(line, []byte(":")); ok {
			value = bytes.TrimPrefix(value, []byte(" "))
			switch string(field) {
			case "event":
				event = string(value)
			case "data":
				if payload == nil {
					payload = value
					continue
				}
				if joined.Len() == 0 {
					_, _ = joined.Write(payload) // bytes.Buffer writes never return an error.
				}
				_ = joined.WriteByte('\n')
				_, _ = joined.Write(value)
			}
		}
	}
	if joined.Len() > 0 {
		payload = joined.Bytes()
	}
	replacement, isError := service.PublicGatewayStreamError(payload, event)
	if !isError {
		return w.ResponseWriter.Write(frame)
	}
	if w.context.GetString(service.OpsUpstreamErrorMessageKey) == "" && lastGatewayUpstreamError(w.context) == nil {
		service.SetOpsUpstreamError(w.context, 0, service.ExtractUpstreamErrorMessage(payload), "")
	}
	var output bytes.Buffer
	switch event {
	case "error", "response.failed":
		_, _ = output.WriteString("event: " + event + "\n")
	}
	_, _ = output.WriteString("data: ")
	_, _ = output.Write(replacement)
	_, _ = output.WriteString("\n\n")
	return w.ResponseWriter.Write(output.Bytes())
}
