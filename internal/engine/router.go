package engine

import (
	"context"
	"encoding/json"
	"fmt"

	"ai-agent/internal/llm"
)

// routerResponse はルーターのJSON mode出力をマッピングする構造体。
type routerResponse struct {
	Tool      string          `json:"tool"`
	Arguments json.RawMessage `json:"arguments"`
	Reasoning string          `json:"reasoning"`
}

// routerStep はルーターステップを実行し、ツール選択結果を返す。
// ルーターはJSON modeでLLMを呼び出し、どのツールを使うか（または使わないか）を判断する。
// routerCompleter が設定されている場合はそちらを使用する（メインLLMと分離）。
func (e *Engine) routerStep(ctx context.Context) (*routerResponse, *llm.Usage, error) {
	msgs := e.buildRouterMessages()
	req := &llm.ChatRequest{
		Messages:       msgs,
		ResponseFormat: &llm.ResponseFormat{Type: "json_object"},
	}
	// 3.8: ModelProfile から StopTokens を注入
	if e.modelProfile != nil && len(e.modelProfile.StopTokens) > 0 {
		req.Stop = append(req.Stop, e.modelProfile.StopTokens...)
	}

	// 3.1: ラッパー側 LLM 出力制約のヒントを ctx に載せる
	ctx = llm.WithConstraints(ctx, e.buildRouterConstraints())

	var resp *llm.ChatResponse
	var err error
	if e.routerCompleter != nil {
		// 専用ルーターLLMが設定されている場合は直接呼び出す（streaming不要）
		resp, err = e.routerCompleter.ChatCompletion(ctx, req)
	} else {
		// デフォルト: e.complete を使う（streaming対応を維持）
		resp, err = e.complete(ctx, req, 0)
	}
	if err != nil {
		return nil, nil, fmt.Errorf("router step: %w", err)
	}

	// 3.8: <think>...</think> ブロック (Qwen / DeepSeek-R1 系) を strip
	if e.modelProfile != nil && e.modelProfile.StripThinkTags && len(resp.Choices) > 0 {
		stripped := stripThinkTags(resp.Choices[0].Message.ContentString())
		resp.Choices[0].Message.Content = llm.StringPtr(stripped)
	}

	var rr routerResponse
	if err := llm.ParseContent(resp, &rr); err != nil {
		return nil, &resp.Usage, &RouterParseError{Cause: err}
	}

	if rr.Tool == "" {
		rr.Tool = "none"
	}

	return &rr, &resp.Usage, nil
}

// buildRouterMessages はルーター用のメッセージリストを構築する。
func (e *Engine) buildRouterMessages() []llm.Message {
	routerSys := e.promptBuilder.BuildRouterSystemPrompt()
	history := e.ctxManager.Messages()
	msgs := make([]llm.Message, 0, len(history)+1)
	msgs = append(msgs, SystemMessage(routerSys))
	msgs = append(msgs, history...)
	return msgs
}

// buildRouterConstraints は現在の許可ツールセットを LLM 出力制約として返す (3.1)。
//
// ラッパー側 LLM は Outlines / XGrammar / json_schema response_format /
// Anthropic tool_choice などに変換して、許可されていないツール名を出さないよう
// LLM に強制できる。これにより SLLM が削除済み/予算超過のツール名を呼び続ける
// 暴走パターンを物理的に塞ぐ。
//
// llm.execute 経由 (mode=remote) でないラッパーには届かないが、prompt 除外
// (ScopedFormatForPromptWithCalls) との併用で十分機能する。
func (e *Engine) buildRouterConstraints() *llm.Constraints {
	// 登録ツールから許可ツール名を集める (toolBudget 適用後)
	allowed := make([]string, 0)
	defs := e.registry.Definitions()
	budget := map[string]int{}
	maxTools := 0
	includeAlways := map[string]bool{}
	if e.toolScope != nil {
		budget = e.toolScope.ToolBudget
		maxTools = e.toolScope.MaxTools
		includeAlways = e.toolScope.IncludeAlways
	}
	for _, d := range defs {
		// 予算超過ツールは除外
		if limit, ok := budget[d.Name]; ok && limit > 0 && e.toolCalls != nil {
			if e.toolCalls[d.Name] >= limit {
				continue
			}
		}
		allowed = append(allowed, d.Name)
	}
	// maxTools 制限を適用 (includeAlways を先に確保するシンプル版)
	if maxTools > 0 && len(allowed) > maxTools {
		filtered := []string{}
		// includeAlways に入っているものを先に
		for _, n := range allowed {
			if includeAlways[n] {
				filtered = append(filtered, n)
			}
		}
		// 残りで枠を埋める
		for _, n := range allowed {
			if includeAlways[n] {
				continue
			}
			if len(filtered) >= maxTools {
				break
			}
			filtered = append(filtered, n)
		}
		allowed = filtered
	}
	// バーチャルツールを追加
	if e.delegateEnabled {
		allowed = append(allowed, "delegate_task")
	}
	if e.coordinatorEnabled {
		allowed = append(allowed, "coordinate_tasks")
	}
	if e.finishEnabled {
		allowed = append(allowed, "finish")
	}
	allowed = append(allowed, "none")
	return &llm.Constraints{ToolEnum: allowed}
}

