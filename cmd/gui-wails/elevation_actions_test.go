package main

import (
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"testing"
	"time"

	"lockchain-base/internal/events"
	"lockchain-base/internal/plugin"
	"lockchain-base/internal/updater"
)

func TestSnapshotReflectsElevationState(t *testing.T) {
	app := newElevationTestApp(t)

	app.isElevatedFn = func() bool { return false }
	if app.snapshot().App.IsElevated {
		t.Fatal("expected IsElevated=false")
	}

	app.isElevatedFn = func() bool { return true }
	if !app.snapshot().App.IsElevated {
		t.Fatal("expected IsElevated=true")
	}
}

func TestRestartAsAdminAlreadyElevatedNoOp(t *testing.T) {
	app := newElevationTestApp(t)
	calledLaunch := false
	calledExit := false
	app.isElevatedFn = func() bool { return true }
	app.launchAdminFn = func(string, []string) error {
		calledLaunch = true
		return nil
	}
	app.adminExitFn = func(int) {
		calledExit = true
	}

	if err := app.RestartAsAdmin(); err != nil {
		t.Fatalf("RestartAsAdmin returned error: %v", err)
	}
	if calledLaunch || calledExit {
		t.Fatalf("expected no launch/exit when already elevated, got launch=%v exit=%v", calledLaunch, calledExit)
	}
}

func TestRestartAsAdminCancelKeepsProcessAliveAndAllowsRetry(t *testing.T) {
	app := newElevationTestApp(t)
	app.isElevatedFn = func() bool { return false }
	exitCh := make(chan int, 1)
	app.adminExitFn = func(code int) {
		exitCh <- code
	}

	attempts := 0
	app.launchAdminFn = func(string, []string) error {
		attempts++
		return fmt.Errorf("%w：已取消管理员权限授权", errElevationCancelled)
	}

	err := app.RestartAsAdmin()
	if err == nil || !strings.Contains(err.Error(), "已取消管理员权限授权") {
		t.Fatalf("expected cancel error, got %v", err)
	}
	if app.closing.Load() {
		t.Fatal("closing must stay false after UAC cancellation")
	}
	resumePath := filepath.Join(app.dataDir, updater.ResumeFilename)
	if _, statErr := os.Stat(resumePath); !os.IsNotExist(statErr) {
		t.Fatalf("resume file should be removed after cancel, statErr=%v", statErr)
	}
	select {
	case code := <-exitCh:
		t.Fatalf("exit must not be called on cancel, got code=%d", code)
	default:
	}

	// Verify retrying after cancellation is allowed.
	if err2 := app.RestartAsAdmin(); err2 == nil || !strings.Contains(err2.Error(), "已取消管理员权限授权") {
		t.Fatalf("expected retry to invoke launcher, got %v", err2)
	}
	if attempts != 2 {
		t.Fatalf("attempts = %d, want 2", attempts)
	}
}

func TestRestartAsAdminSuccessSavesResumeStateAndExits(t *testing.T) {
	app := newElevationTestApp(t)
	app.isElevatedFn = func() bool { return false }
	app.runnings["demo-plugin"] = nil // simulate map entry without crashing process
	app.manifests["demo-plugin"] = plugin.Manifest{Name: "demo-plugin", Version: "1.0.0"}

	var gotExe string
	var gotArgs []string
	app.launchAdminFn = func(exePath string, args []string) error {
		gotExe = exePath
		gotArgs = append([]string(nil), args...)
		return nil
	}
	exitCh := make(chan int, 1)
	app.adminExitFn = func(code int) {
		exitCh <- code
	}

	if err := app.RestartAsAdmin(); err != nil {
		t.Fatalf("RestartAsAdmin failed: %v", err)
	}
	if gotExe == "" {
		t.Fatal("expected non-empty executable path")
	}
	wantArgs := []string{"--wait-pid", strconv.Itoa(os.Getpid())}
	if !reflect.DeepEqual(gotArgs, wantArgs) {
		t.Fatalf("args = %v, want %v", gotArgs, wantArgs)
	}
	if !app.closing.Load() || !app.quitting.Load() {
		t.Fatal("expected closing and quitting flags set on successful launch")
	}

	resumePath := filepath.Join(app.dataDir, updater.ResumeFilename)
	state, exists, err := updater.LoadResumeState(resumePath)
	if err != nil || !exists {
		t.Fatalf("expected resume state to exist, exists=%v err=%v", exists, err)
	}
	if state.Reason != "elevation" {
		t.Fatalf("resume reason = %q, want elevation", state.Reason)
	}

	select {
	case code := <-exitCh:
		if code != 0 {
			t.Fatalf("exit code = %d, want 0", code)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for exitFn")
	}
}

func TestHandlePostUpdateStartupLogsElevationResume(t *testing.T) {
	app := newElevationTestApp(t)
	resumePath := filepath.Join(app.dataDir, updater.ResumeFilename)
	if err := updater.SaveResumeState(resumePath, updater.ResumeState{
		Reason:         "elevation",
		RunningPlugins: []string{},
	}); err != nil {
		t.Fatalf("SaveResumeState failed: %v", err)
	}

	app.handlePostUpdateStartup()

	if _, err := os.Stat(resumePath); !os.IsNotExist(err) {
		t.Fatalf("resume file should be removed after startup, err=%v", err)
	}
	logs := app.logSnapshot()
	found := false
	for _, line := range logs {
		if strings.Contains(line, "底座已切换为管理员身份运行") {
			found = true
			break
		}
	}
	if !found {
		t.Fatalf("expected elevation resume log, got %v", logs)
	}
}

func TestFormatShellExecuteArgs(t *testing.T) {
	cases := []struct {
		name string
		args []string
		want string
	}{
		{name: "empty", args: nil, want: ""},
		{name: "simple", args: []string{"--wait-pid", "1234"}, want: "--wait-pid 1234"},
		{name: "spaces", args: []string{"--dir", `C:\Program Files\My App`}, want: `--dir "C:\Program Files\My App"`},
		{name: "quotes", args: []string{`a"b`}, want: `a\"b`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := formatShellExecuteArgs(tc.args); got != tc.want {
				t.Fatalf("formatShellExecuteArgs(%v) = %q, want %q", tc.args, got, tc.want)
			}
		})
	}
}

func newElevationTestApp(t *testing.T) *App {
	t.Helper()
	dir := t.TempDir()
	return &App{
		baseDir:         dir,
		dataDir:         dir,
		manifests:       map[string]plugin.Manifest{},
		runnings:        map[string]*plugin.Running{},
		lastError:       map[string]string{},
		states:          map[string]map[string]any{},
		licenseStates:   map[string]PluginLicenseStatus{},
		restartCounts:   map[string]int{},
		pending:         map[string]pendingRequest{},
		pluginInstances: map[string]uint64{},
		dispatchQueue:   make(chan events.Event, 8),
		dispatchStop:    make(chan struct{}),
		dispatchDone:    make(chan struct{}),
	}
}
