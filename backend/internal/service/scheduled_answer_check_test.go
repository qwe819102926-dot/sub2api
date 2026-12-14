package service

import "testing"

func TestExtractScheduledAnswer(t *testing.T) {
	tests := []struct {
		name string
		text string
		want string
	}{
		{"explanation first", "先比较 20 和 21 的情况。\n\n**最终答案：２１ 颗糖果。**", "21"},
		{"explanation after", "最少要摸出 **21 颗**：选 9 颗和 12 颗。\n理由如下……", "21"},
		{"natural conclusion", "因此，至少需要取出21颗糖果才能保证配成一对。", "21"},
		{"incorrect answer with correct intermediate", "假设拿到 21 颗，仍有反例。\n所以，最少需要取出 29 个。", "29"},
		{"final answer outweighs intermediate conclusion", "答案：21\n重新核对后，前面漏了一种情况。\n最终答案：29", "29"},
		{"only intermediate numbers", "先拿 21 个，再看第 22 个的情况。", ""},
		{"conflicting conclusions", "最终答案：21\n最终答案：29", ""},
		{"unsupported range", "最终答案：21 或 29", ""},
		{"not an integer", "最终答案：21.5", ""},
		{"no answer", "", ""},
		{"standalone answer", "21 个", "21"},
		{"zero answer", "最终答案：000", "0"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := extractScheduledAnswer(tt.text); got != tt.want {
				t.Fatalf("extracted %q, want %q", got, tt.want)
			}
		})
	}
}

func TestValidateScheduledAnswerPlan(t *testing.T) {
	health := &ScheduledTestPlan{AutoRecover: true}
	if err := validateScheduledAnswerPlan(health); err != nil || !health.AutoRecover {
		t.Fatalf("existing health-check plan changed: %v", err)
	}
	plan := &ScheduledTestPlan{ModelID: "model", Prompt: " question ", ExpectedAnswer: " ２１ ", AutoRecover: true}
	if err := validateScheduledAnswerPlan(plan); err != nil {
		t.Fatal(err)
	}
	if plan.Prompt != "question" || plan.ExpectedAnswer != "21" || plan.AutoRecover {
		t.Fatalf("unexpected answer-check settings: %+v", plan)
	}
	plan.ExpectedAnswer = ""
	if err := validateScheduledAnswerPlan(plan); err == nil {
		t.Fatal("accepted a question without a standard answer")
	}
}
