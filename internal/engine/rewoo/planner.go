package rewoo

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
)

// Planner は冒頭で全ステップ計画を一括出力する役 (ADR-024)。
//
// LLM を 1 回だけ呼んで Plan を取得する。LLM 呼び出し抽象は PlannerLLM interface
// として外部から渡す (engine から llm.Completer をラップしたものを渡す)。
type Planner struct {
	llm           PlannerLLM
	systemPrompt  string
	availableDef  string // ツール定義のテキスト (ScopedFormatForPromptWithCalls の出力)
}

// PlannerLLM は Planner が使う LLM 抽象。
//
// 1 回の Complete で JSON 形式の plan を期待する。
type PlannerLLM interface {
	Complete(ctx context.Context, systemPrompt, userInput string) (string, error)
}

// NewPlanner は Planner を生成する。
//   - sys: 「お前は plan を作る」役を定義した system prompt
//   - tools: 利用可能なツール定義テキスト (Available Tools セクション相当)
func NewPlanner(llm PlannerLLM, sys, tools string) *Planner {
	return &Planner{llm: llm, systemPrompt: sys, availableDef: tools}
}

// Plan はユーザー入力から Plan を生成する。LLM が JSON 形式で plan を返す前提。
func (p *Planner) Plan(ctx context.Context, userInput string) (*Plan, error) {
	sys := p.buildSystemPrompt()
	out, err := p.llm.Complete(ctx, sys, userInput)
	if err != nil {
		return nil, fmt.Errorf("planner: llm: %w", err)
	}
	// LLM 出力から JSON 部分を抽出 (前後の説明文があっても拾える)
	jsonText, ok := extractJSONObject(out)
	if !ok {
		return nil, fmt.Errorf("planner: no JSON object in output: %q", trim(out, 200))
	}
	var plan Plan
	if err := json.Unmarshal([]byte(jsonText), &plan); err != nil {
		return nil, fmt.Errorf("planner: unmarshal plan: %w (raw: %q)", err, trim(jsonText, 200))
	}
	if len(plan.Steps) == 0 {
		return nil, fmt.Errorf("planner: empty plan")
	}
	return &plan, nil
}

// buildSystemPrompt は Planner 用のシステムプロンプトを組み立てる。
func (p *Planner) buildSystemPrompt() string {
	var b strings.Builder
	if p.systemPrompt != "" {
		b.WriteString(p.systemPrompt)
		b.WriteString("\n\n")
	}
	b.WriteString("## Task\n\n")
	b.WriteString("You are a planner. Given a user request, produce a JSON plan of tool calls.\n")
	b.WriteString("Do not execute the tools yourself. Return only the plan.\n\n")
	if p.availableDef != "" {
		b.WriteString(p.availableDef)
		b.WriteString("\n")
	}
	b.WriteString(`## Output schema

Return a JSON object in this exact format:

{
  "steps": [
    {
      "id": "s1",
      "tool": "<tool_name>",
      "arguments": { ... },
      "depends_on": []
    },
    ...
  ]
}

Rules:
- "id" must be unique within the plan (e.g. "s1", "s2", "s3").
- "depends_on" lists step IDs that must complete before this one.
- Arguments can reference earlier step results with "#sN.result".
- Return ONLY the JSON object, nothing else.
`)
	return b.String()
}

// extractJSONObject は文字列から最初の '{' で始まる balanced JSON object を切り出す。
//
// LLM が「```json ... ```」のコードフェンスで囲んだり、前置きを付けたりするのに対応。
func extractJSONObject(s string) (string, bool) {
	start := strings.Index(s, "{")
	if start < 0 {
		return "", false
	}
	depth := 0
	inStr := false
	escape := false
	for i := start; i < len(s); i++ {
		c := s[i]
		if escape {
			escape = false
			continue
		}
		if c == '\\' {
			escape = true
			continue
		}
		if c == '"' {
			inStr = !inStr
			continue
		}
		if inStr {
			continue
		}
		switch c {
		case '{':
			depth++
		case '}':
			depth--
			if depth == 0 {
				return s[start : i+1], true
			}
		}
	}
	return "", false
}

func trim(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n] + "..."
}
