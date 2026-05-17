// Package optimizer は systemPrompt の機械的最適化器 (ADR-025)。
//
// v0.5.0 でフル実装:
//   - SimpleOptimizer.Compile: seed + N mutations × bench.Case で全評価、ベスト返却
//   - BenchEvaluator: 実 Agent を起動して各 case を実行する Evaluator 実装
//
// DSPy (Khattab et al. 2023, arXiv:2310.03714) の MIPRO に近いが、本実装は
// 決定論的 mutation のみ。LLM rewrite による variant 生成は将来の拡張。
package optimizer

import (
	"context"
	"fmt"
	"sort"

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
	// Trials は試行履歴 (variant 数だけ)。スコア降順でソート。
	Trials []OptimizeTrial
}

// OptimizeTrial は 1 variant 分の試行結果。
type OptimizeTrial struct {
	// Strategy はこの variant を生成した strategy の名前 (空なら "seed")。
	Strategy string
	Prompt   string
	Score    float64
	PerCase  []bench.CaseResult
}

// SimpleOptimizer は決定論的 mutation で variant を生成する基本実装。
type SimpleOptimizer struct {
	// MaxVariants は試す variant の最大数 (seed 含む)。0 なら AllStrategies 全てを使う。
	MaxVariants int
	// Evaluator は variant ごとに benchmark を回す関数。必須。
	Evaluator Evaluator
	// Strategies は variant 生成戦略のリスト。nil なら AllStrategies を使う。
	Strategies []MutationStrategy
	// IncludeSeed が true なら seed そのものも 1 trial として評価する (推奨)。
	IncludeSeed bool
}

// Evaluator は 1 prompt × 全 case を評価する責務。
type Evaluator interface {
	Evaluate(ctx context.Context, prompt string, cases []bench.Case) ([]bench.CaseResult, error)
}

// NewSimpleOptimizer はデフォルト設定の SimpleOptimizer を返す。
func NewSimpleOptimizer(eval Evaluator) *SimpleOptimizer {
	return &SimpleOptimizer{
		MaxVariants: 0,
		Evaluator:   eval,
		Strategies:  nil,
		IncludeSeed: true,
	}
}

// Compile は seed prompt と評価ケースから最良 prompt を見つける。
//
//   - seed が空ならエラー
//   - Evaluator が nil なら「seed を BestPrompt として返すだけ」(skeleton 互換)
//   - そうでなければ seed + variants の各 prompt で benchmark を回し、平均スコア
//     が最も高い prompt を BestPrompt として返す
func (o *SimpleOptimizer) Compile(ctx context.Context, seed string, cases []bench.Case) (*OptimizeResult, error) {
	if seed == "" {
		return nil, fmt.Errorf("optimizer: seed prompt is empty")
	}
	if o.Evaluator == nil {
		// skeleton 互換 (v0.4)
		return &OptimizeResult{BestPrompt: seed}, nil
	}

	// 試行する prompt のリストを組み立てる
	type candidate struct {
		strategy string
		prompt   string
	}
	var cands []candidate
	if o.IncludeSeed {
		cands = append(cands, candidate{strategy: "seed", prompt: seed})
	}
	strats := o.Strategies
	if strats == nil {
		strats = AllStrategies
	}
	for _, fn := range strats {
		cands = append(cands, candidate{
			strategy: strategyName(fn),
			prompt:   fn(seed),
		})
		if o.MaxVariants > 0 && len(cands) >= o.MaxVariants {
			break
		}
	}

	// 各 candidate で benchmark
	trials := make([]OptimizeTrial, 0, len(cands))
	for _, c := range cands {
		select {
		case <-ctx.Done():
			return &OptimizeResult{Trials: trials}, ctx.Err()
		default:
		}
		per, err := o.Evaluator.Evaluate(ctx, c.prompt, cases)
		if err != nil {
			return &OptimizeResult{Trials: trials}, fmt.Errorf("evaluate %s: %w", c.strategy, err)
		}
		trials = append(trials, OptimizeTrial{
			Strategy: c.strategy,
			Prompt:   c.prompt,
			Score:    averageScore(per),
			PerCase:  per,
		})
	}

	// スコア降順でソート
	sort.SliceStable(trials, func(i, j int) bool {
		return trials[i].Score > trials[j].Score
	})

	result := &OptimizeResult{Trials: trials}
	if len(trials) > 0 {
		result.BestPrompt = trials[0].Prompt
		result.BestScore = trials[0].Score
	} else {
		result.BestPrompt = seed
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

// strategyName は MutationStrategy 関数値の名前を取り出す best-effort 関数。
// reflection を避けるため、AllStrategies に対応する文字列マップを使う。
func strategyName(fn MutationStrategy) string {
	for name, f := range knownStrategyNames {
		// 関数値の比較はできないので、適用結果で同定する代わりに pointer-key map を使う。
		// ここでは fn 自体を呼んで結果を比較する暫定実装。
		// (Go では関数値の比較が許されていないため reflect.ValueOf(fn).Pointer() で代替)
		if sameFunc(fn, f) {
			return name
		}
	}
	return "custom"
}

// knownStrategyNames は AllStrategies の関数値と名前の対応表。
// variants.go で AllStrategies を更新したらここも同期する。
var knownStrategyNames = map[string]MutationStrategy{
	"json_only_hint":   AppendJSONOnlyHint,
	"prepend_role":     PrependSystemRole,
	"append_few_shot":  AppendFewShot,
	"emphasize_none":   EmphasizeNoneRoute,
}
