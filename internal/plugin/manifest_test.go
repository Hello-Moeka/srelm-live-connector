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

func TestLoadProductionManifest(t *testing.T) {
	m, err := LoadManifest("../../plugins/srelm-chain/plugin.json")
	if err != nil {
		t.Fatal(err)
	}
	if m.Name != "Srelm锁链整蛊" || m.PluginApiVersion != CurrentPluginAPIVersion {
		t.Fatalf("unexpected production manifest: %+v", m)
	}
}

func TestLoadManifestAcceptsUTF8BOM(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "plugin.json")
	data := append([]byte{0xEF, 0xBB, 0xBF}, []byte(`{"name":"sample","version":"1.0.0","pluginApiVersion":1,"eventSchemaVersion":1,"subscribe":[],"entry":{"command":["run.exe"]}}`)...)
	if err := os.WriteFile(p, data, 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadManifest(p); err != nil {
		t.Fatal(err)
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
		data := []byte(`{"name":"` + name + `","version":"1","pluginApiVersion":1,"eventSchemaVersion":1,"entry":{"command":["run.exe"]}}`)
		if err := os.WriteFile(p, data, 0644); err != nil {
			t.Fatal(err)
		}
		if _, err := LoadManifest(p); err == nil {
			t.Fatalf("unsafe plugin name %q was accepted", name)
		}
	}
}

func TestValidatePluginNameRejectsWindowsReservedNames(t *testing.T) {
	for _, name := range []string{
		"CON",
		"con.txt",
		"NUL",
		"COM1",
		"lpt9.log",
		"plugin-data",
		"PLUGIN-DATA",
		"trailing.",
		"trailing ",
		".plugin-replace-fake",
		"bad\tname",
	} {
		if err := validatePluginName(name); err == nil {
			t.Fatalf("unsafe plugin name %q was accepted", name)
		}
	}
	for _, name := range []string{"demo", "Srelm锁链整蛊", "_echo-go", "COM10"} {
		if err := validatePluginName(name); err != nil {
			t.Fatalf("safe plugin name %q was rejected: %v", name, err)
		}
	}
}

func TestLoadManifestRejectsOversizedFile(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "plugin.json")
	file, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := file.Truncate(maxManifestBytes + 1); err != nil {
		file.Close()
		t.Fatal(err)
	}
	if err := file.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadManifest(path); err == nil || !strings.Contains(err.Error(), "大小上限") {
		t.Fatalf("oversized manifest error = %v", err)
	}
}

func TestDiscoverAllRejectsFilesystemRoot(t *testing.T) {
	tmp := t.TempDir()
	root := filepath.VolumeName(tmp) + string(os.PathSeparator)
	if _, errs := DiscoverAll(root); len(errs) == 0 {
		t.Fatal("filesystem root should be rejected before recovery or discovery")
	}
}

func TestDiscoverSkipsDisabled(t *testing.T) {
	mans, _ := Discover("../../plugins", map[string]bool{
		"_echo-go":  false,
		"Srelm锁链整蛊": false,
		"捡叶子模拟器":    false,
		"数字炸弹":      false,
	})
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
	data := []byte(`{"name":"declared-name","version":"1","pluginApiVersion":1,"eventSchemaVersion":1,"subscribe":[],"entry":{"command":["run.exe"]}}`)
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

func TestLoadManifestRejectsSourceDirField(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, "srelm-chain")
	if err := os.MkdirAll(dir, 0755); err != nil {
		t.Fatal(err)
	}
	data := []byte(`{"name":"Srelm锁链整蛊","sourceDir":"srelm-chain","version":"1","entry":{"command":["run.exe"]}}`)
	if err := os.WriteFile(filepath.Join(dir, "plugin.json"), data, 0644); err != nil {
		t.Fatal(err)
	}

	if _, err := LoadManifest(filepath.Join(dir, "plugin.json")); err == nil {
		t.Fatal("sourceDir field should be rejected")
	}
}

