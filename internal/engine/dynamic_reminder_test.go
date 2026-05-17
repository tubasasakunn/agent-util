package engine

import (
	"strings"
	"testing"
)

func TestEngine_DynamicReminder_RepeatedCall(t *testing.T) {
	mock := &mockCompleter{}
	eng := mustNew(mock, WithTools(newMockTool("echo", "Echoes")))
	eng.toolCalls = map[string]int{"echo": 2}

	got := eng.buildDynamicReminder()
	if !strings.Contains(got, "already called \"echo\"") {
		t.Errorf("expected repeated-call reminder, got %q", got)
	}
}

func TestEngine_DynamicReminder_BudgetExhausted(t *testing.T) {
	mock := &mockCompleter{}
	eng := mustNew(mock,
		WithTools(newMockTool("shell", "shell")),
		WithToolScope(ToolScope{ToolBudget: map[string]int{"shell": 1}}),
	)
	eng.toolCalls = map[string]int{"shell": 1}

	got := eng.buildDynamicReminder()
	if !strings.Contains(got, "call limit") {
		t.Errorf("expected budget-exhausted reminder, got %q", got)
	}
	if !strings.Contains(got, "shell") {
		t.Errorf("reminder should mention shell, got %q", got)
	}
}

func TestEngine_DynamicReminder_NoToolCalls(t *testing.T) {
	mock := &mockCompleter{}
	eng := mustNew(mock)
	if got := eng.buildDynamicReminder(); got != "" {
		t.Errorf("no tool calls → reminder should be empty, got %q", got)
	}
}

func TestEngine_DynamicReminder_SingleCallNoWarning(t *testing.T) {
	mock := &mockCompleter{}
	eng := mustNew(mock, WithTools(newMockTool("echo", "Echoes")))
	eng.toolCalls = map[string]int{"echo": 1}
	if got := eng.buildDynamicReminder(); got != "" {
		t.Errorf("single call → no reminder yet, got %q", got)
	}
}
