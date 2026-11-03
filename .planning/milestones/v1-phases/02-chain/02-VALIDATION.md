---
phase: "02"
slug: "chain"
status: validated
nyquist_compliant: true
wave_0_complete: true
created: "2026-11-04"
---

# Phase 02 - Validation Strategy

> Per-phase validation contract reconstructed from the completed plan, summary, implementation, automated probes, and user real-machine acceptance.

---

## Test Infrastructure

| Property | Value |
|----------|-------|
| **Framework** | Go `testing`, React production build |
| **Config file** | `go.mod`, `cmd/gui-wails/frontend/package.json` |
| **Quick run command** | `go test -count=1 ./cmd/gui-wails ./plugins/srelm-chain/...` |
| **Full suite command** | `go test -count=1 ./...; npm --prefix cmd/gui-wails/frontend run build` |
| **Estimated runtime** | ~20 seconds plus frontend build |

---

## Sampling Rate

- **After every task commit:** Run `go test -count=1 ./cmd/gui-wails ./plugins/srelm-chain/...`
- **After every plan wave:** Run `go test -count=1 ./...`
- **Before `$gsd-verify-work`:** Full Go suite, frontend build, and Wails/chain build must be green
- **Max feedback latency:** 60 seconds

---

## Per-Task Verification Map

| Task ID | Plan | Wave | Requirement | Threat Ref | Secure Behavior | Test Type | Automated Command | File Exists | Status |
|---------|------|------|-------------|------------|-----------------|-----------|-------------------|-------------|--------|
| 02-01 | 02 | 1 | CHAIN-01 | T-02-03, T-02-05 | Plugin page, schema validation, import flow, and rule persistence reject unsafe input | unit/integration | `go test -count=1 ./cmd/gui-wails -run 'TestLoadPluginConfig|TestValidateConfigSchema|TestFinishPluginImport|TestEventRulesRoundTrip'` | Yes | Green |
| 02-02 | 02 | 1 | CHAIN-01 | T-02-01, T-02-04, T-02-05 | Overlay modes, topmost placement, window targeting, and tokenized HTTP pages are bounded and validated | unit/native-probe | `go test -count=1 ./plugins/srelm-chain -run 'TestOverlay|TestForegroundTarget|TestBrowserSourceURL|TestOverlayHandlers'` | Yes | Green |
| 02-03 | 02 | 1 | CHAIN-01 | T-02-02 | Fullscreen hooks capture only intended keys; window and browser modes preserve normal input | unit/integration | `go test -count=1 ./plugins/srelm-chain -run 'TestHook|TestKeyboardBlocked|TestOnlyFullscreen|TestParseVK'` | Yes | Green |
| 02-04 | 02 | 1 | CHAIN-01 | T-02-03, T-02-05 | Count state and rule evaluation are deterministic, bounded, and reject conflicting configuration | unit | `go test -count=1 ./plugins/srelm-chain/... -run 'TestCountFlow|TestApplyOrder|TestGiftQuantity|TestGuardQuantity|TestSuperChat'` | Yes | Green |
| 02-05 | 02 | 1 | CHAIN-01 | T-02-01, T-02-02, T-02-04 | GUI/plugin integration, event delivery, builds, and real-machine visual behavior are verified | integration/build | `go test -count=1 ./cmd/gui-wails ./plugins/srelm-chain/...; npm --prefix cmd/gui-wails/frontend run build` | Yes | Green |

*Status: pending / green / red / flaky*

---

## Wave 0 Requirements

Existing infrastructure covers all phase requirements.

---

## Manual-Only Verifications

| Behavior | Requirement | Why Manual | Test Instructions |
|----------|-------------|------------|-------------------|
| Native OS overlay visuals and real input capture | CHAIN-01 | Real desktop Z-order, window focus, and game input cannot be fully reproduced by package tests | Completed by the user on 2026-11-04 across fullscreen, window-follow, OBS browser source, decrement, and emergency controls |

The automated native probes cover topmost style, Z-order, resize repaint, tokenized HTTP access, and hook routing; the manual result corroborates the platform-specific outcome.

---

## Validation Sign-Off

- [x] All tasks have automated verification
- [x] Sampling continuity: no 3 consecutive tasks without automated verification
- [x] Wave 0 has no missing dependencies
- [x] No watch-mode flags
- [x] Feedback latency is below 60 seconds
- [x] `nyquist_compliant: true` set in frontmatter

**Approval:** approved 2026-11-04
