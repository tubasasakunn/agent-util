package optimizer

import (
	"context"
	"fmt"

	"ai-agent/internal/bench"
)

// BenchEvaluator は 1 prompt × 全 bench.Case を評価する Evaluator (ADR-025)。
//
// Runner interface を通して「実 Agent を 1 回起動する」処理を抽象化する。
// テスト時は Runner を mock に差し替えられる。
type BenchEvaluator struct {
	// Runner は 1 タスク (Case + systemPrompt) を実行する関数。
	Runner Runner
}

// Runner は 1 case を実行して評価に必要な情報を返す抽象。
//
// 実装側は systemPrompt を渡された Agent を起動し、Case.Prompt を input として
// 渡し、最終 response + toolCalls + turns を返す。
type Runner interface {
	Run(ctx context.Context, systemPrompt string, c bench.Case) (response string, toolCalls []string, turns int, err error)
}

// NewBenchEvaluator は BenchEvaluator を生成する。
func NewBenchEvaluator(runner Runner) *BenchEvaluator {
	return &BenchEvaluator{Runner: runner}
}

// Evaluate は cases をすべて runner に渡し、bench.ScoreCase で評価して結果を返す。
func (be *BenchEvaluator) Evaluate(ctx context.Context, prompt string, cases []bench.Case) ([]bench.CaseResult, error) {
	if be.Runner == nil {
		return nil, fmt.Errorf("bench evaluator: Runner is nil")
	}
	results := make([]bench.CaseResult, 0, len(cases))
	for _, c := range cases {
		select {
		case <-ctx.Done():
			return results, ctx.Err()
		default:
		}
		resp, calls, turns, err := be.Runner.Run(ctx, prompt, c)
		if err != nil {
			// 1 case が失敗しても他は続行 (score=0 として記録)
			results = append(results, bench.CaseResult{
				Case:           c,
				Score:          0,
				Passed:         false,
				FailureReasons: []string{"runner error: " + err.Error()},
			})
			continue
		}
		results = append(results, bench.ScoreCase(c, resp, calls, turns))
	}
	return results, nil
}
