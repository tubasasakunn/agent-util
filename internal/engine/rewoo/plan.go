// Package rewoo は ReWOO ループ (Planner / Executor / Solver) の骨格 (ADR-024)。
//
// v0.4.0 ではスキルダウンしたスケルトン:
//   - 型と interface のみ定義
//   - フル実装 (LoopTypeReWOO の engine 配線、実 LLM 呼び出し) は v0.5.0
//
// 設計は ReWOO (Xu et al. 2023, arXiv:2305.18323) を参考に、Letta v1 の
// agent loop 構造を踏襲。
package rewoo

import "encoding/json"

// Plan は Planner ステップの出力 (ADR-024)。
//
// Planner は冒頭でこの構造を一括生成し、Executor が plan に従ってツールを
// 順次実行する。途中で plan を修正することは v0.5.0 では不可 (Re-Planning は将来)。
type Plan struct {
	Steps []PlanStep `json:"steps"`
}

// PlanStep は Plan 内の 1 ステップ。
type PlanStep struct {
	// ID は step 識別子。"s1", "s2" 等。
	ID string `json:"id"`
	// Tool は呼ぶツール名。
	Tool string `json:"tool"`
	// Arguments は ツールの引数。値に "#s1.result" のような変数参照を含められる。
	// Executor 段階で先行ステップの結果に解決される。
	Arguments json.RawMessage `json:"arguments"`
	// DependsOn は先に実行されるべき step ID のリスト。
	// 空配列は「即時実行可能」。
	DependsOn []string `json:"depends_on,omitempty"`
}

// Execution は Executor の 1 ステップ実行結果。
type Execution struct {
	StepID  string `json:"step_id"`
	Tool    string `json:"tool"`
	Result  string `json:"result"`
	IsError bool   `json:"is_error,omitempty"`
}
