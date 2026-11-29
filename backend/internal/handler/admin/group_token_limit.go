package admin

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"

	"github.com/Wei-Shaw/sub2api/internal/service"
)

type optionalTokenLimitField struct {
	set   bool
	value *int64
}

func (f *optionalTokenLimitField) UnmarshalJSON(data []byte) error {
	f.set = true
	f.value = nil
	trimmed := bytes.TrimSpace(data)
	if bytes.Equal(trimmed, []byte("null")) {
		return nil
	}
	text := string(trimmed)
	if len(trimmed) > 0 && trimmed[0] == '"' {
		if err := json.Unmarshal(trimmed, &text); err != nil {
			return err
		}
		text = strings.TrimSpace(text)
		if text == "" {
			return nil
		}
	}
	number, err := strconv.ParseInt(text, 10, 64)
	if err != nil || number < 0 || number > service.MaxSubscriptionTokenLimit {
		return fmt.Errorf("token limit must be an integer between 0 and %d", service.MaxSubscriptionTokenLimit)
	}
	f.value = &number
	return nil
}

func (f optionalTokenLimitField) ToServiceInput() *int64 {
	if !f.set {
		return nil
	}
	if f.value != nil {
		return f.value
	}
	unlimited := int64(-1)
	return &unlimited
}