func TestLoadManifestRejectsAbsoluteEntry(t *testing.T) {
	for _, manifest := range []string{
		`{"name":"demo","version":"1","pluginApiVersion":1,"eventSchemaVersion":1,"subscribe":[],"entry":{"command":["C:\\Windows\\notepad.exe"]}}`,
		`{"name":"demo","version":"1","pluginApiVersion":1,"eventSchemaVersion":1,"subscribe":[],"entry":{"command":["/usr/bin/evil"]}}`,
		`{"name":"demo","version":"1","pluginApiVersion":1,"eventSchemaVersion":1,"subscribe":[],"entry":{"command":["../escape.exe"]}}`,
		`{"name":"demo","version":"1","pluginApiVersion":1,"eventSchemaVersion":1,"subscribe":[],"entry":{"command":["run.exe"],"workdir":"C:\\Temp"}}`,
		`{"name":"demo","version":"1","pluginApiVersion":1,"eventSchemaVersion":1,"subscribe":[],"entry":{"command":["run.exe"],"workdir":"../escape"}}`,
	} {
		dir := t.TempDir()
		p := filepath.Join(dir, "plugin.json")
		if err := os.WriteFile(p, []byte(manifest), 0644); err != nil {
			t.Fatal(err)
		}
		if _, err := LoadManifest(p); err == nil {
			t.Fatalf("absolute/escaping entry was accepted: %s", manifest)
		}
	}
}

func TestLoadManifestRequiresCurrentContractVersions(t *testing.T) {
	for _, manifest := range []string{
		`{"name":"demo","version":"1","entry":{"command":["run.exe"]}}`,
		`{"name":"demo","version":"1","pluginApiVersion":1,"eventSchemaVersion":2,"entry":{"command":["run.exe"]}}`,
		`{"name":"demo","version":"1","pluginApiVersion":2,"eventSchemaVersion":1,"entry":{"command":["run.exe"]}}`,
	} {
		dir := t.TempDir()
		p := filepath.Join(dir, "plugin.json")
		if err := os.WriteFile(p, []byte(manifest), 0644); err != nil {
			t.Fatal(err)
		}
		if _, err := LoadManifest(p); err == nil {
			t.Fatalf("manifest without current contract versions was accepted: %s", manifest)
		}
	}
}

func TestLoadManifestActionInput(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "plugin.json")
	data := []byte(`{
		"name":"demo",
		"version":"1.0.0",
		"pluginApiVersion":1,
		"eventSchemaVersion":1,
		"entry":{"command":["run.exe"]},
		"subscribe":[],
		"actions":[{
			"id":"set-count",
			"label":"设置数量",
			"input":{"type":"integer","label":"剩余次数","min":0,"max":999}
		}]
	}`)
	if err := os.WriteFile(path, data, 0600); err != nil {
		t.Fatal(err)
	}
	manifest, err := LoadManifest(path)
	if err != nil {
		t.Fatal(err)
	}
	if len(manifest.Actions) != 1 || manifest.Actions[0].Input == nil {
		t.Fatalf("action input was not loaded: %+v", manifest.Actions)
	}
	if *manifest.Actions[0].Input.Min != 0 || *manifest.Actions[0].Input.Max != 999 {
		t.Fatalf("unexpected action input bounds: %+v", manifest.Actions[0].Input)
	}
}

func TestLoadManifestRejectsInvalidActionInput(t *testing.T) {
	for _, input := range []string{
		`{"type":"text","label":"数量"}`,
		`{"type":"integer","label":""}`,
		`{"type":"integer","label":"数量","min":10,"max":1}`,
	} {
		dir := t.TempDir()
		path := filepath.Join(dir, "plugin.json")
		data := []byte(`{
			"name":"demo",
			"version":"1.0.0",
			"pluginApiVersion":1,
			"eventSchemaVersion":1,
			"entry":{"command":["run.exe"]},
			"subscribe":[],
			"actions":[{"id":"set-count","label":"设置数量","input":` + input + `}]
		}`)
		if err := os.WriteFile(path, data, 0600); err != nil {
			t.Fatal(err)
		}
		if _, err := LoadManifest(path); err == nil {
			t.Fatalf("invalid action input was accepted: %s", input)
		}
	}
}

