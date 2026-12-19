//go:build windows

package fsutil

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func TestEnsureNoReparseInChainRejectsJunction(t *testing.T) {
	base := t.TempDir()
	root := filepath.Join(base, "root")
	outside := filepath.Join(base, "outside")
	if err := os.MkdirAll(root, 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(outside, 0755); err != nil {
		t.Fatal(err)
	}
	junction := filepath.Join(root, "sub")
	cmd := exec.Command("cmd", "/c", "mklink", "/J", junction, outside)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("mklink /J failed: %v\n%s", err, out)
	}
	defer os.Remove(junction)

	if err := EnsureNoReparseInChain(root, filepath.Join(junction, "file.exe")); err == nil {
		t.Fatal("expected EnsureNoReparseInChain to reject NTFS junction")
	}
	if err := EnsureNoReparseInChain(root, filepath.Join(root, "normal", "file.exe")); err != nil {
		t.Fatalf("expected normal path to pass, got %v", err)
	}
}
