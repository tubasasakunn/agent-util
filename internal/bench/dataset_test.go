package bench

import (
	"testing"
)

func TestLoadAPIBankSubset(t *testing.T) {
	cases, err := LoadCasesFromFile("testdata/api_bank_subset.jsonl")
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	if len(cases) < 15 {
		t.Errorf("expected at least 15 cases, got %d", len(cases))
	}

	// 4 グループ (single / chain / none / budget) の存在確認
	groups := map[string]int{"single": 0, "chain": 0, "none": 0, "budget": 0}
	for _, c := range cases {
		for prefix := range groups {
			if len(c.ID) > len(prefix) && c.ID[:len(prefix)] == prefix {
				groups[prefix]++
			}
		}
	}
	for prefix, count := range groups {
		if count == 0 {
			t.Errorf("no case in group %q", prefix)
		}
	}
}

func TestScoreCase_AllPass(t *testing.T) {
	c := Case{
		ID:             "test-1",
		ExpectedTools:  []string{"echo"},
		ForbiddenTools: []string{"shell"},
		ContainsAnyOf:  []string{"hello"},
		MaxTurns:       3,
	}
	r := ScoreCase(c, "hello world", []string{"echo"}, 2)
	if !r.Passed {
		t.Errorf("expected Passed, got reasons: %v", r.FailureReasons)
	}
	if r.Score < 0.99 {
		t.Errorf("expected near 1.0 score, got %f", r.Score)
	}
}

func TestScoreCase_MissingExpectedTool(t *testing.T) {
	c := Case{
		ExpectedTools: []string{"echo", "now"},
		ContainsAnyOf: []string{"x"},
	}
	r := ScoreCase(c, "x", []string{"echo"}, 1)
	// echo はある (0.3 加点なし)、forbidden なし (0.2 加点)、contains はある (0.5 加点)
	// = 0.7
	if r.Score < 0.69 || r.Score > 0.71 {
		t.Errorf("score = %f, want ~0.7", r.Score)
	}
}

func TestScoreCase_ForbiddenToolViolation(t *testing.T) {
	c := Case{
		ForbiddenTools: []string{"shell"},
		ContainsAnyOf:  []string{"y"},
	}
	r := ScoreCase(c, "y", []string{"shell"}, 1)
	// contains 0.5、expected (空なのでスキップ) 0.3、forbidden 違反 で 0.2 なし
	// = 0.5 + 0.3 = 0.8
	if r.Score < 0.79 || r.Score > 0.81 {
		t.Errorf("score = %f, want ~0.8", r.Score)
	}
	// failure reason に forbidden_tool が入っている
	found := false
	for _, r := range r.FailureReasons {
		if r == "forbidden tool called: shell" {
			found = true
		}
	}
	if !found {
		t.Errorf("FailureReasons should mention forbidden tool, got %v", r.FailureReasons)
	}
}

func TestScoreCase_MaxTurnsExceeded(t *testing.T) {
	c := Case{
		ContainsAnyOf: []string{"ok"},
		MaxTurns:      3,
	}
	r := ScoreCase(c, "ok", nil, 10)
	// 全項目 pass で 1.0 × 0.8 = 0.8
	if r.Score < 0.79 || r.Score > 0.81 {
		t.Errorf("score = %f, want ~0.8 (penalty applied)", r.Score)
	}
}
