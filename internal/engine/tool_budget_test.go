package engine

import (
	"context"
	"strings"
	"testing"

	"ai-agent/internal/llm"
)

// 3.2: ルータが予算超過したツール名を出した場合、execute 層で
// "Tool call denied: budget exceeded" のメッセージを履歴に積み、Continue で
// 次ターンに進めることを確認する。
func TestEngine_ToolBudgetExecutionLevelEnforcement(t *testing.T) {
	echoTool := newMockTool("echo", "Echoes input")

	// シナリオ:
	// turn 1: router 選択 = echo → 実行成功 (toolCalls["echo"]=1)
	// turn 2: router 選択 = echo (予算外) → execute 層で deny → ToolResult に
	//                                       "budget exceeded" が積まれる
	// turn 3: router 選択 = none → chatStep が "completed" を返す
	responses := []*llm.ChatResponse{
		// turn 1 router
		chatResponse(`{"tool":"echo","arguments":{"text":"hi"},"reasoning":"first call"}`),
		// turn 2 router (predicted to deny)
		chatResponse(`{"tool":"echo","arguments":{"text":"again"},"reasoning":"second call"}`),
		// turn 3 router (none)
		chatResponse(`{"tool":"none","arguments":{},"reasoning":"done"}`),
		// turn 3 chat
		makeResponse("OK, done.", llm.Usage{}),
	}

	mock := &mockCompleter{responses: responses}
	eng := mustNew(mock,
		WithTools(echoTool),
		WithMaxTurns(5),
		WithToolScope(ToolScope{
			ToolBudget: map[string]int{"echo": 1},
		}),
	)

	result, err := eng.Run(context.Background(), "test budget enforcement")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	// 履歴に「budget exceeded」というメッセージが含まれている
	foundBudgetMsg := false
	for _, msg := range eng.ctxManager.Messages() {
		c := msg.ContentString()
		if msg.Role == "tool" && strings.Contains(c, "budget exceeded") {
			foundBudgetMsg = true
			break
		}
	}
	if !foundBudgetMsg {
		t.Errorf("expected 'budget exceeded' message in tool history")
	}

	if result.Reason != "completed" {
		t.Errorf("result.Reason = %q, want completed", result.Reason)
	}
}

// 予算未設定なら従来通り何度でも呼べる
func TestEngine_NoToolBudgetUnlimited(t *testing.T) {
	echoTool := newMockTool("echo", "Echoes")

	responses := []*llm.ChatResponse{
		chatResponse(`{"tool":"echo","arguments":{},"reasoning":"r1"}`),
		chatResponse(`{"tool":"echo","arguments":{},"reasoning":"r2"}`),
		chatResponse(`{"tool":"echo","arguments":{},"reasoning":"r3"}`),
		chatResponse(`{"tool":"none","arguments":{},"reasoning":"done"}`),
		makeResponse("Done", llm.Usage{}),
	}

	mock := &mockCompleter{responses: responses}
	eng := mustNew(mock, WithTools(echoTool), WithMaxTurns(10))

	result, err := eng.Run(context.Background(), "test no budget")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if result.Reason != "completed" {
		t.Errorf("result.Reason = %q, want completed", result.Reason)
	}

	// budget exceeded メッセージは履歴にない
	for _, msg := range eng.ctxManager.Messages() {
		if strings.Contains(msg.ContentString(), "budget exceeded") {
			t.Errorf("unexpected budget exceeded message: %s", msg.ContentString())
		}
	}
}
