package rewoo

import (
	"context"
	"fmt"
)

// Executor は Plan を受け取って各 step を実行する役 (ADR-024)。
//
// v0.4.0 ではスケルトン:
//   - ResolveDependencies (依存解決) と Run (順次実行) のスタブ
//   - ツール実行の呼び出し点は ToolRunner interface
//
// 実 LoopType 統合は v0.5.0 で engine 側に組み込む。
type Executor struct {
	tools ToolRunner
}

// ToolRunner は Executor が呼ぶツール実行抽象。
//
// engine.Engine.executeAndRecord を満たすシグネチャに近い。
// v0.5.0 で engine から渡される。
type ToolRunner interface {
	RunTool(ctx context.Context, toolName string, args []byte) (result string, isError bool, err error)
}

// NewExecutor は Executor を生成する。
func NewExecutor(tools ToolRunner) *Executor {
	return &Executor{tools: tools}
}

// Run は plan を実行し、各 step の Execution 結果を返す。
//
// v0.4.0 では DependsOn を解釈せず、Steps の順番通りに実行する素朴な版。
// v0.5.0 で topological sort + 並列実行を実装する。
func (e *Executor) Run(ctx context.Context, plan Plan) ([]Execution, error) {
	if e.tools == nil {
		return nil, fmt.Errorf("rewoo executor: ToolRunner is nil")
	}
	results := make([]Execution, 0, len(plan.Steps))
	for _, step := range plan.Steps {
		select {
		case <-ctx.Done():
			return results, ctx.Err()
		default:
		}
		args := []byte(step.Arguments)
		// TODO v0.5.0: 引数中の "#sN.result" を先行 step 結果に置換
		result, isErr, err := e.tools.RunTool(ctx, step.Tool, args)
		if err != nil {
			return results, fmt.Errorf("step %s (%s): %w", step.ID, step.Tool, err)
		}
		results = append(results, Execution{
			StepID:  step.ID,
			Tool:    step.Tool,
			Result:  result,
			IsError: isErr,
		})
	}
	return results, nil
}
