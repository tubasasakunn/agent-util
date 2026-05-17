package rewoo

import (
	"context"
	"encoding/json"
	"fmt"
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

func TestSolver_FallbackWithoutLLM(t *testing.T) {
	plan := Plan{Steps: []PlanStep{{ID: "s1", Tool: "calculator"}}}
	executions := []Execution{
		{StepID: "s1", Tool: "calculator", Result: "42"},
	}
	out, err := NewSolver(nil).Solve(context.Background(), "compute", plan, executions)
	if err != nil {
		t.Fatalf("solve: %v", err)
	}
	if !strings.Contains(out, "s1 (calculator): 42") {
		t.Errorf("Solve output missing expected line: %s", out)
	}
}

func TestSolver_EmptyExecutions(t *testing.T) {
	out, err := NewSolver(nil).Solve(context.Background(), "", Plan{}, nil)
	if err != nil {
		t.Fatalf("solve: %v", err)
	}
	if out != "" {
		t.Errorf("empty input → empty output, got %q", out)
	}
}

type stubSolverLLM struct {
	out string
	err error
}

func (s *stubSolverLLM) Complete(_ context.Context, _, _ string) (string, error) {
	return s.out, s.err
}

func TestSolver_WithLLM(t *testing.T) {
	plan := Plan{Steps: []PlanStep{{ID: "s1", Tool: "calc"}}}
	executions := []Execution{{StepID: "s1", Tool: "calc", Result: "8"}}
	solver := NewSolver(&stubSolverLLM{out: "Result is 8."})
	out, err := solver.Solve(context.Background(), "3 + 5", plan, executions)
	if err != nil {
		t.Fatalf("solve: %v", err)
	}
	if out != "Result is 8." {
		t.Errorf("out = %q, want LLM output", out)
	}
}

func TestSolver_LLMFailureFallsBack(t *testing.T) {
	plan := Plan{Steps: []PlanStep{{ID: "s1", Tool: "calc"}}}
	executions := []Execution{{StepID: "s1", Tool: "calc", Result: "8"}}
	solver := NewSolver(&stubSolverLLM{err: fmt.Errorf("llm down")})
	out, err := solver.Solve(context.Background(), "compute", plan, executions)
	if err != nil {
		t.Fatalf("solve: %v", err)
	}
	if !strings.Contains(out, "s1 (calc): 8") {
		t.Errorf("expected fallback aggregate, got %q", out)
	}
}

func TestExecutor_NilRunner(t *testing.T) {
	exec := NewExecutor(nil)
	_, err := exec.Run(context.Background(), Plan{Steps: []PlanStep{{ID: "s1", Tool: "x"}}})
	if err == nil {
		t.Error("expected error when ToolRunner is nil")
	}
}
