package llm

import "context"

// llmConstraintsKey は LLM 出力制約のヒントを context.Context 経由で
// RemoteCompleter まで伝達するキー型 (3.1)。
type llmConstraintsKey struct{}

// Constraints は ai-agent 独自の LLM 出力制約ヒント。
//
// engine.routerStep が「現在のターンで許可されたツール一覧」を組み立てて
// ctx に載せると、RemoteCompleter がそれを llm.execute の Constraints
// フィールドに詰めてラッパーに送る。ラッパーは Outlines / XGrammar /
// json_schema / tool_choice に変換して LLM に強制する。
//
// json タグは付けない (protocol レイヤで wire 形式に変換)。
type Constraints struct {
	// ToolEnum: 許可されたツール名のリスト + "none"。
	ToolEnum []string
	// JSONSchema: LLM 出力全体を JSON Schema で制約 (raw)。
	JSONSchema []byte
	// Grammar: 文脈自由文法文字列 (GBNF 等)。
	Grammar string
}

// WithConstraints は ctx に LLM 出力制約を載せる。
func WithConstraints(ctx context.Context, c *Constraints) context.Context {
	if c == nil {
		return ctx
	}
	return context.WithValue(ctx, llmConstraintsKey{}, c)
}

// ConstraintsFromContext は ctx から制約を取り出す。未設定なら nil。
func ConstraintsFromContext(ctx context.Context) *Constraints {
	if v, ok := ctx.Value(llmConstraintsKey{}).(*Constraints); ok {
		return v
	}
	return nil
}
