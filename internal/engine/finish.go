package engine

import (
	"encoding/json"
	"fmt"

	"ai-agent/internal/llm"
)

// finishArgs は finish 仮想ツールのルーター引数 (3.3)。
type finishArgs struct {
	Answer string `json:"answer"`
}

// finishStep は finish 仮想ツールが選択された際の Terminal 完了処理。
//
// ルーターが `{"tool":"finish","arguments":{"answer":"..."}}` を返すと、
// この関数が answer をそのまま最終応答として Terminal/completed で返す。
// "none" 経路と異なり、追加の chatStep を回さないので、トークン消費が少なく
// SLLM で迅速に応答できる。
func (e *Engine) finishStep(rr *routerResponse, usage *llm.Usage) (*LoopResult, error) {
	var fa finishArgs
	if err := json.Unmarshal(rr.Arguments, &fa); err != nil || fa.Answer == "" {
		// 引数解析失敗時は chatStep にフォールバック
		e.logf("[finish] invalid args (%v) → fallback to chat", err)
		return &LoopResult{
			Kind:   Continue,
			Reason: "finish_invalid",
			Usage:  *usage,
		}, nil
	}

	e.logf("[finish] answer: %s", truncate(fa.Answer, 80))

	// アシスタントメッセージとして履歴に積む (downstream の history export 用)
	msg := AssistantMessage(fa.Answer)
	e.ctxManager.Add(msg)

	return &LoopResult{
		Kind:    Terminal,
		Reason:  "completed",
		Message: msg,
		Usage:   *usage,
	}, nil
}

// truncate は長い文字列を省略する。
func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n] + fmt.Sprintf("... (%d chars)", len(s))
}
