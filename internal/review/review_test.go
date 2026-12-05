package review

import "testing"

func TestDirectionWithoutKeywordsIsSkipped(t *testing.T) {
	result := Review(Config{Direction: "顺着情节自然推进", MinDirectionHits: 1}, "故事继续向前。")
	if !result.Pass || len(result.Skipped) != 1 || result.Scores["directionHits"] != 0 {
		t.Fatalf("result = %+v, want direction check skipped without rejecting", result)
	}
}

func TestOverlapStillRejectsWhenDirectionCheckIsSkipped(t *testing.T) {
	content := "山谷尽头亮起微光，他继续向前。"
	result := Review(Config{
		RecentChapters:   []string{content},
		Direction:        "顺着情节自然推进",
		NGramSize:        8,
		OverlapThreshold: 0.30,
		MinDirectionHits: 1,
	}, content)
	if result.Pass || len(result.Skipped) != 1 {
		t.Fatalf("result = %+v, want overlap rejection and skipped direction check", result)
	}
}
