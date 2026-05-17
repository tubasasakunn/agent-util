package engine

import (
	"context"
	"encoding/json"
	"fmt"

	"ai-agent/internal/engine/rewoo"
	"ai-agent/internal/llm"
	"ai-agent/pkg/tool"
)

// rewooRun は LoopTypeReWOO の実行経路 (ADR-024)。
//
// Planner → Executor → Solver の 3 段で構成し、LLM 呼び出しは Planner 1 回 +
// Solver 1 回の計 2 回に固定。SLLM の暴走 (同じツールを繰り返す等) が原理的に
// 発生しない。
//
// 既存の Run() から `loopType == ReWOO` のときに呼ばれる。
func (e *Engine) rewooRun(ctx context.Context, input string) (*Result, error) {
	// E2: ラッパー側 KV cache 用 session id
	ctx = llm.WithSessionID(ctx, newSessionID())

	// ユーザー入力を履歴に積む (history export 互換)
	e.ctxManager.Add(UserMessage(input))
	e.emitContextStatusWith("user_added", "user", 0)

	// 1. Plan を作る
	plannerLLM := &engineCompleteAdapter{e: e}
	availableTools := e.registry.FormatForPrompt()
	planner := rewoo.NewPlanner(plannerLLM, e.systemPrompt, availableTools)

	plan, err := planner.Plan(ctx, input)
	if err != nil {
		return nil, fmt.Errorf("rewoo plan: %w", err)
	}
	e.logf("[rewoo] plan: %d steps", len(plan.Steps))

	// 2. Executor で順次実行
	exec := rewoo.NewExecutor(&engineToolAdapter{e: e, ctx: ctx})
	executions, err := exec.Run(ctx, *plan)
	if err != nil {
		return nil, fmt.Errorf("rewoo execute: %w", err)
	}

	// 3. Solver で統合 (LLM)
	solver := rewoo.NewSolver(plannerLLM) // 同じアダプタで OK
	finalText, err := solver.Solve(ctx, input, *plan, executions)
	if err != nil {
		return nil, fmt.Errorf("rewoo solve: %w", err)
	}

	// 最終応答を履歴にも積む
	e.ctxManager.Add(AssistantMessage(finalText))

	return &Result{
		Response: finalText,
		Reason:   "completed",
		Turns:    1, // ReWOO は 1 ループで完結 (Planner + Solver で 2 LLM 呼び出し)
		Usage:    llm.Usage{},
	}, nil
}

// engineCompleteAdapter は rewoo.PlannerLLM / rewoo.SolverLLM を engine の
// llm.Completer 経由で満たすアダプタ。
type engineCompleteAdapter struct {
	e *Engine
}

func (a *engineCompleteAdapter) Complete(ctx context.Context, systemPrompt, userInput string) (string, error) {
	msgs := []llm.Message{
		SystemMessage(systemPrompt),
		UserMessage(userInput),
	}
	req := &llm.ChatRequest{
		Messages: msgs,
	}
	// 3.8: ModelProfile があれば stop tokens を注入
	if a.e.modelProfile != nil && len(a.e.modelProfile.StopTokens) > 0 {
		req.Stop = append(req.Stop, a.e.modelProfile.StopTokens...)
	}
	resp, err := a.e.complete(ctx, req, 0)
	if err != nil {
		return "", err
	}
	if len(resp.Choices) == 0 {
		return "", fmt.Errorf("empty completion")
	}
	return resp.Choices[0].Message.ContentString(), nil
}

// engineToolAdapter は rewoo.ToolRunner を engine.registry 経由で満たすアダプタ。
type engineToolAdapter struct {
	e   *Engine
	ctx context.Context //nolint:containedctx // 1 回の rewooRun 寿命でのみ使う
}

func (a *engineToolAdapter) RunTool(_ context.Context, toolName string, args []byte) (string, bool, error) {
	t, ok := a.e.registry.Get(toolName)
	if !ok {
		return "", true, fmt.Errorf("tool not found: %s", toolName)
	}
	toolCtx := a.ctx
	if a.e.workDir != "" {
		toolCtx = tool.ContextWithWorkDir(toolCtx, a.e.workDir)
	}
	result, err := t.Execute(toolCtx, json.RawMessage(args))
	if err != nil {
		return err.Error(), true, nil
	}
	return result.Content, result.IsError, nil
}
