package optimizer

import (
	"reflect"
	"strings"
)

// funcPointer は MutationStrategy の関数ポインタを uintptr で取り出す。
// strategyName での同定に使う。
func funcPointer(fn MutationStrategy) uintptr {
	return reflect.ValueOf(fn).Pointer()
}

// MutationStrategy は seed prompt から variant を生成する関数 (v0.6.0 以降)。
//
// 各 strategy は決定論的: 同じ seed に同じ strategy を当てれば必ず同じ出力。
// 利用者の再現性確保のため、ランダム要素は持たない。
type MutationStrategy func(seed string) string

// 内蔵 mutation strategy 群 (v0.6.0 で SimpleOptimizer から呼ばれる)。
//
// v0.4.0 では関数定義のみ、未呼び出し (unused 警告は許容)。

// AppendJSONOnlyHint は seed の末尾に強い JSON 出力指示を追加する。
func AppendJSONOnlyHint(seed string) string {
	return seed + "\n\nIMPORTANT: Respond with the JSON object only. No prose."
}

// PrependSystemRole は「You are a precise JSON router.」のような役割定義を冒頭に追加。
func PrependSystemRole(seed string) string {
	return "You are a precise JSON router. " + seed
}

// AppendFewShot は seed の末尾に few-shot 例を 1 つ追加する。
//
// v0.6.0 では cases から動的に few-shot を選ぶ予定。v0.4 では固定例。
func AppendFewShot(seed string) string {
	const example = `

Example:
User: "List files in /tmp"
Router output: {"tool": "list_files", "arguments": {"path": "/tmp"}, "reasoning": "user asked to list files"}
`
	return seed + example
}

// EmphasizeNoneRoute は「ツール不要なら必ず 'none' を選べ」を強調する文を末尾に。
func EmphasizeNoneRoute(seed string) string {
	return seed + "\n\nIf you can answer without any tool, you MUST set tool='none'."
}

// AllStrategies は内蔵 strategy のリスト (v0.6 で SimpleOptimizer.MaxVariants と
// 組み合わせて使う)。
var AllStrategies = []MutationStrategy{
	AppendJSONOnlyHint,
	PrependSystemRole,
	AppendFewShot,
	EmphasizeNoneRoute,
}

// IsTrivialPrompt はテスト用ヘルパ: seed があまりに短いか空かを判定する。
// optimizer.Compile が seed 検証に使う。
func IsTrivialPrompt(s string) bool {
	return len(strings.TrimSpace(s)) < 10
}

// sameFunc は 2 つの MutationStrategy が同じ関数か (reflect 経由) を判定する。
//
// strategyName が AllStrategies 内の名前を引くために使う。利用者が自前で
// MutationStrategy を渡した場合は "custom" になる。
func sameFunc(a, b MutationStrategy) bool {
	if a == nil || b == nil {
		return a == nil && b == nil
	}
	return funcPointer(a) == funcPointer(b)
}

