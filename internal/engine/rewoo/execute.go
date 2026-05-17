package rewoo

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
)

// Executor は Plan を受け取って各 step を依存解決 + 変数参照展開しつつ実行する (ADR-024)。
//
// v0.5 でフル実装:
//   - DependsOn を見て topological 順で実行
//   - "#sN.result" 形式の変数参照を先行 step の結果に置換 (Arguments 内すべて)
//   - 同時実行可能な step は逐次 (並列実行は将来 Coordinator パターンを再利用予定)
type Executor struct {
	tools ToolRunner
}

// ToolRunner は Executor が呼ぶツール実行抽象。
type ToolRunner interface {
	RunTool(ctx context.Context, toolName string, args []byte) (result string, isError bool, err error)
}

// NewExecutor は Executor を生成する。
func NewExecutor(tools ToolRunner) *Executor {
	return &Executor{tools: tools}
}

// Run は plan を依存解決順に実行する。
//
// v0.5: DependsOn を解釈して topological sort + 変数参照解決。
// 循環依存 / 未解決依存はエラー。
func (e *Executor) Run(ctx context.Context, plan Plan) ([]Execution, error) {
	if e.tools == nil {
		return nil, fmt.Errorf("rewoo executor: ToolRunner is nil")
	}

	// step 識別子 → step のインデックス
	byID := make(map[string]int, len(plan.Steps))
	for i, s := range plan.Steps {
		if s.ID == "" {
			return nil, fmt.Errorf("rewoo executor: step %d has empty ID", i)
		}
		if _, dup := byID[s.ID]; dup {
			return nil, fmt.Errorf("rewoo executor: duplicate step ID %q", s.ID)
		}
		byID[s.ID] = i
	}

	// 依存関係チェック (循環 + 未解決)
	for _, s := range plan.Steps {
		for _, dep := range s.DependsOn {
			if _, ok := byID[dep]; !ok {
				return nil, fmt.Errorf("rewoo executor: step %q depends on unknown %q", s.ID, dep)
			}
		}
	}

	executed := make(map[string]Execution, len(plan.Steps))
	results := make([]Execution, 0, len(plan.Steps))

	// topological 実行: 全 step が完了するまで「依存が満たされた step を実行」を繰り返す
	for len(executed) < len(plan.Steps) {
		progressed := false
		for _, s := range plan.Steps {
			if _, done := executed[s.ID]; done {
				continue
			}
			// 依存が全て解決済みか
			ready := true
			for _, dep := range s.DependsOn {
				if _, ok := executed[dep]; !ok {
					ready = false
					break
				}
			}
			if !ready {
				continue
			}

			select {
			case <-ctx.Done():
				return results, ctx.Err()
			default:
			}

			// 変数参照を解決
			resolvedArgs, err := resolveArgs(s.Arguments, executed)
			if err != nil {
				return results, fmt.Errorf("step %s: %w", s.ID, err)
			}

			res, isErr, err := e.tools.RunTool(ctx, s.Tool, resolvedArgs)
			if err != nil {
				return results, fmt.Errorf("step %s (%s): %w", s.ID, s.Tool, err)
			}
			exec := Execution{
				StepID:  s.ID,
				Tool:    s.Tool,
				Result:  res,
				IsError: isErr,
			}
			executed[s.ID] = exec
			results = append(results, exec)
			progressed = true
		}
		if !progressed {
			// 循環依存
			return results, fmt.Errorf("rewoo executor: cycle detected (no progress, executed %d/%d)",
				len(executed), len(plan.Steps))
		}
	}
	return results, nil
}

// resolveArgs は Arguments JSON 内の "#sN.result" / "#sN" を先行 step の Result に置換する。
//
// 単純な文字列置換ベース。JSON 構造を保ったまま、文字列値内の参照だけを書き換える。
func resolveArgs(args json.RawMessage, executed map[string]Execution) (json.RawMessage, error) {
	if len(args) == 0 {
		return args, nil
	}
	s := string(args)
	for id, e := range executed {
		// "#s1.result" と "#s1" の両方をサポート (JSON エスケープも考慮)
		s = strings.ReplaceAll(s, "#"+id+".result", jsonEscape(e.Result))
		s = strings.ReplaceAll(s, "#"+id, jsonEscape(e.Result))
	}
	return json.RawMessage(s), nil
}

// jsonEscape は文字列を JSON 文字列値として安全な形に変換する (前後の引用符は付けない)。
//
// 例: `"foo` → `\"foo`。後段で `"..."` の中に埋まる前提。
func jsonEscape(s string) string {
	b, err := json.Marshal(s)
	if err != nil {
		return s
	}
	// `"..."` の引用符を剥がす
	if len(b) >= 2 && b[0] == '"' && b[len(b)-1] == '"' {
		return string(b[1 : len(b)-1])
	}
	return string(b)
}