func TestLoadManifestLicenseValidation(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "plugin.json")

	// 1. Existing manifests without license remain valid and License is nil.
	noLicense := `{"name":"demo","version":"1.0.0","pluginApiVersion":1,"eventSchemaVersion":1,"entry":{"command":["run.exe"]},"subscribe":[]}`
	if err := os.WriteFile(p, []byte(noLicense), 0600); err != nil {
		t.Fatal(err)
	}
	m, err := LoadManifest(p)
	if err != nil {
		t.Fatalf("manifest without license rejected: %v", err)
	}
	if m.License != nil {
		t.Fatalf("expected nil License when omitted, got %+v", m.License)
	}

	// 2. Valid license declarations (https, http, or empty optional URLs).
	for _, licJSON := range []string{
		`{"required":true,"purchaseUrl":"https://example.com/buy","consoleUrl":"https://example.com/console"}`,
		`{"required":true,"purchaseUrl":"http://127.0.0.1:8080/buy","consoleUrl":"http://localhost:8080/console"}`,
		`{"required":false}`,
		`{"required":true,"purchaseUrl":"  https://example.com/trimmed  "}`,
	} {
		raw := `{"name":"demo","version":"1.0.0","pluginApiVersion":1,"eventSchemaVersion":1,"license":` + licJSON + `,"entry":{"command":["run.exe"]},"subscribe":[]}`
		if err := os.WriteFile(p, []byte(raw), 0600); err != nil {
			t.Fatal(err)
		}
		loaded, err := LoadManifest(p)
		if err != nil {
			t.Fatalf("valid license %s rejected: %v", licJSON, err)
		}
		if loaded.License == nil {
			t.Fatalf("expected non-nil License for %s", licJSON)
		}
	}

	// 3. Invalid URLs and unknown fields inside license must be rejected.
	for _, badLic := range []string{
		`{"required":true,"purchaseUrl":"javascript:alert(1)"}`,
		`{"required":true,"consoleUrl":"ftp://example.com/console"}`,
		`{"required":true,"purchaseUrl":"not-a-url"}`,
		`{"required":true,"purchaseUrl":"https://"}`,
		`{"required":true,"consoleUrl":"https://example.com/has space"}`,
		`{"required":true,"extraField":"unknown"}`,
	} {
		raw := `{"name":"demo","version":"1.0.0","pluginApiVersion":1,"eventSchemaVersion":1,"license":` + badLic + `,"entry":{"command":["run.exe"]},"subscribe":[]}`
		if err := os.WriteFile(p, []byte(raw), 0600); err != nil {
			t.Fatal(err)
		}
		if _, err := LoadManifest(p); err == nil {
			t.Fatalf("invalid license %s was accepted", badLic)
		}
	}
}

func TestManifestRejectsInvalidSubscribeAndDuplicateActionsAndWhitespace(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "plugin.json")
	cases := []struct {
		name string
		raw  string
	}{
		{"invalid subscribe kind", `{"name":"demo","version":"1.0.0","pluginApiVersion":1,"eventSchemaVersion":1,"entry":{"command":["run.exe"]},"subscribe":["superChat"]}`},
		{"duplicate subscribe kind", `{"name":"demo","version":"1.0.0","pluginApiVersion":1,"eventSchemaVersion":1,"entry":{"command":["run.exe"]},"subscribe":["gift","gift"]}`},
		{"duplicate action id", `{"name":"demo","version":"1.0.0","pluginApiVersion":1,"eventSchemaVersion":1,"entry":{"command":["run.exe"]},"subscribe":[],"actions":[{"id":"a1","label":"One"},{"id":"a1","label":"Two"}]}`},
		{"whitespace version", `{"name":"demo","version":"   ","pluginApiVersion":1,"eventSchemaVersion":1,"entry":{"command":["run.exe"]},"subscribe":[]}`},
		{"whitespace command", `{"name":"demo","version":"1.0.0","pluginApiVersion":1,"eventSchemaVersion":1,"entry":{"command":["   "]},"subscribe":[]}`},
		{"whitespace action label", `{"name":"demo","version":"1.0.0","pluginApiVersion":1,"eventSchemaVersion":1,"entry":{"command":["run.exe"]},"subscribe":[],"actions":[{"id":"a1","label":"  "}]}`},
		{"duplicate editable path", `{"name":"demo","version":"1.0.0","pluginApiVersion":1,"eventSchemaVersion":1,"entry":{"command":["run.exe"]},"subscribe":[],"editableFiles":[{"path":"a.json","label":"A"},{"path":"./a.json","label":"B"}]}`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if err := os.WriteFile(p, []byte(tc.raw), 0600); err != nil {
				t.Fatal(err)
			}
			if _, err := LoadManifest(p); err == nil {
				t.Fatalf("expected error for %s, got nil", tc.name)
			}
		})
	}
}
