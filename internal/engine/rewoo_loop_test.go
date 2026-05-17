package engine

import (
	"context"
	"strings"
	"testing"

	"ai-agent/internal/llm"
)

// ReWOO Mock:
// - 1 回目の Complete 呼び出し (Planner) → JSON plan を返す
// - 2 回目以降 (Solver / fallback も含む) → 自然言語応答を返す
type rewooMockCompleter struct {
	planJSON       string
	solverResponse string
	calls          int
}

func (m *rewooMockCompleter) ChatCompletion(_ context.Context, _ *llm.ChatRequest) (*llm.ChatResponse, error) {
	m.calls++
	if m.calls == 1 {
		// Planner 出力
		return makeResponse(m.planJSON, llm.Usage{TotalTokens: 50}), nil
	}
	// Solver 出力
	return makeResponse(m.solverResponse, llm.Usage{TotalTokens: 30}), nil
}

func TestEngine_ReWOO_SingleStep(t *testing.T) {
	echo := newMockTool("echo", "Echoes the input")
	mock := &rewooMockCompleter{
		planJSON: `{
            "steps": [
              {"id": "s1", "tool": "echo", "arguments": {"text": "hello"}, "depends_on": []}
            ]
          }`,
		solverResponse: "Echo returned: hello",
	}
	eng := mustNew(mock,
		WithTools(echo),
		WithLoopType(LoopTypeReWOO),
		WithMaxTurns(10),
	)
	result, err := eng.Run(context.Background(), "say hello")
	if err != nil {
		t.Fatalf("run: %v", err)
	}
	if result.Reason != "completed" {
		t.Errorf("Reason = %q, want completed", result.Reason)
	}
	if !strings.Contains(result.Response, "Echo returned: hello") {
		t.Errorf("Response = %q", result.Response)
	}
	if mock.calls != 2 {
		t.Errorf("LLM calls = %d, want exactly 2 (Planner + Solver)", mock.calls)
	}
}

func TestEngine_ReWOO_ChainedSteps(t *testing.T) {
	echo := newMockTool("echo", "Echoes the input")
	mock := &rewooMockCompleter{
		planJSON: `{
            "steps": [
              {"id": "s1", "tool": "echo", "arguments": {"text": "first"}, "depends_on": []},
              {"id": "s2", "tool": "echo", "arguments": {"text": "second"}, "depends_on": ["s1"]}
            ]
          }`,
		solverResponse: "Both steps done",
	}
	eng := mustNew(mock,
		WithTools(echo),
		WithLoopType(LoopTypeReWOO),
	)
	result, err := eng.Run(context.Background(), "do two things")
	if err != nil {
		t.Fatalf("run: %v", err)
	}
	if result.Response != "Both steps done" {
		t.Errorf("Response = %q", result.Response)
	}
}

func TestEngine_ReWOO_InvalidPlanJSON(t *testing.T) {
	echo := newMockTool("echo", "Echoes")
	mock := &rewooMockCompleter{
		planJSON:       "this is not JSON",
		solverResponse: "should not reach",
	}
	eng := mustNew(mock,
		WithTools(echo),
		WithLoopType(LoopTypeReWOO),
	)
	_, err := eng.Run(context.Background(), "x")
	if err == nil {
		t.Error("expected error for invalid plan JSON")
	}
}

func TestLoopType_ReWOO_FromString(t *testing.T) {
	lt, ok := LoopTypeFromString("rewoo")
	if !ok {
		t.Fatal("'rewoo' should be a known LoopType")
	}
	if lt != LoopTypeReWOO {
		t.Errorf("LoopTypeFromString(\"rewoo\") = %d, want %d", lt, LoopTypeReWOO)
	}
	if lt.String() != "rewoo" {
		t.Errorf("String() = %q, want \"rewoo\"", lt.String())
	}
}
