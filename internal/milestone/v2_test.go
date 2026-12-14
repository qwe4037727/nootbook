package milestone

import (
	"os"
	"path/filepath"
	"testing"
)

func TestV2DefaultsToDisabled(t *testing.T) {
	cfg := Load(t.TempDir())
	if cfg.V2Enabled {
		t.Fatal("v2 must be disabled when config is absent")
	}
}

func TestV2ConfigRequiresExplicitEnable(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, "milestone.yaml")
	body := "milestones:\n  m2:\n    enabled: true\n"
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatalf("write config: %v", err)
	}
	cfg := Load(root)
	if !cfg.M2Enabled {
		t.Fatal("m2 should still be enabled")
	}
	if cfg.V2Enabled {
		t.Fatal("v2 must stay disabled when its key is missing")
	}

	body = "milestones:\n  m2:\n    enabled: false\n  v2:\n    enabled: true\n"
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatalf("rewrite config: %v", err)
	}
	cfg = Load(root)
	if !cfg.V2Enabled {
		t.Fatal("v2 should be enabled by explicit config")
	}
	if cfg.M2Enabled {
		t.Fatal("v2 switch must not alter legacy milestones")
	}
}
