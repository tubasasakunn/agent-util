package engine

// ModelProfile はモデル別の prompt / parser / stop token などをまとめた設定 (3.8)。
//
// Gemma / Llama / Qwen など SLM ごとに「JSON mode が効きやすいプロンプト書式」
// 「停止トークン」「思考タグ <think> の有無」などの癖が異なる。ai-agent は
// デフォルトで一般的な OpenAI 互換 ChatRequest を組み立てるが、特定モデルで
// 動作させる場合は ModelProfile を当てると挙動を調整できる。
type ModelProfile struct {
	// Name は識別用ラベル。"gemma-3" / "llama-3.2" / "qwen-2.5" / "generic" 等。
	Name string

	// RouterSystemPrefix は router プロンプトの先頭に追加する文字列。
	// 例: Gemma は "<start_of_turn>system\n" のような独自トークンを必要としない
	// ので空文字。Qwen の thinking 系では "/no_think" の付与を推奨する場合に使う。
	RouterSystemPrefix string

	// RouterJSONOnlyHint は router プロンプトの末尾に追加する強調文。
	// 「JSON 以外を出すな」を model 別に強める。空ならデフォルト指示のまま。
	RouterJSONOnlyHint string

	// StopTokens は ChatRequest.Stop に渡す停止文字列。
	// 例: Llama-3 では "<|eot_id|>" を入れることで停止精度が上がるケースがある。
	StopTokens []string

	// StripThinkTags が true なら、LLM 応答中の <think>...</think> ブロックを
	// router parse 前に取り除く (Qwen-thinking / DeepSeek-R1 系)。
	StripThinkTags bool
}

// 内蔵プロファイル (3.8)。
//
// 利用は AgentConfig.modelProfile / WithModelProfile から。
var (
	// GenericProfile はデフォルト。プロンプト調整なし。
	GenericProfile = &ModelProfile{
		Name: "generic",
	}

	// GemmaProfile は Gemma 3 / Gemma 4 系。JSON mode は概ね素直だが、
	// "Respond with valid JSON only." のような末尾強調が効きやすい。
	GemmaProfile = &ModelProfile{
		Name:               "gemma",
		RouterJSONOnlyHint: "Output the JSON object directly. Do not add any prefix, suffix, or explanation outside the JSON.",
	}

	// LlamaProfile は Llama 3.2 / Llama 3.3 系。
	// "Strictly respond with..." の強い命令が効く。
	LlamaProfile = &ModelProfile{
		Name:               "llama",
		RouterJSONOnlyHint: "Strictly respond with the JSON object only. Any text outside the JSON will be treated as an error.",
		StopTokens:         []string{"<|eot_id|>"},
	}

	// QwenProfile は Qwen 2.5 系。
	// thinking 系モデルは <think>...</think> ブロックを出すので strip する。
	QwenProfile = &ModelProfile{
		Name:               "qwen",
		RouterJSONOnlyHint: "/no_think\nReturn JSON only.",
		StripThinkTags:     true,
	}
)

// stripThinkTags は <think>...</think> ブロックを応答テキストから取り除く (3.8)。
// Qwen-thinking / DeepSeek-R1 のような thinking モデル向け。
//
// 単純なマッチで <think>...</think> を空文字に置換するだけ。マッチしなければ
// 入力をそのまま返す。ネスト未対応 (実用上 thinking ブロックは平坦)。
func stripThinkTags(s string) string {
	const open, close_ = "<think>", "</think>"
	out := s
	for {
		i := indexOf(out, open)
		if i < 0 {
			break
		}
		j := indexOf(out[i:], close_)
		if j < 0 {
			// 閉じタグがない: 開きタグ以降全部を削除
			out = out[:i]
			break
		}
		out = out[:i] + out[i+j+len(close_):]
	}
	return out
}

// indexOf は strings.Index の lightweight 版 (循環依存防止のため自前)。
func indexOf(s, sub string) int {
	if len(sub) == 0 {
		return 0
	}
	if len(sub) > len(s) {
		return -1
	}
	for i := 0; i+len(sub) <= len(s); i++ {
		if s[i:i+len(sub)] == sub {
			return i
		}
	}
	return -1
}

// ModelProfileByName は名前文字列から内蔵プロファイルを引く。
// 未知名は GenericProfile を返す。
func ModelProfileByName(name string) *ModelProfile {
	switch name {
	case "gemma", "gemma-3", "gemma-4", "gemma-e2b":
		return GemmaProfile
	case "llama", "llama-3", "llama-3.2", "llama-3.3":
		return LlamaProfile
	case "qwen", "qwen-2", "qwen-2.5":
		return QwenProfile
	default:
		return GenericProfile
	}
}
