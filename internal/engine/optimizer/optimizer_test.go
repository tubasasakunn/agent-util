package optimizer

import (
	"context"
	"strings"
	"testing"

	"ai-agent/internal/bench"
)

type stubEvaluator struct {
	score float64
}

func (s *stubEvaluator) Evaluate(_ context.Context, prompt string, cases []bench.Case) ([]bench.CaseResult, error) {
	results := make([]bench.CaseResult, len(cases))
	for i, c := range cases {
		results[i] = bench.CaseResult{Case: c, Score: s.score, Passed: s.score >= 0.8}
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
	if len(result.Trials) != 0 {
		t.Errorf("Trials should be empty when no evaluator, got %d", len(result.Trials))
	}
}

func TestSimpleOptimizer_Compile_WithEvaluator(t *testing.T) {
	opt := NewSimpleOptimizer(&stubEvaluator{score: 0.85})
	cases := []bench.Case{{ID: "c1"}, {ID: "c2"}}
	result, err := opt.Compile(context.Background(), "seed prompt", cases)
	if err != nil {
		t.Fatalf("compile: %v", err)
	}
	if result.BestScore < 0.84 || result.BestScore > 0.86 {
		t.Errorf("BestScore = %f, want ~0.85", result.BestScore)
	}
	if len(result.Trials) != 1 {
		t.Errorf("Trials = %d, want 1 (v0.4 stub)", len(result.Trials))
	}
}

func TestSimpleOptimizer_Compile_EmptySeed(t *testing.T) {
	opt := NewSimpleOptimizer(nil)
	_, err := opt.Compile(context.Background(), "", nil)
	if err == nil {
		t.Error("expected error for empty seed")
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
