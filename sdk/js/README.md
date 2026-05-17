# ai-agent TypeScript SDK (Node)

[![npm](https://img.shields.io/badge/package-%40ai--agent%2Fsdk-cb3837)](#インストール)
[![node](https://img.shields.io/badge/node-20+-339933)](#要件)
[![protocol](https://img.shields.io/badge/JSON--RPC-2.0-green)](../../docs/openrpc.json)

`ai-agent` の Go ハーネスを TypeScript / JavaScript から薄くラップする SDK。
子プロセスとして `agent --rpc` を起動し、stdio 越しに JSON-RPC 2.0 で通信する。

- **依存ゼロ** (Node 標準の `node:child_process` / `node:readline` のみ)
- ESM のみ。`dist/` から `.js` + `.d.ts` を出力
- `pkg/protocol/methods.go` / `docs/openrpc.json` と完全一致
- `AsyncIterable` ベースのストリーミング (`for await`)

> **位置付け**: この SDK は**低レベル**寄りで、`Agent.run()` `Agent.runStream()`
> に集中している。Python / Swift にあるような `fork()` / `branch()` / `batch()` /
> `search()` などの AOM 高レベル API は未実装。AOM 相当の操作が必要なら
> `agent['_rpc'].call("session.history" or "session.inject", ...)` を直接叩く。

## 目次

1. [TL;DR](#tldr)
2. [要件](#要件)
3. [インストール](#インストール)
4. [クイックスタート](#クイックスタート)
5. [API リファレンス](#api-リファレンス)
6. [設定リファレンス](#設定リファレンス)
7. [ツール / ガード / ベリファイア](#ツール--ガード--ベリファイア)
8. [MCP 統合](#mcp-統合)
9. [ストリーミング](#ストリーミング)
10. [LLM ハンドラ (任意 API 形式で叩く)](#llm-ハンドラ-任意-api-形式で叩く)
11. [エラーハンドリング](#エラーハンドリング)
12. [Bun / Deno](#bun--deno)
13. [テスト](#テスト)
14. [トラブルシューティング](#トラブルシューティング)

## TL;DR

```ts
import { Agent } from '@ai-agent/sdk';

const agent = new Agent({
  binaryPath: './agent',
  env: {
    SLLM_ENDPOINT: 'http://localhost:8080/v1/chat/completions',
    SLLM_API_KEY: 'sk-xxx',
  },
});
await agent.start();
try {
  await agent.configure({ max_turns: 5, system_prompt: 'あなたは親切なアシスタントです。' });
  const r = await agent.run('こんにちは');
  console.log(r.response);
} finally {
  await agent.close();
}
```

## 要件

- Node.js 20+ / Bun / Deno (`node:` specifier 経由)
- ビルド済みの `agent` バイナリ
- SLLM サーバ (OpenAI 互換)

## インストール

```bash
# 1. Go バイナリをビルド (リポジトリルートで)
go build -o agent ./cmd/agent/

# 2. SDK をビルド
cd sdk/js
npm install
npm run build
```

他プロジェクトから利用する場合:

```bash
# 兄弟プロジェクトから
npm install ../ai-agent/sdk/js
# あるいは
pnpm link ../ai-agent/sdk/js
```

## クイックスタート

### 1. 最小実行

```ts
import { Agent } from '@ai-agent/sdk';

const agent = new Agent({ binaryPath: './agent' });
await agent.start();
try {
  const r = await agent.run('こんにちは');
  console.log(r.response);
} finally {
  await agent.close();
}
```

TC39 explicit-resource-management が使えるなら:

```ts
await using agent = await Agent.open({ binaryPath: './agent' });
const r = await agent.run('hi');
console.log(r.response);
```

### 2. ツールを登録

```ts
import { readFile } from 'node:fs/promises';
import { Agent, tool } from '@ai-agent/sdk';

const readFileTool = tool<{ path: string }>({
  name: 'read_file',
  description: 'UTF-8 のテキストファイルを読む',
  parameters: {
    type: 'object',
    properties: { path: { type: 'string' } },
    required: ['path'],
    additionalProperties: false,
  },
  readOnly: true,
  handler: async ({ path }) => readFile(path, 'utf8'),
});

const agent = new Agent({ binaryPath: './agent' });
await agent.start();
try {
  await agent.registerTools(readFileTool);
  const r = await agent.run('README.md を要約して');
  console.log(r.response);
} finally {
  await agent.close();
}
```

handler は `args` を引数に取り、`string` / `ToolExecuteResult` / その他
(`String(...)` で文字列化) を返す。

### 3. ガード + ストリーミング

```ts
import { Agent, inputGuard } from '@ai-agent/sdk';

const noSecrets = inputGuard('no_secrets', (input) =>
  input.toLowerCase().includes('password')
    ? { decision: 'deny', reason: 'looks like a secret' }
    : { decision: 'allow' },
);

const agent = new Agent({ binaryPath: './agent' });
await agent.start();
try {
  await agent.registerGuards(noSecrets);
  await agent.configure({
    max_turns: 8,
    permission: { enabled: true, allow: ['read_file'] },
    guards: { input: ['no_secrets'] },
    streaming: { enabled: true },
  });

  for await (const ev of agent.runStream('README を案内して')) {
    if (ev.kind === 'delta') process.stdout.write(ev.text);
    else if (ev.kind === 'end') console.log('\n---', ev.result.reason);
  }
} finally {
  await agent.close();
}
```

## API リファレンス

### `Agent`

```ts
class Agent {
  constructor(opts?: AgentOptions);

  // ライフサイクル
  start(): Promise<void>;
  close(): Promise<void>;
  static open(opts?: AgentOptions): Promise<Agent>;
  [Symbol.asyncDispose](): Promise<void>;       // await using 用
  readonly stderrOutput: string;                 // 子プロセスの stderr

  // 設定 / 会話
  configure(config: AgentConfig): Promise<string[]>;
  run(prompt: string, opts?: RunOptions): Promise<AgentResult>;
  runStream(prompt: string, opts?: RunOptions): AsyncIterable<StreamEvent>;
  abort(reason?: string): Promise<boolean>;

  // 登録
  registerTools(...tools: ToolDefinition[]): Promise<number>;
  registerGuards(...guards: GuardDefinition[]): Promise<number>;
  registerVerifiers(...verifiers: VerifierDefinition[]): Promise<number>;
  registerMCP(opts: MCPOptions): Promise<string[]>;
}
```

```ts
interface AgentOptions {
  binaryPath?: string;                            // default: "agent" (PATH lookup)
  env?: Record<string, string>;                   // 子プロセスへ追加する環境変数
  cwd?: string;
  stderr?: 'inherit' | 'pipe' | 'ignore';         // default: "pipe"
}

interface RunOptions {
  maxTurns?: number;
  onDelta?: (text: string, turn: number) => void | Promise<void>;
  onStatus?: (usageRatio: number, tokenCount: number, tokenLimit: number) => void | Promise<void>;
  timeoutMs?: number;
}

interface MCPOptions {
  command?: string;
  args?: string[];
  env?: Record<string, string>;
  transport?: 'stdio' | 'sse';
  url?: string;
}

type StreamEvent =
  | { kind: 'delta'; text: string; turn: number }
  | { kind: 'status'; usageRatio: number; tokenCount: number; tokenLimit: number }
  | { kind: 'end'; result: AgentResult };
```

### 戻り値型

```ts
interface AgentResult {
  response: string;
  reason: string;        // "completed" / "max_turns" / "aborted" / ...
  turns: number;
  usage: UsageInfo;
}

interface UsageInfo {
  prompt_tokens: number;
  completion_tokens: number;
  total_tokens: number;
}
```

### ヘルパー関数

```ts
function tool<P>(opts: ToolOptions<P>): ToolDefinition<P>;
function inputGuard(name: string, fn: InputGuardFn): GuardDefinition;
function toolCallGuard(name: string, fn: ToolCallGuardFn): GuardDefinition;
function outputGuard(name: string, fn: OutputGuardFn): GuardDefinition;
function verifier(name: string, fn: VerifierFn): VerifierDefinition;
```

## 設定リファレンス

`AgentConfig` は **snake_case** キーで Go core にそのまま流れる。Python /
Swift と完全に同じ構造。`undefined` のフィールドは送信前に除去される。

```ts
interface AgentConfig {
  max_turns?: number;
  system_prompt?: string;
  token_limit?: number;
  work_dir?: string;

  delegate?: DelegateConfig;
  coordinator?: CoordinatorConfig;
  compaction?: CompactionConfig;
  permission?: PermissionConfig;
  guards?: GuardsConfig;
  verify?: VerifyConfig;
  tool_scope?: ToolScopeConfig;
  reminder?: ReminderConfig;
  streaming?: StreamingConfig;
}
```

| サブ設定             | 主なフィールド                                                   |
| -------------------- | ---------------------------------------------------------------- |
| `DelegateConfig`     | `enabled`, `max_chars`                                           |
| `CoordinatorConfig`  | `enabled`, `max_chars`                                           |
| `CompactionConfig`   | `enabled`, `budget_max_chars`, `keep_last`, `target_ratio`, `summarizer` |
| `PermissionConfig`   | `enabled`, `deny: string[]`, `allow: string[]`                   |
| `GuardsConfig`       | `input: string[]`, `tool_call: string[]`, `output: string[]`     |
| `VerifyConfig`       | `verifiers: string[]`, `max_step_retries`, `max_consecutive_failures` |
| `ToolScopeConfig`    | `max_tools`, `include_always: string[]`                          |
| `ReminderConfig`     | `threshold`, `content`                                           |
| `StreamingConfig`    | `enabled`, `context_status`                                      |

完全な型は [`src/config.ts`](./src/config.ts) を参照。

## ツール / ガード / ベリファイア

### `tool()`

```ts
const myTool = tool<{ x: number; y: number }>({
  name: 'add',
  description: '2 つの整数を加算',
  parameters: {
    type: 'object',
    properties: { x: { type: 'integer' }, y: { type: 'integer' } },
    required: ['x', 'y'],
    additionalProperties: false,
  },
  readOnly: true,
  handler: ({ x, y }) => String(x + y),
});
```

戻り値は `string` / `{ content, is_error?, metadata? }` / 任意値 (string 化)。

### ガード

`{ decision, reason? }` を返す関数を登録する。`decision` は
`"allow" | "deny" | "tripwire"`。

```ts
import { inputGuard, toolCallGuard, outputGuard } from '@ai-agent/sdk';

const inp = inputGuard('no_secrets', (input) =>
  input.includes('password') ? { decision: 'deny', reason: '...' } : { decision: 'allow' });

const tc  = toolCallGuard('fs_root_only', (toolName, args) => /* ... */);

const out = outputGuard('pii_redactor', (output) => /* ... */);
```

登録: `agent.registerGuards(inp, tc, out)`、有効化: `configure({ guards: { input: ['no_secrets'], ... } })`。

### ベリファイア

```ts
import { verifier } from '@ai-agent/sdk';

const nonEmpty = verifier('non_empty', (toolName, args, result) => ({
  passed: result.trim().length > 0,
  summary: result.trim().length > 0 ? 'ok' : 'empty result',
}));

await agent.registerVerifiers(nonEmpty);
await agent.configure({ verify: { verifiers: ['non_empty'] } });
```

## MCP 統合

```ts
// stdio
const tools = await agent.registerMCP({
  transport: 'stdio',
  command: 'uvx',
  args: ['mcp-server-fetch'],
  env: { FOO: 'bar' },
});

// SSE
await agent.registerMCP({ transport: 'sse', url: 'https://...' });
```

返り値は MCP サーバが公開するツール名の配列。

## ストリーミング

### コールバック方式 (`run`)

```ts
await agent.run('長めの説明をして', {
  onDelta: (text, turn) => process.stdout.write(text),
  onStatus: (ratio) => console.log(`[ctx ${(ratio * 100).toFixed(0)}%]`),
});
```

### イベント方式 (`runStream`)

```ts
for await (const ev of agent.runStream('...')) {
  switch (ev.kind) {
    case 'delta':  process.stdout.write(ev.text); break;
    case 'status': console.log('ctx', ev.usageRatio); break;
    case 'end':    console.log('done', ev.result.reason); break;
  }
}
```

事前に `streaming: { enabled: true }` を `configure` で設定すること。

## LLM ハンドラ (任意 API 形式で叩く)

Go ハーネスはデフォルトで `SLLM_ENDPOINT` の OpenAI 互換 HTTP API を叩く。
**OpenAI 非互換 API (Anthropic / Bedrock / Vertex AI / ollama / 独自プロキシ等)
を使いたい、あるいはテスト時に LLM をモックしたい場合**は、`setLLMHandler` で
ハンドラを登録し、`configure` で `llm.mode="remote"` を指定する (ADR-016)。

指定すると、コアの **すべての ChatCompletion 呼び出し** (ルーター / 応答生成 /
ジャッジ / コンテキスト要約) が `llm.execute` 逆 RPC として TypeScript ハンドラ
に転送される。

```ts
import { Agent, type LLMHandler } from '@ai-agent/sdk';

const myLLM: LLMHandler = async (request) => {
  // request は OpenAI 互換 ChatRequest dict
  // ここで Anthropic / Bedrock / ollama / mock 等に変換して叩く
  // OpenAI 互換 ChatResponse dict を返す
  return {
    id: 'wrapper-1',
    object: 'chat.completion',
    created: 0,
    model: String(request.model ?? 'custom'),
    choices: [{
      index: 0,
      message: { role: 'assistant', content: '...' },
      finish_reason: 'stop',
    }],
    usage: { prompt_tokens: 0, completion_tokens: 0, total_tokens: 0 },
  };
};

const agent = new Agent({ binaryPath: './agent' });
await agent.start();
agent.setLLMHandler(myLLM);                       // configure より前に
await agent.configure({ llm: { mode: 'remote' } });
const r = await agent.run('hi');
// SLLM_ENDPOINT は不要 (使われない)
```

タイムアウトを明示する場合:

```ts
await agent.configure({ llm: { mode: 'remote', timeout_seconds: 180 } });
```

### 注意点

- ルーターは JSON mode で `{"tool":..., "arguments":..., "reasoning":...}` を
  期待する。ハンドラ側で `request.response_format?.type === 'json_object'`
  を見て **必ず有効な JSON を返す** こと
- 例外を投げると JSON-RPC エラーとして ChatCompletion が失敗する
- ストリーミング (`streaming.enabled=true`) と `llm.mode="remote"` を併用しても
  delta 通知は飛ばない (ハンドラ完了後に 1 回まとめて配信)
- `llm.mode` 未指定 / `'http'` のときは従来通り SLLM_ENDPOINT の HTTP API を叩く
- 動作確認の最小例: `sdk/js/test/e2e.test.ts` の
  `llm.mode=remote routes ChatCompletion to setLLMHandler` テスト

## エラーハンドリング

```ts
import { AgentError, AgentBusy, AgentAborted, ToolError, GuardDenied } from '@ai-agent/sdk';

try {
  await agent.run('...');
} catch (e) {
  if (e instanceof GuardDenied) { /* ... */ }
  else if (e instanceof AgentBusy) { /* ... */ }
  else if (e instanceof AgentAborted) { /* ... */ }
  else if (e instanceof ToolError) { /* ... */ }
  else if (e instanceof AgentError) { /* ... */ }
}
```

| クラス         | JSON-RPC code      | 発生条件                                       |
| -------------- | ------------------ | ---------------------------------------------- |
| `AgentBusy`    | `-32002`           | 既に別の `agent.run` が実行中                  |
| `AgentAborted` | `-32003`           | `agent.abort` でキャンセル                      |
| `ToolError`    | `-32000` / `-32001`| ツールが見つからない / 実行失敗                |
| `GuardDenied`  | `-32005`           | ガードが `deny` / `tripwire` を返した          |
| `AgentError`   | その他              | SDK 基底クラス                                  |

## Bun / Deno

`node:child_process` と `node:readline` しか使わないので、両者でも動くはず:

```bash
# Bun
bun run dist/index.js

# Deno (spawn/stdio に --allow-* が必要)
deno run --allow-read --allow-run dist/index.js
```

テストは `vitest` を使うため Node が必要。`dist/` の成果物自体は 3 ランタイム
共通で動く。

## テスト

```bash
cd sdk/js
npm test                            # ユニット (バイナリ不要)

# E2E (実バイナリ + 実 LLM)
go build -o ../../agent ../../cmd/agent/
AGENT_BINARY="$(pwd)/../../agent" npm test
```

## トラブルシューティング

| 症状                                                          | 対処                                                       |
| ------------------------------------------------------------- | ---------------------------------------------------------- |
| `ENOENT: spawn ... ENOENT`                                    | `binaryPath` が正しいか、バイナリ実行権限を確認            |
| 子プロセスが起動しない                                          | `stderr: 'inherit'` を指定して `agent --rpc` のエラーを見る |
| `for await` がブロックされる                                    | `streaming: { enabled: true }` を `configure` で設定        |
| `cannot find module '@ai-agent/sdk'`                          | `npm run build` でビルドし、`dist/index.js` の存在を確認    |
| `agent.stderrOutput` で core の標準エラー出力を取得できる        | デバッグに活用                                              |

## v0.3.0 / v0.4.0 / v0.5.0 のプロトコル拡張について

最新の Go コア / JSON-RPC プロトコル拡張 (詳細は [CHANGELOG.md](../../CHANGELOG.md)
と Swift SDK の README 参照):

### v0.3.0 (基盤)

- `server.info` RPC (ADR-018)
- `context.status` の `last_event` / `compaction_delta` (ADR-022)
- `llm.execute` の `session_id` / `call_index` (ADR-023)
- `ToolScopeConfig.tool_budget` (ADR-020)
- `JudgeConfig.builtin` (ADR-021)
- `max_turns` 到達を Result 正常リターンに (ADR-017, **破壊的変更**)

### v0.4.0 (SLLM 暴走対策 9 機能)

- `LLMConstraints` (`tool_enum` / `json_schema` / `grammar`) — ラッパー側
  constrained decoding (3.1)
- Execution-level toolBudget enforce — `tool_budget_exceeded` Reason (3.2)
- `FinishConfig` — `finish` 仮想ツール自動注入 (デフォルト有効, 3.3)
- 動的 reminder — 同一ツール 2 回以上 / 予算超過で自動警告 (3.4)
- `RouterConfig.self_consistency` — N 並列ルーター多数決 (3.5)
- `ModelProfileConfig` — generic/gemma/llama/qwen 別プロンプト (3.8)

### v0.5.0 (フル実装)

- `LoopConfig.type = "rewoo"` — Planner/Executor/Solver の 3 段ループ
  (ADR-024 accepted, LLM 呼び出し 2 回固定)
- `internal/engine/optimizer` — DSPy 風 systemPrompt 最適化 (ADR-025 accepted)
- `cmd/bench` — 実 SLLM でベンチマーク CLI

### Node SDK の対応状況 (v0.5.0)

| プロトコル拡張                | Node SDK での反映 |
| ----------------------------- | ------------------ |
| `max_turns` 正常リターン       | プロトコル変更だけで自動反映 |
| `tool_budget`                  | `configure({tool_scope: {tool_budget: {shell: 1}}})` |
| `JudgeConfig.builtin`          | `configure({judge: {builtin: "min_length:30"}})` |
| `FinishConfig.enabled`         | `configure({finish: {enabled: false}})` (デフォルト true) |
| `ModelProfileConfig.name`      | `configure({model_profile: {name: "gemma"}})` |
| `RouterConfig.self_consistency` | `configure({router: {self_consistency: {n: 3}}})` |
| `LoopConfig.type = "rewoo"`    | `configure({loop: {type: "rewoo"}})` |
| `LLMConstraints`               | ハンドラに渡されないので現状利用不可 |
| `server.info`                  | `rawCall("server.info", {})` で呼べる |
| `context.status` 新フィールド  | 生 params から読む必要 |
| `llm.execute.session_id`       | ハンドラに渡されないので現状利用不可 |

各設定は **オブジェクト渡しで動作する**。高レベル API ラッパー
(`setLLMHandlerWithConstraints` 等の Swift 相当) は将来の minor リリースで追加予定。

`cmd/bench` は Go バイナリなので言語非依存で利用可能:

```bash
go run ./cmd/bench --dataset internal/bench/testdata/api_bank_subset.jsonl -v
```

## 参考

- [`../../docs/openrpc.json`](../../docs/openrpc.json) — OpenRPC 1.2.6 完全仕様
- [`../../docs/schemas/`](../../docs/schemas/) — 各型の JSON Schema
- [`../../docs/BINARY_DISTRIBUTION.md`](../../docs/BINARY_DISTRIBUTION.md) — バイナリ配布レシピ
- [`../../pkg/protocol/methods.go`](../../pkg/protocol/methods.go) — Go 側の真実の源
- [`../README.md`](../README.md) — SDK 全体のハブ
- [`../swift/`](../swift/) — 兄弟 Swift SDK (v0.3.0 の新機能は Swift で先行実装)
- [`../python/`](../python/) — 兄弟 Python SDK (同じプロトコル、AOM 完全実装)
- [`../swift/`](../swift/) — 兄弟 Swift SDK (AOM 完全実装)
- ADR-001 (JSON-RPC over stdio), ADR-013 (RemoteTool アダプタ)
