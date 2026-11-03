package plugin

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLoadManifestOK(t *testing.T) {
	m, err := LoadManifest("../../plugins/_echo-go/plugin.json")
	if err != nil {
		t.Fatal(err)
	}
	if m.Name == "" || len(m.Entry.Command) == 0 {
		t.Fatal("bad manifest")
	}
}

func TestLoadManifestBad(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "plugin.json")
	os.WriteFile(p, []byte(`{"name":""}`), 0644)
	if _, err := LoadManifest(p); err == nil {
		t.Fatal("want error")
	}
}

func TestLoadManifestRejectsUnsafeName(t *testing.T) {
	for _, name := range []string{"../escape", `sub\plugin`, "sub/plugin", "C:escape"} {
		dir := t.TempDir()
		p := filepath.Join(dir, "plugin.json")
		data := []byte(`{"name":"` + name + `","version":"1","entry":{"command":["run.exe"]}}`)
		if err := os.WriteFile(p, data, 0644); err != nil {
			t.Fatal(err)
		}
		if _, err := LoadManifest(p); err == nil {
			t.Fatalf("unsafe plugin name %q was accepted", name)
		}
	}
}

func TestDiscoverSkipsDisabled(t *testing.T) {
	mans, _ := Discover("../../plugins", map[string]bool{"_echo-go": false, "_echo-py": false, "chain": false})
	if len(mans) != 0 {
		t.Fatalf("want 0, got %d", len(mans))
	}
}

func TestDiscoverRejectsManifestDirectoryMismatch(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, "folder-name")
	if err := os.MkdirAll(dir, 0755); err != nil {
		t.Fatal(err)
	}
	data := []byte(`{"name":"declared-name","version":"1","entry":{"command":["run.exe"]}}`)
	if err := os.WriteFile(filepath.Join(dir, "plugin.json"), data, 0644); err != nil {
		t.Fatal(err)
	}

	mans, errs := DiscoverAll(root)
	if len(mans) != 0 {
		t.Fatalf("discovered %d manifests, want 0", len(mans))
	}
	if len(errs) != 1 || !strings.Contains(errs[0].Error(), "必须与插件目录名一致") {
		t.Fatalf("errors = %v", errs)
	}
}
