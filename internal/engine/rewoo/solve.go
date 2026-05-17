package rewoo

import "strings"

// Solver は Plan + 実行結果から最終応答を生成する役 (ADR-024)。
//
// v0.4.0 ではテキスト集約のみの素朴な版 (LLM 呼び出しなし)。
// v0.5.0 で LLM 呼び出しに置き換えて、各 step 結果を自然言語で統合する。
type Solver struct{}

// NewSolver は Solver を生成する。
func NewSolver() *Solver { return &Solver{} }

// Solve は plan / executions から最終応答を作る。
//
// v0.4.0 版: 各 step 結果を箇条書き連結。
//
// 出力例:
//
//	"[ReWOO solve]\n- s1 (calculator): 8\n- s2 (echo): hello"
//
// v0.5.0 では「Solver LLM 呼び出し」で自然言語化する予定。
func (s *Solver) Solve(plan Plan, executions []Execution) string {
	if len(executions) == 0 {
		return ""
	}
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
