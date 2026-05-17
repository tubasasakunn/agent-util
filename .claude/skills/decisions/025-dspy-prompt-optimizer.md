---
id: "025"
title: DSPy 風 systemPrompt 最適化器を別パッケージで提供する
date: 2026-05-17
status: proposed
---

## コンテキスト

systemPrompt は SLLM のルーター精度に大きな影響を与えるが、利用者が手書きで
チューニングするのは非効率。DSPy (Khattab et al. 2023, arXiv:2310.03714) は
「少量の評価データで prompt を機械的に最適化する」フレームワーク。

利用者の指摘 (3.7) では、ai-agent でも同様の最適化器を提供したいという要望。
具体的には:

1. 利用者が `Optimizer.Compile(seedPrompt, evalCases)` を呼ぶ
2. 内部で複数 prompt 変種を生成 (LLM rewrite / few-shot 追加 / instruction 変更)
3. 各変種で benchmark を回し、score を集計
4. 最良の prompt を返す

## 検討した選択肢

### A. 別パッケージ `internal/engine/optimizer` で独立提供
- agent.run のフローには触れない
- `bench` パッケージ (3.9) と統合: optimizer は `bench.Case` を評価データとして使う
- 利用者は `go run cmd/optimize` のような CLI ツール経由で実行

### B. agent.configure に optimize オプションを追加
- agent 起動時に毎回 prompt を最適化
- レイテンシ・コストが膨大、本番利用には不適

### C. 完全外部ツール
- ai-agent とは独立した別リポジトリ
- 統合が薄くなりすぎる

## 判断

**A を採用する** (v0.4.0 では skeleton + ADR、フル実装は v0.6.0 以降)。

### スケルトン構成

```
internal/engine/optimizer/
├── optimizer.go      — Optimizer interface と SimpleOptimizer の骨格
├── variants.go       — Prompt 変種生成戦略 (rewrite / few-shot / mutation)
└── optimizer_test.go — 骨格のユニットテスト
```

### Optimizer interface 案

```go
type Optimizer interface {
    Compile(ctx context.Context, seed string, cases []bench.Case) (*OptimizeResult, error)
}

type OptimizeResult struct {
    BestPrompt   string
    BestScore    float64
    Trials       []OptimizeTrial
}

type OptimizeTrial struct {
    Prompt string
    Score  float64
    PerCase []bench.CaseResult
}
```

### SimpleOptimizer (v0.6.0 想定)

- variant 生成: seed + 「JSON 出力強調文を末尾に追加」「example を 1 つ挿入」
  「動詞を強化 (Choose → Strictly choose)」のような決定論的 mutation を N 個
- 各 variant で `bench.Case` を全部回して平均スコアを取る
- ベストを返す

### 拡張 (v0.7.0 以降)

- LLM を使った rewrite (DSPy の MIPRO に近い)
- ランダム探索ではなく Bayesian Optimization

## 理由

- **agent.run のホットパスに乗らない**: 最適化は CI / 開発時のみ走る重い処理
- **bench (3.9) と統合**: benchmark データセットを使い回せる
- **DSPy ライブラリ移植は不要**: 利用者が要求している「LLM 不要な決定論的
  variant」レベルなら独自実装で十分。LLM 最適化は v0.7 以降の拡張

## 影響

- **v0.4.0**: ADR + skeleton (interface + 空実装 + test) のみ
- **後方互換**: 完全に opt-in。既存利用者には何の影響もない
- **コスト・レイテンシ**: 最適化器を回すと bench × variant 数の LLM 呼び出しが
  必要。1 回 30 分〜数時間レベル。CI ではなくマニュアル実行向け
- **CLI ツール**: 将来 `cmd/optimize` を追加して `agent optimize --seed=... --bench=...`
  で実行できるようにする
