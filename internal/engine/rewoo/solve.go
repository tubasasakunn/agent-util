package rewoo

import (
	"context"
	"fmt"
	"strings"
)

// Solver は Plan + 実行結果から最終応答を生成する役 (ADR-024)。
//
// v0.5 で LLM 呼び出しに切り替え:
//   - 元のユーザー入力 + plan + 各 step 実行結果を system prompt に入れる
//   - LLM に「これらを統合して自然言語で答えろ」と指示
//   - LLM 未指定の場合は v0.4 と同じテキスト集約 (LLM-less fallback)
type Solver struct {
	llm SolverLLM
}

// SolverLLM は Solver が使う LLM 抽象。
type SolverLLM interface {
	Complete(ctx context.Context, systemPrompt, userInput string) (string, error)
}

// NewSolver は LLM 付き Solver を返す。nil なら fallback (テキスト集約) のみ。
func NewSolver(llm SolverLLM) *Solver { return &Solver{llm: llm} }

// Solve は plan / executions / 元の user input から最終応答を作る。
//
// v0.5 では LLM を呼んで自然言語化する。LLM が nil または失敗時は
// テキスト集約 fallback ("[ReWOO solve] - s1 (calc): 42 ...") に落ちる。
func (s *Solver) Solve(ctx context.Context, userInput string, plan Plan, executions []Execution) (string, error) {
	if len(executions) == 0 {
		return "", nil
	}
	if s.llm != nil {
		sys := buildSolverSystemPrompt(plan, executions)
		out, err := s.llm.Complete(ctx, sys, userInput)
		if err == nil && strings.TrimSpace(out) != "" {
			return out, nil
		}
		// 失敗時は fallback
	}
	return fallbackAggregate(executions), nil
}

// buildSolverSystemPrompt は LLM に渡すシステムプロンプトを組み立てる。
func buildSolverSystemPrompt(plan Plan, executions []Execution) string {
	var b strings.Builder
	b.WriteString("You are summarizing the results of a multi-step plan.\n")
	b.WriteString("Compose a clear, concise natural-language answer for the user.\n\n")
	b.WriteString("## Plan\n\n")
	for _, s := range plan.Steps {
		fmt.Fprintf(&b, "- %s: call %s\n", s.ID, s.Tool)
	}
	b.WriteString("\n## Execution results\n\n")
	for _, e := range executions {
		marker := ""
		if e.IsError {
			marker = " (error)"
		}
		fmt.Fprintf(&b, "- %s (%s)%s: %s\n", e.StepID, e.Tool, marker, e.Result)
	}
	b.WriteString("\nUse the original user request to phrase the answer in their language.\n")
	return b.String()
}

// fallbackAggregate は LLM なしの場合に使うテキスト集約。v0.4 互換。
func fallbackAggregate(executions []Execution) string {
	var b strings.Builder
	b.WriteString("[ReWOO solve]\n")
	for _, e := range executions {
		b.WriteString("- ")
		b.WriteString(e.StepID)
		b.WriteString(" (")
		b.WriteString(e.Tool)
		b.WriteString("): ")
		b.WriteString(e.Result)
		b.WriteString("\n")
	}
	return b.String()
}
