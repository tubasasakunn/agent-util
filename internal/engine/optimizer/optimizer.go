// Package optimizer は systemPrompt の機械的最適化器を提供する (ADR-025)。
//
// v0.4.0 ではスケルトン:
//   - Optimizer interface と OptimizeResult 型
//   - SimpleOptimizer.Compile (variant 生成は未実装、TODO 付き)
//
// フル実装は v0.6.0 以降:
//   - 決定論的 mutation で N 個の variant を生成
//   - bench.Case を回してスコア集計
//   - ベストを返す
//
// DSPy (Khattab et al. 2023, arXiv:2310.03714) の MIPRO に近い構造を目指す。
package optimizer

import (
	"context"
	"fmt"

	"ai-agent/internal/bench"
)

// Optimizer は systemPrompt を機械的に最適化する interface (ADR-025)。
type Optimizer interface {
	Compile(ctx context.Context, seed string, cases []bench.Case) (*OptimizeResult, error)
}

// OptimizeResult は最適化結果。
type OptimizeResult struct {
	// BestPrompt は最良スコアを得た systemPrompt。
	BestPrompt string
	// BestScore は BestPrompt の平均スコア (0.0〜1.0)。
	BestScore float64
	// Trials は試行履歴 (variant 数だけ)。
	Trials []OptimizeTrial
}

// OptimizeTrial は 1 variant 分の試行結果。
type OptimizeTrial struct {
	Prompt  string
	Score   float64
	PerCase []bench.CaseResult
}

// SimpleOptimizer は決定論的 mutation で variant を生成する基本実装 (v0.6.0 で完成予定)。
//
// v0.4.0 ではフル実装ではなく、interface 確認用のスタブ:
//   - Compile は「seed をそのまま BestPrompt として返す」だけ
//   - Trials は空
type SimpleOptimizer struct {
	// MaxVariants は試す variant の最大数。v0.6.0 で使う。
	MaxVariants int
	// Evaluator は variant ごとに benchmark を回す関数。v0.6.0 で必須化。
	Evaluator Evaluator
}

// Evaluator は 1 prompt × 全 case を評価する責務。
//
// v0.6.0 では Agent を起動して各 case を実行し、CaseResult を集める実装を渡す。
// v0.4.0 ではテストで stub を使う。
type Evaluator interface {
	Evaluate(ctx context.Context, prompt string, cases []bench.Case) ([]bench.CaseResult, error)
}

// NewSimpleOptimizer はデフォルト設定の SimpleOptimizer を返す。
func NewSimpleOptimizer(eval Evaluator) *SimpleOptimizer {
	return &SimpleOptimizer{
		MaxVariants: 8,
		Evaluator:   eval,
	}
}

// Compile は seed prompt と評価ケースから最良 prompt を見つける。
//
// v0.4.0 のスタブ実装:
//   - variant 生成なし
//   - seed をそのまま返す (Evaluator が nil でも動く)
//
// v0.6.0 で variants.go の MutatePrompt 系を呼んで多変種化する予定。
func (o *SimpleOptimizer) Compile(ctx context.Context, seed string, cases []bench.Case) (*OptimizeResult, error) {
	if seed == "" {
		return nil, fmt.Errorf("optimizer: seed prompt is empty")
	}
	// v0.4 stub: seed を BestPrompt として返すだけ。
	// Evaluator があれば 1 trial だけ走らせる (動作確認用)。
	result := &OptimizeResult{BestPrompt: seed}
	if o.Evaluator != nil {
		per, err := o.Evaluator.Evaluate(ctx, seed, cases)
		if err != nil {
			return result, fmt.Errorf("evaluate seed: %w", err)
		}
		score := averageScore(per)
		result.BestScore = score
		result.Trials = []OptimizeTrial{{
			Prompt:  seed,
			Score:   score,
			PerCase: per,
		}}
	}
	return result, nil
}

// averageScore は CaseResult の平均スコアを返す。空入力は 0。
func averageScore(results []bench.CaseResult) float64 {
	if len(results) == 0 {
		return 0
	}
	sum := 0.0
	for _, r := range results {
		sum += r.Score
	}
	return sum / float64(len(results))
}
