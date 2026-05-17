// Command bench は ai-agent を実 SLLM で回してベンチマークするツール。
//
// 使い方:
//
//	go run ./cmd/bench --dataset internal/bench/testdata/api_bank_subset.jsonl
//	./bench --dataset path/to/cases.jsonl --max-turns 10
//
// 環境変数:
//
//	SLLM_ENDPOINT — OpenAI 互換エンドポイント (default http://localhost:8080/v1/chat/completions)
//	SLLM_API_KEY  — API key (default "sk-local")
//	SLLM_MODEL    — モデル名 (default 空)
//
// 出力:
//
//	| case_id  | passed | score | turns | tools called          | reasons             |
//	+ サマリ (合格率, 平均 score, max_turns 到達率)
package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"ai-agent/internal/bench"
	"ai-agent/internal/engine"
	"ai-agent/internal/llm"
)

func main() {
	dataset := flag.String("dataset", "internal/bench/testdata/api_bank_subset.jsonl",
		"path to JSONL test cases")
	maxTurns := flag.Int("max-turns", 10, "max turns per case")
	modelProfile := flag.String("model-profile", "",
		"model profile name (generic|gemma|llama|qwen)")
	finishEnabled := flag.Bool("finish", true,
		"enable finish virtual tool (3.3)")
	toolBudgetFlag := flag.String("tool-budget", "",
		"tool budget as 'name:limit' comma-separated (e.g. shell:1,fetch:3)")
	judgeBuiltin := flag.String("judge", "",
		"builtin judge spec (e.g. min_length:30)")
	verbose := flag.Bool("v", false, "verbose per-case output")
	timeoutSec := flag.Int("timeout", 60, "per-case timeout in seconds")
	flag.Parse()

	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()

	cases, err := bench.LoadCasesFromFile(*dataset)
	if err != nil {
		fmt.Fprintf(os.Stderr, "load %s: %v\n", *dataset, err)
		os.Exit(1)
	}
	fmt.Fprintf(os.Stderr, "[bench] loaded %d cases from %s\n", len(cases), *dataset)

	// LLM クライアント設定
	endpoint := getenv("SLLM_ENDPOINT", "http://localhost:8080/v1/chat/completions")
	apiKey := getenv("SLLM_API_KEY", "sk-local")
	model := os.Getenv("SLLM_MODEL")
	client := llm.NewClient(
		llm.WithEndpoint(endpoint),
		llm.WithAPIKey(apiKey),
		llm.WithModel(model),
	)

	// Engine option を組み立てる
	opts := []engine.Option{
		engine.WithMaxTurns(*maxTurns),
		engine.WithFinishEnabled(*finishEnabled),
	}
	if *modelProfile != "" {
		opts = append(opts, engine.WithModelProfile(engine.ModelProfileByName(*modelProfile)))
	}
	if *toolBudgetFlag != "" {
		budget, err := parseToolBudget(*toolBudgetFlag)
		if err != nil {
			fmt.Fprintf(os.Stderr, "tool-budget: %v\n", err)
			os.Exit(1)
		}
		opts = append(opts, engine.WithToolScope(engine.ToolScope{ToolBudget: budget}))
	}
	if *judgeBuiltin != "" {
		j, err := engine.BuildBuiltinGoalJudge(*judgeBuiltin)
		if err != nil {
			fmt.Fprintf(os.Stderr, "judge: %v\n", err)
			os.Exit(1)
		}
		opts = append(opts, engine.WithGoalJudge(j))
	}

	// 各 case を実行
	passedCount := 0
	scoreSum := 0.0
	maxTurnsHit := 0
	startedAt := time.Now()

	if *verbose {
		fmt.Printf("%-12s %-7s %-7s %-7s %s\n", "ID", "PASSED", "SCORE", "TURNS", "REASONS")
		fmt.Println(strings.Repeat("-", 80))
	}

caseLoop:
	for _, c := range cases {
		caseCtx, caseCancel := context.WithTimeout(ctx, time.Duration(*timeoutSec)*time.Second)
		eng, err := engine.New(client, opts...)
		if err != nil {
			fmt.Fprintf(os.Stderr, "[%s] engine: %v\n", c.ID, err)
			caseCancel()
			continue
		}
		result, runErr := eng.Run(caseCtx, c.Prompt)
		caseCancel()

		var response string
		var turns int
		if result != nil {
			response = result.Response
			turns = result.Turns
			if result.Reason == "max_turns" {
				maxTurnsHit++
			}
		}
		var toolCalls []string // ベンチ用の収集は engine 経由で取れないため空
		if runErr != nil && result == nil {
			// 致命的エラー
			res := bench.CaseResult{
				Case:           c,
				Score:          0,
				FailureReasons: []string{"engine error: " + runErr.Error()},
			}
			scoreSum += res.Score
			printRow(*verbose, c.ID, res)
			continue
		}
		res := bench.ScoreCase(c, response, toolCalls, turns)
		scoreSum += res.Score
		if res.Passed {
			passedCount++
		}
		printRow(*verbose, c.ID, res)

		select {
		case <-ctx.Done():
			fmt.Fprintln(os.Stderr, "[bench] interrupted")
			break caseLoop
		default:
		}
	}

	// サマリ
	n := len(cases)
	elapsed := time.Since(startedAt)
	fmt.Println()
	fmt.Println("=== Summary ===")
	fmt.Printf("Cases:         %d\n", n)
	fmt.Printf("Passed:        %d (%.1f%%)\n", passedCount, 100.0*float64(passedCount)/float64(n))
	fmt.Printf("Avg score:     %.3f\n", scoreSum/float64(n))
	fmt.Printf("Max-turns hit: %d (%.1f%%)\n", maxTurnsHit, 100.0*float64(maxTurnsHit)/float64(n))
	fmt.Printf("Elapsed:       %s\n", elapsed.Truncate(time.Millisecond))
}

func printRow(verbose bool, id string, res bench.CaseResult) {
	pass := "FAIL"
	if res.Passed {
		pass = "pass"
	}
	if verbose {
		fmt.Printf("%-12s %-7s %.3f   %-7d %s\n",
			id, pass, res.Score, res.TurnCount,
			strings.Join(res.FailureReasons, "; "),
		)
	} else {
		fmt.Printf("[%s] %s (%.3f)\n", pass, id, res.Score)
	}
}

func parseToolBudget(s string) (map[string]int, error) {
	out := make(map[string]int)
	for _, pair := range strings.Split(s, ",") {
		pair = strings.TrimSpace(pair)
		if pair == "" {
			continue
		}
		parts := strings.SplitN(pair, ":", 2)
		if len(parts) != 2 {
			return nil, fmt.Errorf("invalid pair %q (want name:limit)", pair)
		}
		name := strings.TrimSpace(parts[0])
		var n int
		if _, err := fmt.Sscanf(parts[1], "%d", &n); err != nil {
			return nil, fmt.Errorf("invalid limit in %q: %w", pair, err)
		}
		out[name] = n
	}
	return out, nil
}

func getenv(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}
