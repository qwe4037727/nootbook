// Package v2 承载 The World V2 世界模拟 Demo。
// P0 阶段只提供独立路由占位，P1 起逐步接入世界内核与模拟引擎。
package v2

import (
	"encoding/json"
	"log/slog"
	"net/http"
	"strings"
)

// NewStubHTTP 返回 P0 的 V2 路由处理器。V2 关闭时该处理器不会挂到主路由上。
func NewStubHTTP(logger *slog.Logger) http.Handler {
	if logger == nil {
		logger = slog.Default()
	}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/v2/ping", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		_ = json.NewEncoder(w).Encode(map[string]any{"ok": true, "phase": "P0"})
	})
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/v2" || strings.HasPrefix(r.URL.Path, "/v2/") {
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			w.Header().Set("X-Content-Type-Options", "nosniff")
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte("<!doctype html><html lang=\"zh-CN\"><meta charset=\"utf-8\"><title>The World V2</title><h1>The World V2 Demo</h1><p>路由已就绪。</p></html>"))
			return
		}
		logger.Debug("v2 stub: unknown path", "path", r.URL.Path)
		http.NotFound(w, r)
	})
	return mux
}