// delegateToolDef は delegate_task のツール定義テキストを返す。
func delegateToolDef() string {
	return `### delegate_task
Delegates a subtask to a separate agent with its own context window. ` +
		`Use when the current task is too complex or requires extensive information gathering ` +
		`that would consume too much context.
Parameters:
` + "```json" + `
{
  "type": "object",
  "properties": {
    "task": {
      "type": "string",
      "description": "Clear, specific description of the subtask to perform"
    },
    "context": {
      "type": "string",
      "description": "Relevant context the subtask needs to know"
    },
    "mode": {
      "type": "string",
      "description": "Execution mode: fork (default, shared filesystem) or worktree (isolated filesystem via git worktree)"
    }
  },
  "required": ["task"]
}
` + "```\n\n"
}

// finishToolDef は finish 仮想ツールの定義テキストを返す (3.3)。
// SLLM がツール選択として "finish" を呼ぶことで、明確に「答えはこれです」を
// 通知できる。"none" 経路と異なり、引数に answer を取るので部分応答を
// LLM 自身が明示できる。
func finishToolDef() string {
	return `### finish
Indicate that the task is complete. Use this when you have the final answer ` +
		`and want to stop calling tools. Prefer this over the "none" route ` +
		`when you have a concrete answer to deliver.
Parameters:
` + "```json" + `
{
  "type": "object",
  "properties": {
    "answer": {
      "type": "string",
      "description": "The final answer to deliver to the user"
    }
  },
  "required": ["answer"]
}
` + "```\n\n"
}

// coordinatorToolDef は coordinate_tasks のツール定義テキストを返す。
func coordinatorToolDef() string {
	return `### coordinate_tasks
Run multiple subtasks in parallel, each in its own context window. ` +
		`Use when several independent subtasks can be executed concurrently.
Parameters:
` + "```json" + `
{
  "type": "object",
  "properties": {
    "tasks": {
      "type": "array",
      "items": {
        "type": "object",
        "properties": {
          "id": {"type": "string", "description": "Unique task identifier"},
          "task": {"type": "string", "description": "Task description"}
        },
        "required": ["id", "task"]
      }
    }
  },
  "required": ["tasks"]
}
` + "```\n\n"
}

// routerInstructions はルーターの指示テキストを返す。
// 3.8: ModelProfile を渡すと、JSON 出力強調文をモデル別に差し替える。
func routerInstructions(profile *ModelProfile) string {
	jsonHint := "Respond with valid JSON only."
	if profile != nil && profile.RouterJSONOnlyHint != "" {
		jsonHint = profile.RouterJSONOnlyHint
	}
	return `## Instructions

Based on the user's request and conversation history, select the most appropriate tool to use.

When to use a tool:
- Choose the tool listed in ## Available Tools that best matches what the request needs
- Sub-agent / delegation tools: use when the task is complex, lengthy, or requires an isolated context window
- Parallel execution tools: use when the user wants MULTIPLE INDEPENDENT subtasks handled concurrently
- Information / action tools: use when the request requires that specific capability to answer correctly

When to select "none":
- Tool results are already in the conversation and you can now compose the answer
- The question is simple enough to answer directly without any tool
- You need to summarize or respond based on existing context

IMPORTANT: Never use a tool to deliver your final answer. Tools gather information only. Once you have what you need, select "none" and the system will generate the response.

You MUST respond with a JSON object in this exact format:
{"tool": "<tool_name or none>", "arguments": {<tool arguments>}, "reasoning": "<brief explanation>"}

` + jsonHint + `
`
}
