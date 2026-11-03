package appdirs

import (
	"os"
	"path/filepath"
	"testing"
)

func TestNewExplicitRoot(t *testing.T) {
	tmp := t.TempDir()
	d := New(tmp)
	if d.DataDir() != filepath.Clean(tmp) {
		t.Fatalf("DataDir = %q, want %q", d.DataDir(), tmp)
	}
	if got := d.ConfigPath(); got != filepath.Join(d.Root, "config.json") {
		t.Fatalf("ConfigPath = %q", got)
	}
	if got := d.SessionPath(); got != filepath.Join(d.Root, "session.dat") {
		t.Fatalf("SessionPath = %q", got)
	}
	if got := d.LogsDir(); got != filepath.Join(d.Root, "logs") {
		t.Fatalf("LogsDir = %q", got)
	}
	if got := d.PluginDataDir("demo"); got != filepath.Join(d.Root, "plugin-data", "demo") {
		t.Fatalf("PluginDataDir = %q", got)
	}
}

func TestDefaultUsesPortableRoot(t *testing.T) {
	d := Default()
	if d.Root == "" {
		t.Fatal("Default root is empty")
	}
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	want, err := filepath.Abs(filepath.Dir(exe))
	if err != nil {
		t.Fatal(err)
	}
	if d.Root != filepath.Clean(want) {
		t.Fatalf("Default root = %q, want executable directory %q", d.Root, want)
	}
}

func TestEnsureCreatesDirs(t *testing.T) {
	root := filepath.Join(t.TempDir(), "data-root")
	d := New(root)
	if err := d.Ensure(); err != nil {
		t.Fatal(err)
	}
	for _, dir := range []string{d.DataDir(), d.LogsDir(), d.PluginDataBaseDir()} {
		st, err := os.Stat(dir)
		if err != nil || !st.IsDir() {
			t.Fatalf("dir missing: %s (%v)", dir, err)
		}
	}
}
