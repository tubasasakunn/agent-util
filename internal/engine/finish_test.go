package engine

import (
	"context"
	"strings"
	"testing"

	"ai-agent/internal/llm"
)

// 3.3: finish 仮想ツールが選択されたら Terminal/completed で answer をそのまま返す
func TestEngine_FinishVirtualTool(t *testing.T) {
	dummy := newMockTool("dummy", "dummy") // router 経路に乗せるためのダミー
	responses := []*llm.ChatResponse{
		chatResponse(`{"tool":"finish","arguments":{"answer":"出目は 4 です。"},"reasoning":"have answer"}`),
	}
	mock := &mockCompleter{responses: responses}
	eng := mustNew(mock, WithMaxTurns(5), WithTools(dummy))

	result, err := eng.Run(context.Background(), "サイコロを 1 回振って")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if result.Reason != "completed" {
		t.Errorf("Reason = %q, want completed", result.Reason)
	}
	if result.Response != "出目は 4 です。" {
		t.Errorf("Response = %q", result.Response)
	}
	if result.Turns != 1 {
		t.Errorf("Turns = %d, want 1 (finish should not need a chatStep)", result.Turns)
	}
}

// 3.3: finishEnabled=false ならルーターに finish 定義が出ない
func TestEngine_FinishDisabled(t *testing.T) {
	// 1 ターンで none → chat 経路
	responses := []*llm.ChatResponse{
		chatResponse(`{"tool":"none","arguments":{},"reasoning":"no tool needed"}`),
		makeResponse("ok", llm.Usage{}),
	}
	mock := &mockCompleter{responses: responses}
	eng := mustNew(mock,
		WithMaxTurns(3),
		WithFinishEnabled(false),
	)

	// ルータープロンプトに finish が含まれていないことを確認するため、
	// 実行前にプロンプトを取得する
	prompt := eng.promptBuilder.BuildRouterSystemPrompt()
	if strings.Contains(prompt, "### finish") {
		t.Errorf("finish tool def should NOT appear in router prompt when disabled")
	}

	if _, err := eng.Run(context.Background(), "test"); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}

// 3.3: finish のデフォルトはオン
func TestEngine_FinishDefaultEnabled(t *testing.T) {
	responses := []*llm.ChatResponse{
		chatResponse(`{"tool":"none","arguments":{},"reasoning":"none"}`),
		makeResponse("ok", llm.Usage{}),
	}
	mock := &mockCompleter{responses: responses}
	eng := mustNew(mock, WithMaxTurns(3))

	prompt := eng.promptBuilder.BuildRouterSystemPrompt()
	if !strings.Contains(prompt, "### finish") {
		t.Errorf("finish tool def should appear in router prompt by default")
	}

	if _, err := eng.Run(context.Background(), "test"); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}

// 3.3: finish の引数が壊れていたら chat フォールバック
func TestEngine_FinishInvalidArgsFallback(t *testing.T) {
	// registry が空だと chat 直行になるのでダミーツールを 1 つ登録して
	// router 経路を確保する (finish は router で選ばれる仮想ツール)
	dummy := newMockTool("dummy", "dummy")

	responses := []*llm.ChatResponse{
		// 不正な finish 引数 (answer が空)
		chatResponse(`{"tool":"finish","arguments":{},"reasoning":"oops"}`),
		// finish_invalid なので Continue → 次ターンで none
		chatResponse(`{"tool":"none","arguments":{},"reasoning":"give up"}`),
		makeResponse("fallback ok", llm.Usage{}),
	}
	mock := &mockCompleter{responses: responses}
	eng := mustNew(mock, WithMaxTurns(5), WithTools(dummy))

	result, err := eng.Run(context.Background(), "test")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if result.Response != "fallback ok" {
		t.Errorf("Response = %q, want fallback ok", result.Response)
	}
}
