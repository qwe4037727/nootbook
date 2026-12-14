package v2

import (
	"bytes"
	"encoding/json"
	"io"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
	"testing/fstest"
)

func v2APITestServer(t *testing.T) *httptest.Server {
	t.Helper()
	store, err := Open(filepath.Join(t.TempDir(), "v2"), nil)
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	t.Cleanup(func() { _ = store.Close() })
	static := fstest.MapFS{
		"v2/index.html": &fstest.MapFile{Data: []byte("<h1>The World V2</h1>")},
	}
	return httptest.NewServer(NewHTTP(store, fs.FS(static), nil))
}

func v2Request(t *testing.T, client *http.Client, base, method, path string, body any) (int, []byte) {
	t.Helper()
	var reader io.Reader
	if body != nil {
		data, err := json.Marshal(body)
		if err != nil {
			t.Fatalf("marshal: %v", err)
		}
		reader = bytes.NewReader(data)
	}
	req, err := http.NewRequest(method, base+path, reader)
	if err != nil {
		t.Fatalf("new request: %v", err)
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := client.Do(req)
	if err != nil {
		t.Fatalf("%s %s: %v", method, path, err)
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	return resp.StatusCode, data
}

func decodeV2List(t *testing.T, data []byte, dest any) {
	t.Helper()
	if err := json.Unmarshal(data, dest); err != nil {
		t.Fatalf("decode %s: %v", data, err)
	}
}

func v2RunRequest(t *testing.T, client *http.Client, base, path, key string, body any) (int, []byte) {
	t.Helper()
	data, err := json.Marshal(body)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	req, err := http.NewRequest(http.MethodPost, base+path, bytes.NewReader(data))
	if err != nil {
		t.Fatalf("new request: %v", err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Idempotency-Key", key)
	resp, err := client.Do(req)
	if err != nil {
		t.Fatalf("POST %s: %v", path, err)
	}
	defer resp.Body.Close()
	out, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	return resp.StatusCode, out
}

func TestV2RunAPI(t *testing.T) {
	server := v2APITestServer(t)
	defer server.Close()
	client := server.Client()
	base := "/api/v2/worlds/ash-kingdom"
	if status, body := v2Request(t, client, server.URL, http.MethodPost, "/api/v2/worlds", map[string]string{"key": "ash-kingdom"}); status != http.StatusCreated {
		t.Fatalf("create status = %d, body = %s", status, body)
	}
	payload := map[string]any{"mode": "step", "count": 1}
	status, body := v2RunRequest(t, client, server.URL, base+"/runs", "api-key-1", payload)
	if status != http.StatusAccepted {
		t.Fatalf("run status = %d, body = %s", status, body)
	}
	var first RunResult
	decodeV2List(t, body, &first)
	if first.ToTick != 1 || first.RunID == "" {
		t.Fatalf("unexpected run result: %+v", first)
	}
	status, body = v2RunRequest(t, client, server.URL, base+"/runs", "api-key-1", payload)
	if status != http.StatusAccepted {
		t.Fatalf("repeat run status = %d, body = %s", status, body)
	}
	var second RunResult
	decodeV2List(t, body, &second)
	if second.RunID != first.RunID || second.ToSeq != first.ToSeq {
		t.Fatalf("repeat run differs: %+v vs %+v", first, second)
	}
	status, body = v2Request(t, client, server.URL, http.MethodGet, base+"/runs/"+first.RunID, nil)
	if status != http.StatusOK {
		t.Fatalf("get run status = %d, body = %s", status, body)
	}
	status, body = v2Request(t, client, server.URL, http.MethodGet, base+"/proposals", nil)
	if status != http.StatusOK || !bytes.Contains(body, []byte("RequestAid")) {
		t.Fatalf("proposals status = %d, body = %s", status, body)
	}
	status, body = v2Request(t, client, server.URL, http.MethodGet, base+"/events", nil)
	if status != http.StatusOK || !bytes.Contains(body, []byte("AidRequested")) {
		t.Fatalf("events status = %d, body = %s", status, body)
	}
}

func TestV2ReadOnlyAPIs(t *testing.T) {
	server := v2APITestServer(t)
	defer server.Close()
	client := server.Client()
	base := "/api/v2/worlds/ash-kingdom"

	status, body := v2Request(t, client, server.URL, http.MethodPost, "/api/v2/worlds", map[string]string{"key": "ash-kingdom"})
	if status != http.StatusCreated {
		t.Fatalf("create status = %d, body = %s", status, body)
	}

	status, body = v2Request(t, client, server.URL, http.MethodGet, base+"/state", nil)
	if status != http.StatusOK {
		t.Fatalf("state status = %d, body = %s", status, body)
	}
	var state StateView
	decodeV2List(t, body, &state)
	if state.World.HeadSeq != 1 || state.EntityCount != 17 || state.CharacterCount != 5 {
		t.Fatalf("unexpected state: %+v", state)
	}

	checks := []struct {
		path string
		want int
	}{
		{base + "/entities?kind=character", 5},
		{base + "/relations", 7},
		{base + "/rules", 7},
		{base + "/characters", 5},
		{base + "/characters/char_han_jin/goals", 1},
		{base + "/characters/char_han_jin/memory", 1},
		{base + "/characters/char_han_jin/knowledge", 2},
		{base + "/events", 1},
	}
	for _, check := range checks {
		status, body = v2Request(t, client, server.URL, http.MethodGet, check.path, nil)
		if status != http.StatusOK {
			t.Fatalf("%s status = %d, body = %s", check.path, status, body)
		}
		var items []json.RawMessage
		decodeV2List(t, body, &items)
		if len(items) != check.want {
			t.Fatalf("%s items = %d, want %d", check.path, len(items), check.want)
		}
	}

	status, body = v2Request(t, client, server.URL, http.MethodPost, "/api/v2/worlds", map[string]string{"key": "ash-kingdom"})
	if status != http.StatusConflict {
		t.Fatalf("duplicate create status = %d, body = %s", status, body)
	}
	status, body = v2Request(t, client, server.URL, http.MethodGet, "/api/v2/worlds/missing/state", nil)
	if status != http.StatusNotFound || !bytes.Contains(body, []byte("world_not_found")) {
		t.Fatalf("missing world status = %d, body = %s", status, body)
	}
	status, body = v2Request(t, client, server.URL, http.MethodGet, "/v2/", nil)
	if status != http.StatusOK || !bytes.Contains(body, []byte("The World V2")) {
		t.Fatalf("static status = %d, body = %s", status, body)
	}
}
