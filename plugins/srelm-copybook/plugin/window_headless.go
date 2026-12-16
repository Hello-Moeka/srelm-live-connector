//go:build !desktop

package main

func isDesktopBuild() bool { return false }

func runDesktopApp(
	dataDir string,
	startHidden bool,
	mgr *CopybookManager,
	srv *CopybookServer,
	headless bool,
	ipcLog func(string, string),
) (showFn func(), topmostFn func(bool), quitFn func(), runFn func() error) {
	return runHeadlessWindow(mgr)
}
