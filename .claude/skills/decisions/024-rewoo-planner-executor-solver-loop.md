---
id: "024"
title: ReWOO ループ (Planner / Executor / Solver) を LoopType に追加する
date: 2026-05-17
status: proposed
---

## コンテキスト

現状の ReAct ループ (`LoopTypeReAct`) は「ツール 1 個ずつ → 思考 → 次のツール」の
逐次型。SLLM では各ターンの判断精度が低いため、誤ったツール選択 → 暴走の連鎖が
起きやすい。

ReWOO (Xu et al. 2023, arXiv:2305.18323) は別アプローチ:

1. **Planner** が冒頭で「すべてのステップ計画」を一括出力 (依存関係を含む)
2. **Executor** が plan に従ってツールを順次実行 (LLM 呼び出しなし、ハーネスのみ)
3. **Solver** が全実行結果を集約し、最終回答を生成

各ロールで 1 回ずつしか LLM を呼ばないので、SLLM での暴走パターン
(同じツールを呼び続ける、誤ったツール選択を繰り返す) が原理的に発生しない。

利用者の指摘 (3.6) によると、Letta v1 / Anatomy of an Agent Loop のような
最新のエージェントランタイムも planner-executor-solver 構造を採用している。

## 検討した選択肢

### A. 現状の ReAct ループを改良し続ける (3.1〜3.5)
- toolBudget / constrained decoding / self-consistency で暴走を抑える
- 既存実装の延長で済むが、根本的な「逐次判断」の限界は超えられない

### B. ReWOO ループを別 LoopType として追加
- `LoopTypeReWOO` を `LoopConfig.Type = "rewoo"` で選べるようにする
- ReAct と排他: 1 つのエージェント実行ではどちらか一方
- 構造的に LLM 呼び出し回数が 3 回固定 (Planner + Solver + 最終生成) で安定

### C. ReAct/ReWOO のハイブリッド
- 短いタスクは ReAct、長くなりそうなら ReWOO に動的切替
- 実装複雑度が高い、判断ロジックの正解がない

## 判断

**B を採用する** (v0.4.0 では skeleton + ADR、フル実装は v0.5.0)。

### スケルトン構成 (v0.4 で push)

```
internal/engine/rewoo/
├── plan.go        — PlannerStep の出力スキマ (Plan, Step, Dependency)
├── execute.go     — ExecutorStep (LLM 不使用)
├── solve.go       — SolverStep (Plan + execution results → final answer)
└── loop.go        — Engine.rewooLoop() (Run() から呼ばれる)
```

### Plan スキマ案

```go
type Plan struct {
    Steps []PlanStep `json:"steps"`
}
type PlanStep struct {
    ID        string         `json:"id"`         // "s1", "s2", ...
    Tool      string         `json:"tool"`
    Arguments map[string]any `json:"arguments"`  // #s1.result のような変数参照を許容
    DependsOn []string       `json:"depends_on"` // 先に実行するべき step ID
}
```

### Executor の処理

1. trigger 可能な (依存解決済みの) ステップを集める
2. ツール並列実行 (coordinator パターンを再利用)
3. 結果を環境に積む (#s1.result で参照可能に)
4. 全 step が完了するまで繰り返し

### Solver の入力

- 元のユーザー入力
- Plan
- 各ステップの実行結果

→ 自然言語で最終回答を生成。

## 理由

- **SLLM の暴走パターンが原理的に発生しない**: Planner 1 回 / Solver 1 回しか
  LLM を呼ばないので、「同じツールを呼び続ける」「削除済みツールを選ぶ」
  状態がそもそも存在しない
- **依存解決可能なら並列実行で速い**: 既存の coordinator パターン (ADR-009) を
  Executor として再利用できる
- **既存 ReAct と共存**: LoopType で切替なので、利用者は短いタスクで ReAct、
  長いタスクで ReWOO を選べる

## 影響

- **v0.4.0 では skeleton のみ**: Plan / Executor / Solver の interface 定義と
  単体テスト、LoopTypeReWOO の定数追加に留める。実装本体は v0.5.0 で完成
- **後方互換**: 既存 LoopTypeReAct がデフォルト。`loop.type = "rewoo"` 明示でのみ有効
- **新規 RPC は不要**: 既存の `agent.run` / `tool.execute` / `llm.execute` で完結
- **テスト戦略**: v0.4 では mock LLM で Planner JSON 出力 → Executor → Solver の
  経路カバレッジを確認。v0.5 で実 SLLM での評価 (3.9 benchmark を活用)
- **将来拡張**: Plan を中断/再開できる Checkpoint 機能、Plan を LLM に修正させる
  Re-Planning フェーズなど
