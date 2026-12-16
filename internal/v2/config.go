package v2

import (
	"encoding/json"
	"fmt"
	"hash/fnv"
	"math"
	"math/rand"
	"sync/atomic"
	"time"
)

var idCounter atomic.Int64

// newV2ID 生成进程内唯一的 ID。旧实现仅用 UnixNano，在紧凑循环里会撞主键。
func newV2ID() string {
	n := idCounter.Add(1)
	return fmt.Sprintf("%d_%d", time.Now().UnixNano(), n)
}

func configMap(rule Rule, key string) map[string]any {
	if rule.Config == nil {
		return nil
	}
	if m, ok := rule.Config[key].(map[string]any); ok {
		return m
	}
	return nil
}

func asMap(value any) map[string]any {
	if m, ok := value.(map[string]any); ok {
		return m
	}
	return nil
}

func asSlice(value any) []any {
	if s, ok := value.([]any); ok {
		return s
	}
	return nil
}

func asStrings(value any) []string {
	switch v := value.(type) {
	case []string:
		return v
	case []any:
		out := make([]string, 0, len(v))
		for _, item := range v {
			if s, ok := item.(string); ok {
				out = append(out, s)
			}
		}
		return out
	}
	return nil
}

func anyInt(value any, fallback int64) int64 {
	switch v := value.(type) {
	case int:
		return int64(v)
	case int64:
		return v
	case float64:
		return int64(math.Round(v))
	case json.Number:
		if n, err := v.Int64(); err == nil {
			return n
		}
	}
	return fallback
}

func anyFloat(value any, fallback float64) float64 {
	switch v := value.(type) {
	case int:
		return float64(v)
	case int64:
		return float64(v)
	case float64:
		return v
	case json.Number:
		if f, err := v.Float64(); err == nil {
			return f
		}
	}
	return fallback
}

func anyString(value any, fallback string) string {
	if s, ok := value.(string); ok && s != "" {
		return s
	}
	return fallback
}

func anyBool(value any, fallback bool) bool {
	if b, ok := value.(bool); ok {
		return b
	}
	return fallback
}

func mapIntValue(m map[string]any, key string, fallback int64) int64 {
	if m == nil {
		return fallback
	}
	v, ok := m[key]
	if !ok {
		return fallback
	}
	return anyInt(v, fallback)
}

func mapStringValue(m map[string]any, key, fallback string) string {
	if m == nil {
		return fallback
	}
	v, ok := m[key]
	if !ok {
		return fallback
	}
	return anyString(v, fallback)
}

func mapStringsValue(m map[string]any, key string) []string {
	if m == nil {
		return nil
	}
	return asStrings(m[key])
}

func clampInt(v, lo, hi int64) int64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

// mulBP 按万分比缩放，四舍五入。
func mulBP(value, bp int64) int64 {
	if value >= 0 {
		return (value*bp + 5000) / 10000
	}
	return -((-value*bp + 5000) / 10000)
}

func configStrings(rule Rule, key string) []string {
	if rule.Config == nil {
		return nil
	}
	return asStrings(rule.Config[key])
}

// dayRand 返回由（世界种子、tick、用途）决定的随机源。
// 同一初始状态、同一天、同一用途在任何批量切分方式下都得到相同结果。
func dayRand(seed string, tick int64, purpose string) *rand.Rand {
	h := fnv.New64a()
	_, _ = h.Write([]byte(seed))
	_, _ = h.Write([]byte("|"))
	_, _ = h.Write([]byte(purpose))
	_, _ = h.Write([]byte("|"))
	_, _ = h.Write([]byte(fmt.Sprint(tick)))
	return rand.New(rand.NewSource(int64(h.Sum64())))
}

func containsString(items []string, target string) bool {
	for _, item := range items {
		if item == target {
			return true
		}
	}
	return false
}

func msgJoin(prefix, body string) string {
	if prefix == "" {
		return body
	}
	return prefix + body
}
