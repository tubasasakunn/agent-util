package engine

import (
	"context"
	"strconv"
	"sync"

	"ai-agent/internal/llm"
)

// SelfConsistencyConfig はルーター self-consistency の設定 (3.5)。
type SelfConsistencyConfig struct {
	// N はサンプリング回数。0/1 で無効。推奨: 3 or 5。
	N int
	// AgreementThreshold は確定とみなす最低支持率 (0.0〜1.0)。
	// 0 のときは「過半数」(0.5 超過) を使う。
	AgreementThreshold float64
}

// routerSample は self-consistency 1 サンプル分の結果。
type routerSample struct {
	rr    *routerResponse
	usage *llm.Usage
	err   error
}

// runRouterSelfConsistency はルーターを N 回並列で呼び、tool 選択の多数決を取る (3.5)。
//
// 同票の場合は最初に出たものを採用 (mock テストでも順序安定にするため、tool 名で
// 辞書順を取る)。戻り値の Usage は成功した呼び出し合計。
func (e *Engine) runRouterSelfConsistency(
	ctx context.Context,
	req *llm.ChatRequest,
	cfg *SelfConsistencyConfig,
) (*routerResponse, *llm.Usage, error) {
	n := cfg.N
	if n <= 1 {
		n = 1
	}

	samples := make([]routerSample, n)
	var wg sync.WaitGroup
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			samples[idx] = e.runRouterOnce(ctx, req)
		}(i)
	}
	wg.Wait()

	// 成功サンプルを集計
	counts := make(map[string]int)
	firstByTool := make(map[string]*routerResponse)
	usageTotal := llm.Usage{}
	successCount := 0
	var firstErr error
	for _, s := range samples {
		if s.err != nil {
			if firstErr == nil {
				firstErr = s.err
			}
			continue
		}
		successCount++
		if s.usage != nil {
			usageTotal.PromptTokens += s.usage.PromptTokens
			usageTotal.CompletionTokens += s.usage.CompletionTokens
			usageTotal.TotalTokens += s.usage.TotalTokens
		}
		key := s.rr.Tool
		counts[key]++
		if _, ok := firstByTool[key]; !ok {
			firstByTool[key] = s.rr
		}
	}

	if successCount == 0 {
		return nil, &usageTotal, firstErr
	}

	// 最多得票のツールを採用 (同票は辞書順)
	var winner string
	maxCount := 0
	for tool, c := range counts {
		if c > maxCount || (c == maxCount && tool < winner) {
			winner = tool
			maxCount = c
		}
	}

	threshold := cfg.AgreementThreshold
	if threshold <= 0 {
		threshold = 0.5
	}
	support := float64(maxCount) / float64(successCount)
	chosen := firstByTool[winner]
	if support <= threshold && support != 1.0 {
		chosen.Reasoning = chosen.Reasoning +
			" [self-consistency: " + winner + " " +
			strconv.Itoa(maxCount) + "/" + strconv.Itoa(successCount) + " votes, below threshold]"
	}

	return chosen, &usageTotal, nil
}

// runRouterOnce は単発のルーター呼び出し。
func (e *Engine) runRouterOnce(ctx context.Context, req *llm.ChatRequest) routerSample {
	var resp *llm.ChatResponse
	var err error
	if e.routerCompleter != nil {
		resp, err = e.routerCompleter.ChatCompletion(ctx, req)
	} else {
		resp, err = e.complete(ctx, req, 0)
	}
	if err != nil {
		return routerSample{err: err}
	}
	if e.modelProfile != nil && e.modelProfile.StripThinkTags && len(resp.Choices) > 0 {
		stripped := stripThinkTags(resp.Choices[0].Message.ContentString())
		resp.Choices[0].Message.Content = llm.StringPtr(stripped)
	}
	var rr routerResponse
	if perr := llm.ParseContent(resp, &rr); perr != nil {
		return routerSample{err: &RouterParseError{Cause: perr}, usage: &resp.Usage}
	}
	if rr.Tool == "" {
		rr.Tool = "none"
	}
	return routerSample{rr: &rr, usage: &resp.Usage}
}
