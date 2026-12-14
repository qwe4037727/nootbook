package app

import (
	"encoding/json"
	"io"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"testing/fstest"

	"novelagent/internal/project"
	"novelagent/internal/v2"
)

func v2TestStatic() fs.FS {
	return fstest.MapFS{
		"index.html":    &fstest.MapFile{Data: []byte("legacy ok")},
		"v2/index.html": &fstest.MapFile{Data: []byte("v2 should not be served when disabled")},
	}
}

func v2Get(t *testing.T, url string, headers map[string]string) (int, string) {
	t.Helper()
	req, err := http.NewRequest(http.MethodGet, url, nil)
	if err != nil {
		t.Fatalf("new request: %v", err)
	}
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("GET %s: %v", url, err)
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("read body: %v", err)
	}
	return resp.StatusCode, string(data)
}

func TestV2PathsAreNotFoundWhenDisabled(t *testing.T) {
	manager, err := project.NewManager(t.TempDir(), nil)
	if err != nil {
		t.Fatalf("new manager: %v", err)
	}
	t.Cleanup(manager.Stop)
	if manager.V2Enabled() {
		t.Fatal("v2 should default to disabled")
	}
	server := httptest.NewServer(NewRouter(manager, v2TestStatic(), nil))
	defer server.Close()

	for _, path := range []string{"/api/v2/ping", "/v2", "/v2/"} {
		status, body := v2Get(t, server.URL+path, map[string]string{ProjectHeader: project.DefaultID})
		if status != http.StatusNotFound {
			t.Fatalf("%s status = %d, body = %s", path, status, body)
		}
	}
}

func TestV2PathsAreServedWhenEnabled(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "milestone.yaml"), []byte("milestones:\n  v2:\n    enabled: true\n"), 0o644); err != nil {
		t.Fatalf("write config: %v", err)
	}
	manager, err := project.NewManager(root, nil)
	if err != nil {
		t.Fatalf("new manager: %v", err)
	}
	t.Cleanup(manager.Stop)
	if !manager.V2Enabled() {
		t.Fatal("v2 should be enabled")
	}

	server := httptest.NewServer(NewRouter(manager, v2TestStatic(), nil, v2.NewStubHTTP(nil)))
	defer server.Close()

	status, body := v2Get(t, server.URL+"/api/v2/ping", map[string]string{ProjectHeader: project.DefaultID})
	if status != http.StatusOK {
		t.Fatalf("ping status = %d, body = %s", status, body)
	}
	var payload struct {
		OK    bool   `json:"ok"`
		Phase string `json:"phase"`
	}
	if err := json.Unmarshal([]byte(body), &payload); err != nil || !payload.OK || payload.Phase != "P0" {
		t.Fatalf("unexpected ping payload: %s", body)
	}
	status, body = v2Get(t, server.URL+"/v2/", nil)
	if status != http.StatusOK || body == "" {
		t.Fatalf("/v2/ status = %d, body = %s", status, body)
	}
	status, body = v2Get(t, server.URL+"/api/project", map[string]string{ProjectHeader: project.DefaultID})
	if status != http.StatusOK {
		t.Fatalf("legacy /api/project status = %d, body = %s", status, body)
	}
}
