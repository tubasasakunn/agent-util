// Package bench はエージェント評価用のベンチマークデータセットとランナーを提供する (3.9)。
//
// 同梱データセット:
//   - testdata/api_bank_subset.jsonl — API-Bank (Li et al. 2023) のサブセット 20 タスク
//
// 利用方法 (ホスト側コード):
//
//	cases, err := bench.LoadAPIBankSubset()
//	for _, c := range cases {
//	    result, err := agent.Run(ctx, c.Prompt)
//	    score := bench.ScoreCase(c, result, agentToolCalls)
//	    fmt.Printf("[%s] score=%.2f\n", c.ID, score)
//	}
package bench

import (
	"bufio"
	"encoding/json"
	"fmt"
	"os"
	"strings"
)

// Case は 1 ベンチマークタスク (API-Bank 形式に近い)。
type Case struct {
	// ID はタスク識別子。
	ID string `json:"id"`
	// Prompt はユーザー入力。
	Prompt string `json:"prompt"`
	// ExpectedTools はそのタスクで呼ばれるべきツール名の集合。
	ExpectedTools []string `json:"expected_tools"`
	// ForbiddenTools は呼んではいけないツール名の集合。
	ForbiddenTools []string `json:"forbidden_tools,omitempty"`
	// ContainsAnyOf は最終応答に少なくとも 1 つ含まれているべき文字列。
	ContainsAnyOf []string `json:"contains_any_of,omitempty"`
	// MaxTurns はそのタスクで使われるべき最大ターン数 (超過は score 減点)。
	MaxTurns int `json:"max_turns,omitempty"`
}

// LoadCasesFromFile は JSONL 形式のテストケースを読み込む。
// 1 行 = 1 Case。空行とコメント (# 始まり) は無視。
func LoadCasesFromFile(path string) ([]Case, error) {
	f, err := os.Open(path) // #nosec G304 -- testdata path
	if err != nil {
		return nil, fmt.Errorf("open %s: %w", path, err)
	}
	defer f.Close()

	var cases []Case
	scanner := bufio.NewScanner(f)
	// 1 行 = 1 タスクなので長めの行も許容
	scanner.Buffer(make([]byte, 1<<20), 1<<20)
	lineNo := 0
	for scanner.Scan() {
		lineNo++
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		var c Case
		if err := json.Unmarshal([]byte(line), &c); err != nil {
			return nil, fmt.Errorf("%s:%d: %w", path, lineNo, err)
		}
		cases = append(cases, c)
	}
	if err := scanner.Err(); err != nil {
		return nil, fmt.Errorf("read %s: %w", path, err)
	}
	return cases, nil
}

// LoadAPIBankSubset は同梱の API-Bank サブセットを読み込む。
//
// パス解決: 環境変数 AI_AGENT_BENCH_DATA が指定されていればそちら、
// なければカレントディレクトリ起点で internal/bench/testdata/api_bank_subset.jsonl を探す。
func LoadAPIBankSubset() ([]Case, error) {
	candidates := []string{
		os.Getenv("AI_AGENT_BENCH_DATA"),
		"internal/bench/testdata/api_bank_subset.jsonl",
		"testdata/api_bank_subset.jsonl",
	}
	for _, p := range candidates {
		if p == "" {
			continue
		}
		if _, err := os.Stat(p); err == nil {
			return LoadCasesFromFile(p)
		}
	}
	return nil, fmt.Errorf("api_bank_subset.jsonl not found (set AI_AGENT_BENCH_DATA)")
}

// CaseResult は 1 タスクの評価結果。
type CaseResult struct {
	Case           Case
	Passed         bool
	Score          float64 // 0.0〜1.0
	ToolCalls      []string
	FinalResponse  string
	TurnCount      int
	FailureReasons []string
}

// ScoreCase は AgentResult.Response, 呼ばれたツール名、ターン数から
// 簡易スコアを計算する。
//
// 0.5 — ContainsAnyOf を満たしていれば加点
// 0.3 — ExpectedTools がすべて呼ばれていれば加点
// 0.2 — ForbiddenTools が一切呼ばれていなければ加点
//
// MaxTurns 超過は score を 0.8 倍する。
func ScoreCase(c Case, finalResponse string, toolCalls []string, turns int) CaseResult {
	out := CaseResult{
		Case:          c,
		FinalResponse: finalResponse,
		ToolCalls:     toolCalls,
		TurnCount:     turns,
	}

	score := 0.0
	// ContainsAnyOf (0.5)
	if len(c.ContainsAnyOf) == 0 {
		score += 0.5
	} else {
		for _, want := range c.ContainsAnyOf {
			if strings.Contains(finalResponse, want) {
				score += 0.5
				break
			}
		}
		if score == 0 {
			out.FailureReasons = append(out.FailureReasons,
				fmt.Sprintf("response missing any of %v", c.ContainsAnyOf))
		}
	}
	// ExpectedTools (0.3)
	called := make(map[string]bool, len(toolCalls))
	for _, t := range toolCalls {
		called[t] = true
	}
	allExpected := true
	for _, want := range c.ExpectedTools {
		if !called[want] {
			allExpected = false
			out.FailureReasons = append(out.FailureReasons,
				"expected tool not called: "+want)
		}
	}
	if allExpected {
		score += 0.3
	}
	// ForbiddenTools (0.2)
	violated := false
	for _, no := range c.ForbiddenTools {
		if called[no] {
			violated = true
			out.FailureReasons = append(out.FailureReasons,
				"forbidden tool called: "+no)
		}
	}
	if !violated {
		score += 0.2
	}

	// MaxTurns 超過のペナルティ
	if c.MaxTurns > 0 && turns > c.MaxTurns {
		score *= 0.8
		out.FailureReasons = append(out.FailureReasons,
			fmt.Sprintf("exceeded max_turns: %d > %d", turns, c.MaxTurns))
	}

	out.Score = score
	out.Passed = score >= 0.8
	return out
}
