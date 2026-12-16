package updater

import (
	"archive/zip"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func createZipFile(t *testing.T, zipPath string, files map[string]string) {
	t.Helper()
	f, err := os.Create(zipPath)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	zw := zip.NewWriter(f)
	for name, body := range files {
		w, err := zw.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := w.Write([]byte(body)); err != nil {
			t.Fatal(err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
}

func TestStageBaseZipProtectsUserFilesAndRejectsTraversal(t *testing.T) {
	appDir := t.TempDir()
	if err := CheckDirWritable(appDir); err != nil {
		t.Fatalf("CheckDirWritable failed: %v", err)
	}

	zipPath := filepath.Join(t.TempDir(), "base.zip")
	createZipFile(t, zipPath, map[string]string{
		"SrelmB站玩法连接器/SrelmB站玩法连接器.exe": "NEW-EXE",
		"SrelmB站玩法连接器/README.md":          "NEW-README",
		"SrelmB站玩法连接器/docs/GUIDE.md":      "NEW-GUIDE",
		"SrelmB站玩法连接器/config.json":        "SHOULD-BE-SKIPPED",
		"SrelmB站玩法连接器/session.dat":        "SHOULD-BE-SKIPPED",
		"SrelmB站玩法连接器/plugins/p/a.exe":    "SHOULD-BE-SKIPPED",
	})

	staged, err := StageBaseZip(zipPath, appDir, "SrelmB站玩法连接器.exe", "1.2.11")
	if err != nil {
		t.Fatalf("StageBaseZip failed: %v", err)
	}
	defer staged.Cleanup()

	if _, err := os.Stat(staged.ExePath); err != nil {
		t.Fatalf("staged exe missing: %v", err)
	}
	for _, protected := range []string{"config.json", "session.dat", filepath.Join("plugins", "p", "a.exe")} {
		if _, err := os.Stat(filepath.Join(staged.Dir, protected)); !os.IsNotExist(err) {
			t.Fatalf("protected path %s must not be extracted into staging", protected)
		}
	}

	// 测试路径穿越拒绝
	evilZip := filepath.Join(t.TempDir(), "evil.zip")
	createZipFile(t, evilZip, map[string]string{
		"SrelmB站玩法连接器/SrelmB站玩法连接器.exe": "EXE",
		"../outside.txt":                  "EVIL",
	})
	if _, err := StageBaseZip(evilZip, appDir, "SrelmB站玩法连接器.exe", "1.2.11"); err == nil {
		t.Fatal("zip traversal must be rejected")
	}
}

func TestApplyStagedBaseAndLaunchSuccessAndRollback(t *testing.T) {
	appDir := t.TempDir()
	exeName := "SrelmB站玩法连接器.exe"
	liveExe := filepath.Join(appDir, exeName)
	if err := os.WriteFile(liveExe, []byte("OLD-EXE"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(appDir, "config.json"), []byte(`{"keep":true}`), 0644); err != nil {
		t.Fatal(err)
	}

	zipPath := filepath.Join(t.TempDir(), "base.zip")
	createZipFile(t, zipPath, map[string]string{
		"SrelmB站玩法连接器/" + exeName:    "NEW-EXE",
		"SrelmB站玩法连接器/README.md":     "NEW-README",
		"SrelmB站玩法连接器/docs/NEW.md":   "NEW-DOC",
		"SrelmB站玩法连接器/config.json":   `{"keep":false}`,
	})

	// 1. 先测启动失败自动回滚
	stagedFail, err := StageBaseZip(zipPath, appDir, exeName, "1.2.11")
	if err != nil {
		t.Fatal(err)
	}
	err = ApplyStagedBaseAndLaunch(appDir, exeName, stagedFail, 1234, func(string, []string) error {
		return errors.New("boom")
	})
	if err == nil {
		t.Fatal("expected launch error")
	}
	b, _ := os.ReadFile(liveExe)
	if string(b) != "OLD-EXE" {
		t.Fatalf("expected rollback to OLD-EXE, got %q", string(b))
	}
	stagedFail.Cleanup()

	// 2. 再测成功切换并清理 .old
	stagedOK, err := StageBaseZip(zipPath, appDir, exeName, "1.2.11")
	if err != nil {
		t.Fatal(err)
	}
	var gotArgs []string
	err = ApplyStagedBaseAndLaunch(appDir, exeName, stagedOK, 4321, func(_ string, args []string) error {
		gotArgs = append([]string(nil), args...)
		return nil
	})
	if err != nil {
		t.Fatalf("ApplyStagedBaseAndLaunch failed: %v", err)
	}
	if strings.Join(gotArgs, " ") != "--after-update --wait-pid 4321" {
		t.Fatalf("unexpected launch args: %v", gotArgs)
	}
	b, _ = os.ReadFile(liveExe)
	if string(b) != "NEW-EXE" {
		t.Fatalf("expected NEW-EXE, got %q", string(b))
	}
	cfgBytes, _ := os.ReadFile(filepath.Join(appDir, "config.json"))
	if string(cfgBytes) != `{"keep":true}` {
		t.Fatalf("config.json was overwritten: %q", string(cfgBytes))
	}
	docBytes, _ := os.ReadFile(filepath.Join(appDir, "docs", "NEW.md"))
	if string(docBytes) != "NEW-DOC" {
		t.Fatalf("support doc not synced: %q", string(docBytes))
	}

	CleanupAfterUpdate(appDir, exeName)
	if _, err := os.Stat(liveExe + ".old"); !os.IsNotExist(err) {
		t.Fatalf(".old backup should be cleaned, stat err=%v", err)
	}
}

func TestStageBaseZipWithExplicitDirectoryEntry(t *testing.T) {
	appDir := t.TempDir()
	zipPath := filepath.Join(t.TempDir(), "dir-entry-base.zip")
	f, err := os.Create(zipPath)
	if err != nil {
		t.Fatal(err)
	}
	zw := zip.NewWriter(f)
	// 标准打包工具会显式写入顶层目录条目
	if _, err := zw.Create("SrelmB站玩法连接器/"); err != nil {
		t.Fatal(err)
	}
	w, err := zw.Create("SrelmB站玩法连接器/SrelmB站玩法连接器.exe")
	if err != nil {
		t.Fatal(err)
	}
	_, _ = w.Write([]byte("EXE-WITH-DIR"))
	_ = zw.Close()
	_ = f.Close()

	staged, err := StageBaseZip(zipPath, appDir, "SrelmB站玩法连接器.exe", "1.2.13")
	if err != nil {
		t.Fatalf("StageBaseZip with dir entry failed: %v", err)
	}
	defer staged.Cleanup()
	if got, _ := os.ReadFile(staged.ExePath); string(got) != "EXE-WITH-DIR" {
		t.Fatalf("unexpected staged exe content: %q", string(got))
	}
}
