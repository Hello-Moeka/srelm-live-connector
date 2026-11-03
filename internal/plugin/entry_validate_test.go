package plugin

import (
	"os"
	"path/filepath"
	"testing"
)

func writeStubExe(t *testing.T, dir, name string) string {
	t.Helper()
	p := filepath.Join(dir, filepath.FromSlash(name))
	if err := os.MkdirAll(filepath.Dir(p), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte("stub"), 0755); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestValidateEntryPathsAcceptsSubdir(t *testing.T) {
	dir := t.TempDir()
	writeStubExe(t, dir, "bin/plugin.exe")
	m := Manifest{Name: "demo", Dir: dir, Entry: Entry{Command: []string{"bin/plugin.exe"}}}
	bin, work, err := validateEntryPaths(m)
	if err != nil {
		t.Fatal(err)
	}
	wantBin, _ := filepath.Abs(filepath.Join(dir, "bin", "plugin.exe"))
	if bin != wantBin {
		t.Fatalf("bin = %q, want %q", bin, wantBin)
	}
	wantWork, _ := filepath.Abs(dir)
	if work != wantWork {
		t.Fatalf("work = %q, want %q", work, wantWork)
	}
}

func TestValidateEntryPathsRejects(t *testing.T) {
	dir := t.TempDir()
	writeStubExe(t, dir, "bin/plugin.exe")
	absInside := filepath.Join(dir, "bin", "plugin.exe")
	cases := map[string]Manifest{
		"absolute-inside": {Name: "demo", Dir: dir, Entry: Entry{Command: []string{absInside}}},
		"absolute-unix":   {Name: "demo", Dir: dir, Entry: Entry{Command: []string{"/bin/evil"}}},
		"drive-path":      {Name: "demo", Dir: dir, Entry: Entry{Command: []string{`C:\Windows\evil.exe`}}},
		"traversal":       {Name: "demo", Dir: dir, Entry: Entry{Command: []string{"../evil.exe"}}},
		"missing-exe":     {Name: "demo", Dir: dir, Entry: Entry{Command: []string{"missing.exe"}}},
		"empty-dir":       {Name: "demo", Entry: Entry{Command: []string{"bin/plugin.exe"}}},
		"workdir-escape":  {Name: "demo", Dir: dir, Entry: Entry{Command: []string{"bin/plugin.exe"}, Workdir: "../escape"}},
		"workdir-abs":     {Name: "demo", Dir: dir, Entry: Entry{Command: []string{"bin/plugin.exe"}, Workdir: "/tmp"}},
	}
	for name, m := range cases {
		if _, _, err := validateEntryPaths(m); err == nil {
			t.Fatalf("%s should be rejected", name)
		}
	}
}

func TestStartRejectsBadEntryBeforeLaunch(t *testing.T) {
	dir := t.TempDir()
	m := Manifest{Name: "demo", Dir: dir, Entry: Entry{Command: []string{"/bin/evil"}}}
	if _, err := StartWithOptions(m, DefaultOptions(), nil, nil); err == nil {
		t.Fatal("absolute entry should be rejected")
	}
	m2 := Manifest{Name: "demo", Dir: dir, Entry: Entry{Command: []string{"missing.exe"}}}
	if _, err := StartWithOptions(m2, DefaultOptions(), nil, nil); err == nil {
		t.Fatal("missing entry should be rejected")
	}
}

func TestStartEnforcesRequiredPermissions(t *testing.T) {
	dir := t.TempDir()
	writeStubExe(t, dir, "run.exe")
	base := Manifest{Name: "demo", Dir: dir, Entry: Entry{Command: []string{"run.exe"}}}

	// 未声明 keyboardMouse，但本次要求该能力：必须在创建进程前拒绝。
	opts := DefaultOptions()
	opts.RequireKeyboardMouse = true
	if _, err := StartWithOptions(base, opts, nil, nil); err == nil {
		t.Fatal("missing keyboardMouse should be rejected")
	}

	// 未知权限键：直接拒绝。
	evil := base
	evil.Permissions = map[string]bool{"rootkit": true}
	if _, err := StartWithOptions(evil, DefaultOptions(), nil, nil); err == nil {
		t.Fatal("unknown permission should be rejected")
	}
}

func TestValidatePermissionDeclarations(t *testing.T) {
	ok := Manifest{Name: "demo", Permissions: map[string]bool{"keyboardMouse": true, "overlay": false}}
	if err := ValidatePermissionDeclarations(ok); err != nil {
		t.Fatal(err)
	}
	bad := Manifest{Name: "demo", Permissions: map[string]bool{"keyboardMouse": true, "admin": true}}
	if err := ValidatePermissionDeclarations(bad); err == nil {
		t.Fatal("unknown permission should be rejected")
	}
}
