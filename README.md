# ai-agent

SLLM（小さい LLM）を動かすエージェントハーネスを Go で構築するプロジェクト。

[![CI](https://github.com/tubasasakunn/ai-agent/actions/workflows/ci.yml/badge.svg?branch=main)](https://github.com/tubasasakunn/ai-agent/actions/workflows/ci.yml)
[![Go](https://img.shields.io/badge/Go-1.25.1-00ADD8?logo=go)](go.mod)
[![License](https://img.shields.io/badge/License-MIT-yellow.svg)](LICENSE)
[![Status](https://img.shields.io/badge/Status-alpha-orange)](docs/VERSIONING.md)
[![Latest](https://img.shields.io/badge/Latest-v0.5.0-blue)](CHANGELOG.md)

ルーター + 単一ツールパターン、4 段カスケードのコンテキスト縮約、
サブエージェント委譲、PEV サイクル + Verifier、3 段 Guard、JSON-RPC over stdio
によるラッパー統合といったエージェントハーネスの主要要素を 1 バイナリに集約する。
ラッパーからのカスタムツール / Guard / Verifier 登録に対応し、Python /
TypeScript / Swift の公式 SDK を提供する。

### SLLM 暴走対策の主要機能 (v0.4 / v0.5)

| カテゴリ | 機能 | 概要 |
| --- | --- | --- |
| ループ制御 | **toolBudget** (3.2) | 同一ツール N 回までの hard cap (prompt 除外 + execute 層 deny の二段構え) |
| ループ制御 | **finish 仮想ツール** (3.3) | `{"tool":"finish","arguments":{"answer":"..."}}` で Terminal/completed 即時 (デフォルト有効) |
| ループ制御 | **動的 reminder** (3.4) | 同一ツール 2 回以上 / 予算超過で自動警告 |
| ループ制御 | **内蔵 GoalJudge** (A2) | `judge: { builtin: "min_length:30" }` で応答長 / キーワード判定 |
| 精度向上 | **constraints プロトコル** (3.1) | `LLMConstraints` (tool_enum / json_schema / grammar) でラッパー側 constrained decoding |
| 精度向上 | **Router Self-Consistency** (3.5) | ルーター N 並列 + 多数決 (Wang et al. 2022) |
| 精度向上 | **ModelProfile** (3.8) | Gemma / Llama / Qwen 別プロンプト + Stop tokens + thinking tag strip |
| アーキ | **ReWOO loop** (3.6) | `loop: { type: "rewoo" }` で Planner / Executor / Solver の 3 段 (LLM 呼び出し 2 回固定) |
| 最適化 | **DSPy 最適化器** (3.7) | seed prompt + N mutation × benchmark でベスト探索 |
| 計測 | **`cmd/bench`** (3.9) | 同梱の API-Bank サブセット 20 タスクを実 SLLM で評価 |

詳細は [CHANGELOG.md](CHANGELOG.md) と各 SDK README を参照。

### `cmd/bench` で実 SLLM を評価

```bash
go build -o agent ./cmd/agent
go run ./cmd/bench \
    --dataset internal/bench/testdata/api_bank_subset.jsonl \
    --max-turns 8 \
    --model-profile gemma \
    --tool-budget shell:1 \
    --judge min_length:30 \
    -v
```

20 タスクを実行して合格率 / 平均 score / max_turns 到達率を表示する。

## Quickstart

### Go バイナリのビルド

```bash
go build -o agent ./cmd/agent
./agent  # stdin / stdout で JSON-RPC をしゃべるサーバーが起動
```

### Python SDK

```bash
pip install -e sdk/python
```

```python
import asyncio
from ai_agent import Client

async def main():
    async with Client.spawn(["./agent"]) as client:
        result = await client.agent_run(prompt="こんにちは")
        print(result.response)

asyncio.run(main())
```

### TypeScript SDK

```bash
cd sdk/js && npm install && npm run build
```

```ts
import { Client } from "@ai-agent/sdk";

const client = await Client.spawn(["./agent"]);
const result = await client.agentRun({ prompt: "こんにちは" });
console.log(result.response);
await client.close();
```

### Swift SDK

```swift
// Package.swift dependencies:
// .package(url: "https://github.com/tubasasakunn/agent-util.git", from: "0.5.0")

import AIAgent

let agent = Agent(config: AgentConfig(
    binary: "./agent",
    env: [
        "SLLM_ENDPOINT": "http://localhost:8080/v1/chat/completions",
        "SLLM_API_KEY": "sk-local",
    ],
    systemPrompt: "あなたは親切なアシスタントです。",
    maxTurns: 10,
    // v0.4/v0.5 暴走対策: tool 予算 + finish + ModelProfile
    toolScope: ToolScopeConfig(toolBudget: ["shell": 1]),
    modelProfile: ModelProfileConfig(name: "gemma")
))
try await agent.start()
let response = try await agent.input("こんにちは")
print(response)
await agent.close()
```

Swift SDK は AOM (Agent Object Model) を完全実装しており、`fork()` / `branch()` /
`batch()` / `context()` / `search()` などのコンポジション API が使える。詳細は
[`sdk/swift/README.md`](sdk/swift/README.md) 参照。

より実用的な例（ツール登録、ストリーミング、リモート Guard など）は
[`examples/`](examples/) を参照。

### 任意 API 形式の LLM を使いたい (Anthropic / Bedrock / ollama / mock)

Go コアはデフォルトで OpenAI 互換 HTTP API (`SLLM_ENDPOINT`) を叩く。
これを SDK 側のコールバックに差し替える `llm.execute` 逆 RPC (ADR-016)
で、任意の API 形式・モック・キャッシュ・PII マスキングが可能:

```python
# Python
from ai_agent import Agent, AgentConfig
def my_llm(req: dict) -> dict: ...  # OpenAI 互換 ChatRequest → ChatResponse
async with Agent(AgentConfig(binary="./agent", llm_handler=my_llm)) as agent:
    print(await agent.input("hi"))
```

詳細は各 SDK README の「LLM ハンドラ」節を参照。

## ドキュメント

| 種別                 | 場所                                                                |
| -------------------- | ------------------------------------------------------------------- |
| プロジェクト概要     | [CLAUDE.md](CLAUDE.md)                                              |
| API リファレンス     | [docs/api/](docs/api/) (overview / methods / concepts / errors)     |
| OpenRPC 仕様         | [docs/openrpc.json](docs/openrpc.json)                              |
| JSON Schema          | [docs/schemas/](docs/schemas/)                                      |
| 利用例               | [examples/](examples/) (Python / JS 各 5 例)                        |
| 変更履歴             | [CHANGELOG.md](CHANGELOG.md)                                        |
| バージョニング方針   | [docs/VERSIONING.md](docs/VERSIONING.md)                            |
| 設計判断 (ADR)       | [.claude/skills/decisions/](.claude/skills/decisions/)              |
| 検証ログ             | [.claude/skills/investigation/](.claude/skills/investigation/)      |

## プロジェクト構成

```
cmd/agent/        — バイナリのエントリポイント
internal/engine/  — エージェントループ、ルーター、状態遷移、Guard、PEV
internal/llm/     — OpenAI 互換クライアント、パース補正、リトライ
internal/context/ — コンテキスト管理、メッセージ履歴、4 段カスケード縮約
internal/rpc/     — JSON-RPC サーバー (stdin/stdout)
internal/mcp/     — MCP クライアント統合
internal/tools/   — ビルトインツール
pkg/protocol/     — JSON-RPC メッセージ型、イベント定義、Version 定数
pkg/tool/         — Tool interface、スキーマ定義
sdk/python/       — Python SDK
sdk/js/           — TypeScript SDK
docs/             — 公開 API ドキュメント / OpenRPC / JSON Schema
examples/         — Python / TS の利用例
```

## ステータス

`v0.5.0` (alpha)。`0.x` の間は minor バンプで破壊的変更を許容する
（semver 慣例）。`1.0.0` 以降で JSON-RPC API の安定化を約束する。

詳細は [docs/VERSIONING.md](docs/VERSIONING.md) を参照。

## リリース

| リソース             | 場所                                                                |
| -------------------- | ------------------------------------------------------------------- |
| 最新リリース         | [GitHub Releases](https://github.com/tubasasakunn/ai-agent/releases) |
| 変更履歴             | [CHANGELOG.md](CHANGELOG.md)                                        |
| v0.1.0 リリースノート | [docs/RELEASE_NOTES_v0.1.0.md](docs/RELEASE_NOTES_v0.1.0.md)        |
| リリース手順         | [docs/RELEASE.md](docs/RELEASE.md)                                  |
| リリースチェックリスト | [docs/RELEASE_CHECKLIST.md](docs/RELEASE_CHECKLIST.md)              |
| バージョニング方針   | [docs/VERSIONING.md](docs/VERSIONING.md)                            |

## 貢献

[docs/CONTRIBUTING.md](docs/CONTRIBUTING.md) を参照。

## ライセンス

[MIT](LICENSE)
