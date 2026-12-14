package service

import (
	"regexp"
	"strconv"
	"strings"
)

const scheduledAnswerInstruction = "\n\n可以先解释推导过程。请在最后一行单独写出最终答案，格式为「最终答案：整数」，其中整数替换为你算出的数字。"

var (
	scheduledAnswerDigits = strings.NewReplacer("０", "0", "１", "1", "２", "2", "３", "3", "４", "4",
		"５", "5", "６", "6", "７", "7", "８", "8", "９", "9")
	scheduledAnswerMarkdown   = strings.NewReplacer("**", "", "__", "", "`", "", "$", "", "\\boxed{", "", "}", "")
	scheduledAnswerFinal      = regexp.MustCompile(`(?im)^(?:最终答案|final answer)[ \t]*(?:[:：=]|是|为|is)[ \t]*([0-9]+)` + scheduledAnswerEnding)
	scheduledAnswerConclusion = regexp.MustCompile(`(?im)^(?:(?:所以|因此|综上(?:所述)?)[，,:： ]*)?(?:答案|结论|answer|(?:最少|至少)(?:需要|要|需)?(?:取出|摸出|抽取|拿出)?)[ \t]*(?:[:：=]|是|为|is)?[ \t]*([0-9]+)` + scheduledAnswerEnding)
	scheduledAnswerStandalone = regexp.MustCompile(`^([0-9]+)` + scheduledAnswerUnits + `[。.!！]?$`)
)

const scheduledAnswerUnits = `[ \t]*(?:[个颗粒枚](?:糖果?)?|pieces?|candies)?[ \t]*`
const scheduledAnswerEnding = scheduledAnswerUnits + `(?:[。！!：:]|\.(?:[ \t]|$)|[，,]?[ \t]*(?:因为|才能保证|就能保证|即可保证)|$)`

func normalizeScheduledAnswerNumber(answer string) string {
	digits := scheduledAnswerDigits.Replace(strings.TrimSpace(answer))
	if digits == "" || strings.Trim(digits, "0123456789") != "" {
		return ""
	}
	value, err := strconv.ParseUint(digits, 10, 64)
	if err != nil {
		return ""
	}
	return strconv.FormatUint(value, 10)
}

func extractScheduledAnswer(response string) string {
	text := scheduledAnswerDigits.Replace(scheduledAnswerMarkdown.Replace(response))
	lines := strings.Split(strings.TrimSpace(text), "\n")
	for i, line := range lines {
		lines[i] = strings.TrimSpace(strings.TrimLeft(strings.TrimSpace(line), "#>"))
	}
	text = strings.Join(lines, "\n")
	for _, pattern := range []*regexp.Regexp{scheduledAnswerFinal, scheduledAnswerConclusion} {
		matches := pattern.FindAllStringSubmatch(text, -1)
		if len(matches) == 0 {
			continue
		}
		answer := normalizeScheduledAnswerNumber(matches[0][1])
		for _, match := range matches[1:] {
			if normalizeScheduledAnswerNumber(match[1]) != answer {
				return ""
			}
		}
		return answer
	}
	// A stand-alone numeric reply is also valid. Ignore intermediate numbers.
	if match := scheduledAnswerStandalone.FindStringSubmatch(lines[len(lines)-1]); match != nil {
		return normalizeScheduledAnswerNumber(match[1])
	}
	return ""
}
