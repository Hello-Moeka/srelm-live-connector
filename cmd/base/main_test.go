package main

import (
	"path/filepath"
	"testing"
)

func TestResolvePluginsDir(t *testing.T) {
	base := t.TempDir()
	if got := resolvePluginsDir(base, ""); got != filepath.Join(base, "plugins") {
		t.Fatalf("empty pluginsDir resolved to %q", got)
	}
	if got := resolvePluginsDir(base, "custom"); got != filepath.Join(base, "custom") {
		t.Fatalf("relative pluginsDir resolved to %q", got)
	}
	absolute := filepath.Join(base, "absolute")
	if got := resolvePluginsDir("ignored", absolute); got != absolute {
		t.Fatalf("absolute pluginsDir resolved to %q", got)
	}
}
