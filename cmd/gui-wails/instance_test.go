package main

import (
	"errors"
	"path/filepath"
	"testing"
)

func TestSingleInstanceIDIsStable(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "portable-a")
	first := singleInstanceIDForDir(dir)
	second := singleInstanceIDForDir(filepath.Clean(dir))
	if first == "" || first != second {
		t.Fatalf("同一目录的单实例 ID 不稳定：%q / %q", first, second)
	}
	other := singleInstanceIDForDir(filepath.Join(t.TempDir(), "portable-b"))
	if first == other {
		t.Fatalf("不同便携目录不应共享单实例 ID：%q", first)
	}
}

func TestRunApplicationReturnsNonZeroOnFailure(t *testing.T) {
	if got := runApplication(func() error { return errors.New("startup failed") }); got != 1 {
		t.Fatalf("failed application exit code = %d, want 1", got)
	}
	if got := runApplication(func() error { return nil }); got != 0 {
		t.Fatalf("successful application exit code = %d, want 0", got)
	}
}
