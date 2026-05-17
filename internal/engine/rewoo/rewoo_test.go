package rewoo

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
)

type stubToolRunner struct {
	results map[string]string
}

func (s *stubToolRunner) RunTool(ctx context.Context, name string, args []byte) (string, bool, error) {
	return s.results[name], false, nil
}

func TestExecutor_RunSequential(t *testing.T) {
	plan := Plan{
		Steps: []PlanStep{
			{ID: "s1", Tool: "calculator", Arguments: json.RawMessage(`{}`)},
			{ID: "s2", Tool: "echo", Arguments: json.RawMessage(`{}`)},
		},
	}
	runner := &stubToolRunner{
		results: map[string]string{
			"calculator": "8",
			"echo":       "hello",
		},
	}
	exec := NewExecutor(runner)

	results, err := exec.Run(context.Background(), plan)
	if err != nil {
		t.Fatalf("run: %v", err)
	}
	if len(results) != 2 {
		t.Fatalf("results = %d, want 2", len(results))
	}
	if results[0].StepID != "s1" || results[0].Result != "8" {
		t.Errorf("results[0] = %+v", results[0])
	}
	if results[1].StepID != "s2" || results[1].Result != "hello" {
		t.Errorf("results[1] = %+v", results[1])
	}
}

func TestSolver_Solve(t *testing.T) {
	plan := Plan{Steps: []PlanStep{{ID: "s1", Tool: "calculator"}}}
	executions := []Execution{
		{StepID: "s1", Tool: "calculator", Result: "42"},
	}
	out := NewSolver().Solve(plan, executions)
	if !strings.Contains(out, "s1 (calculator): 42") {
		t.Errorf("Solve output missing expected line: %s", out)
	}
}

func TestSolver_EmptyExecutions(t *testing.T) {
	out := NewSolver().Solve(Plan{}, nil)
	if out != "" {
		t.Errorf("empty input → empty output, got %q", out)
	}
}

func TestExecutor_NilRunner(t *testing.T) {
	exec := NewExecutor(nil)
	_, err := exec.Run(context.Background(), Plan{Steps: []PlanStep{{ID: "s1", Tool: "x"}}})
	if err == nil {
		t.Error("expected error when ToolRunner is nil")
	}
}
