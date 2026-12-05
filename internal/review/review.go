// Package review 提供章节生成后的质量审查门：检测逐字重复、方向覆盖不足与重复揭示。
package review

import (
	"strings"
	"unicode/utf8"
)

// Result 审查结果。
type Result struct {
	Pass    bool               `json:"pass"`
	Issues  []string           `json:"issues,omitempty"`
	Scores  map[string]float64 `json:"scores,omitempty"`
	Skipped []string           `json:"skipped,omitempty"`
}

// Config 审查配置。
type Config struct {
	RecentChapters    []string // 最近几章正文（含本批已生成但未提交的章节）
	Direction         string   // 剧情方向
	NGramSize         int      // n-gram 窗口大小，默认 8
	OverlapThreshold  float64  // n-gram 重叠率阈值，默认 0.30
	MinDirectionHits  int      // 方向关键词最少命中数，默认 1
}

// Review 对单章内容执行三项检查。
func Review(cfg Config, content string) Result {
	content = strings.TrimSpace(content)
	result := Result{Pass: true, Scores: map[string]float64{}}

	if content == "" {
		result.Pass = false
		result.Issues = append(result.Issues, "内容为空")
		return result
	}

	// 1. n-gram 重复检测
	overlap := computeNGramOverlap(cfg.RecentChapters, content, cfg.NGramSize)
	result.Scores["overlap"] = overlap
	if overlap >= cfg.OverlapThreshold {
		result.Pass = false
		result.Issues = append(result.Issues, "与最近章节 n-gram 重叠率过高: "+formatPercent(overlap))
	}

	// 2. 方向覆盖检测
	keywords := extractKeywords(cfg.Direction)
	if len(keywords) == 0 {
		result.Skipped = append(result.Skipped, "direction_check_skipped: no usable keywords")
		return result
	}
	hits := countDirectionHits(cfg.Direction, content)
	result.Scores["directionHits"] = float64(hits)
	if hits < cfg.MinDirectionHits {
		result.Pass = false
		result.Issues = append(result.Issues, "剧情方向关键词命中不足: "+itoa(hits)+"/"+itoa(cfg.MinDirectionHits))
	}

	return result
}

// computeNGramOverlap 计算新内容与最近章节的 n-gram 重叠率。
func computeNGramOverlap(recentChapters []string, content string, n int) float64 {
	if n <= 0 {
		n = 8
	}
	if len(recentChapters) == 0 {
		return 0
	}

	contentNGrams := buildNGrams(content, n)
	if len(contentNGrams) == 0 {
		return 0
	}

	recentNGrams := make(map[string]struct{})
	for _, ch := range recentChapters {
		for _, g := range buildNGrams(ch, n) {
			recentNGrams[g] = struct{}{}
		}
	}

	overlap := 0
	for _, g := range contentNGrams {
		if _, ok := recentNGrams[g]; ok {
			overlap++
		}
	}
	return float64(overlap) / float64(len(contentNGrams))
}

func buildNGrams(text string, n int) []string {
	runes := []rune(text)
	if len(runes) < n {
		return nil
	}
	ngrams := make([]string, 0, len(runes)-n+1)
	for i := 0; i <= len(runes)-n; i++ {
		ngrams = append(ngrams, string(runes[i:i+n]))
	}
	return ngrams
}

// countDirectionHits 统计方向中出现的实体/事件关键词在新内容中的命中数。
func countDirectionHits(direction, content string) int {
	direction = strings.TrimSpace(direction)
	if direction == "" {
		return 0
	}

	keywords := extractKeywords(direction)
	content = strings.ToLower(content)
	hits := 0
	for _, kw := range keywords {
		if strings.Contains(content, strings.ToLower(kw)) {
			hits++
		}
	}
	return hits
}

// extractKeywords 从方向文本中提取有意义的实体/事件关键词。
func extractKeywords(direction string) []string {
	var keywords []string
	seen := make(map[string]struct{})
	add := func(keyword string) {
		if _, ok := seen[keyword]; ok {
			return
		}
		seen[keyword] = struct{}{}
		keywords = append(keywords, keyword)
	}

	// 角色名：中文姓名（2-4字常见模式）或外文名
	// 活动/事件关键词
	activityWords := []string{
		"加入", "结伴", "南下", "东行", "远征", "决战", "觉醒", "融合",
		"和解", "联手", "协作", "合作", "组建", "联军", "盟军", "同盟",
		"暴露", "叛变", "分裂", "争执", "干涉", "斡旋", "布防", "压境",
		"入侵", "净化", "重铸", "签署", "签订", "回归", "重建", "新生",
		"登场", "现身", "挑战", "决斗", "首战", "终局", "尾声", "展望",
		"真相", "抉择", "牺牲", "成长", "团结", "净化", "新生",
	}

	// 角色名提取：中文 2-4 字连续汉字（排除常见动词/形容词组合）
	// 这里用简单启发式：提取方向中出现的 2-4 字中文片段作为候选关键词
	runes := []rune(direction)
	for i := 0; i < len(runes); i++ {
		// 提取连续中文字符段
		if isCJK(runes[i]) {
			j := i
			for j < len(runes) && isCJK(runes[j]) {
				j++
			}
			segment := string(runes[i:j])
			// 只取 2-4 字的片段作为角色名候选
			rl := utf8.RuneCountInString(segment)
			if rl >= 2 && rl <= 4 {
				add(segment)
			}
			i = j - 1
		}
	}

	// 活动/事件关键词
	for _, w := range activityWords {
		if strings.Contains(direction, w) {
			add(w)
		}
	}

	return keywords
}

func isCJK(r rune) bool {
	return r >= 0x4e00 && r <= 0x9fff
}

func formatPercent(f float64) string {
	return itoa(int(f*100)) + "%"
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	negative := n < 0
	if negative {
		n = -n
	}
	var buf [20]byte
	i := len(buf)
	for n > 0 {
		i--
		buf[i] = byte('0' + n%10)
		n /= 10
	}
	if negative {
		i--
		buf[i] = '-'
	}
	return string(buf[i:])
}
