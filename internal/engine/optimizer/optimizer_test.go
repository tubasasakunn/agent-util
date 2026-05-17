package optimizer

import (
	"context"
	"strings"
	"testing"

	"ai-agent/internal/bench"
)

// stubEvaluator は prompt の長さでスコアを返す (テスト用)。
// 長い prompt ほど高スコアになるので、AppendFewShot のような prompt-長を増やす
// strategy が勝つはず。
type stubEvaluator struct{}

func (s *stubEvaluator) Evaluate(_ context.Context, prompt string, cases []bench.Case) ([]bench.CaseResult, error) {
	score := float64(len(prompt)) / 1000.0
	if score > 1.0 {
		score = 1.0
	}
	results := make([]bench.CaseResult, len(cases))
	for i, c := range cases {
		results[i] = bench.CaseResult{Case: c, Score: score, Passed: score >= 0.8}
	}
	return results, nil
}

func TestSimpleOptimizer_Compile_NoEvaluator(t *testing.T) {
	opt := NewSimpleOptimizer(nil)
	result, err := opt.Compile(context.Background(), "You are a helpful assistant.", nil)
	if err != nil {
		t.Fatalf("compile: %v", err)
	}
	if result.BestPrompt != "You are a helpful assistant." {
		t.Errorf("BestPrompt = %q", result.BestPrompt)
	}
}

func TestSimpleOptimizer_Compile_EmptySeed(t *testing.T) {
	opt := NewSimpleOptimizer(nil)
	_, err := opt.Compile(context.Background(), "", nil)
	if err == nil {
		t.Error("expected error for empty seed")
	}
}

func TestSimpleOptimizer_Compile_PicksBestVariant(t *testing.T) {
	opt := NewSimpleOptimizer(&stubEvaluator{})
	cases := []bench.Case{{ID: "c1"}, {ID: "c2"}}
	result, err := opt.Compile(context.Background(), "Be a helpful assistant.", cases)
	if err != nil {
		t.Fatalf("compile: %v", err)
	}
	// AppendFewShot が一番長くなるはずなので、それが BestPrompt
	if !strings.Contains(result.BestPrompt, "Example:") {
		t.Errorf("BestPrompt should be AppendFewShot variant, got: %s", result.BestPrompt)
	}
	// trials は降順
	if len(result.Trials) < 2 {
		t.Fatalf("Trials = %d, want >= 2", len(result.Trials))
	}
	for i := 1; i < len(result.Trials); i++ {
		if result.Trials[i-1].Score < result.Trials[i].Score {
			t.Errorf("Trials not sorted desc: %f < %f", result.Trials[i-1].Score, result.Trials[i].Score)
		}
	}
}

func TestSimpleOptimizer_StrategyNames(t *testing.T) {
	opt := NewSimpleOptimizer(&stubEvaluator{})
	result, _ := opt.Compile(context.Background(), "seed text here", []bench.Case{{ID: "c1"}})

	// AllStrategies に対応する名前が trials に出ているはず
	expected := map[string]bool{
		"seed":            false,
		"json_only_hint":  false,
		"prepend_role":    false,
		"append_few_shot": false,
		"emphasize_none":  false,
	}
	for _, tr := range result.Trials {
		if _, ok := expected[tr.Strategy]; ok {
			expected[tr.Strategy] = true
		}
	}
	for name, found := range expected {
		if !found {
			t.Errorf("trial with strategy %q missing", name)
		}
	}
}

func TestMutationStrategies(t *testing.T) {
	seed := "Be a helpful assistant."
	for _, fn := range AllStrategies {
		got := fn(seed)
		if got == seed {
			t.Errorf("strategy did not modify seed (%T)", fn)
		}
		if !strings.Contains(got, "assistant") {
			t.Errorf("strategy %T should preserve seed substring, got: %s", fn, got)
		}
	}
}

func TestIsTrivialPrompt(t *testing.T) {
	if !IsTrivialPrompt("") {
		t.Error("empty should be trivial")
	}
	if !IsTrivialPrompt("hi") {
		t.Error("very short should be trivial")
	}
	if IsTrivialPrompt("Long enough system prompt text here.") {
		t.Error("normal-length prompt should not be trivial")
	}
}

// --- BenchEvaluator のテスト ---

type stubRunner struct {
	calls map[string]int // tool 呼び出し履歴
}

func (r *stubRunner) Run(_ context.Context, prompt string, c bench.Case) (string, []string, int, error) {
	r.calls[c.ID]++
	// ContainsAnyOf を含む応答を返す (該当ケースは pass)
	if len(c.ContainsAnyOf) > 0 {
		return c.ContainsAnyOf[0], c.ExpectedTools, 1, nil
	}
	return "ok", c.ExpectedTools, 1, nil
}

func TestBenchEvaluator_RunsAllCases(t *testing.T) {
	runner := &stubRunner{calls: map[string]int{}}
	be := NewBenchEvaluator(runner)
	cases := []bench.Case{
		{ID: "c1", ContainsAnyOf: []string{"hello"}},
		{ID: "c2", ContainsAnyOf: []string{"world"}},
	}
	results, err := be.Evaluate(context.Background(), "test prompt", cases)
	if err != nil {
		t.Fatalf("evaluate: %v", err)
	}
	if len(results) != 2 {
		t.Errorf("results = %d, want 2", len(results))
	}
	if runner.calls["c1"] != 1 || runner.calls["c2"] != 1 {
		t.Errorf("each case should be called once, got %v", runner.calls)
	}
	for _, r := range results {
		if r.Score < 0.5 {
			t.Errorf("case %s score %f, want >= 0.5", r.Case.ID, r.Score)
		}
	}
}

func TestBenchEvaluator_NilRunner(t *testing.T) {
	be := NewBenchEvaluator(nil)
	_, err := be.Evaluate(context.Background(), "p", []bench.Case{{ID: "c1"}})
	if err == nil {
		t.Error("expected error for nil runner")
	}
}
