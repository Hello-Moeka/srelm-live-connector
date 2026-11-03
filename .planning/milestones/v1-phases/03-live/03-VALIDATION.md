---
phase: "03"
slug: "live"
status: validated
nyquist_compliant: true
wave_0_complete: true
created: "2026-11-04"
---

# Phase 03 - Validation Strategy

> Per-phase validation contract reconstructed from all four plans, summaries, automated suites, and the completed 10/10 real-machine UAT.

---

## Test Infrastructure

| Property | Value |
|----------|-------|
| **Framework** | Go `testing`, race detector, React production build |
| **Config file** | `go.mod`, `cmd/gui-wails/frontend/package.json` |
| **Quick run command** | `go test -count=1 ./internal/live ./cmd/gui-wails` |
| **Full suite command** | `go test -count=1 ./...; go vet ./...; npm --prefix cmd/gui-wails/frontend run build` |
| **Estimated runtime** | ~25 seconds plus frontend build |

---

## Sampling Rate

- **After every task commit:** Run `go test -count=1 ./internal/live ./cmd/gui-wails`
- **After every plan wave:** Run `go test -count=1 ./...`
- **Before `$gsd-verify-work`:** Full Go suite, targeted race suite, `go vet`, and frontend build must be green
- **Max feedback latency:** 60 seconds

---

## Per-Task Verification Map

| Task ID | Plan | Wave | Requirement | Threat Ref | Secure Behavior | Test Type | Automated Command | File Exists | Status |
|---------|------|------|-------------|------------|-----------------|-----------|-------------------|-------------|--------|
| 03-01-01 | 01 | 1 | LIVE-01, LIVE-03 | T-03-01, T-03-02, T-03-04 | QR states are generated and polled without exposing credentials | unit | `go test -count=1 ./internal/live -run 'TestQrLogin|TestAuthStateRedaction'` | Yes | Green |
| 03-01-02 | 01 | 1 | LIVE-01 | T-03-01, T-03-04 | Real QR confirmation yields a redacted account view | human + unit proxy | `go test -count=1 ./cmd/gui-wails -run 'TestLiveViewRedaction'`; UAT 1 passed | Yes | Green |
| 03-01-03 | 01 | 1 | LIVE-02, LIVE-03 | T-03-03 | DPAPI session storage, corruption handling, and logout deletion are enforced | unit/integration | `go test -count=1 ./internal/live -run 'TestSessionStore|TestLogoutClearsSession|TestEnvironmentFallbackReadOnly'` | Yes | Green |
| 03-02-01 | 02 | 2 | LIVE-03, LIVE-04 | T-03-05, T-03-07 | Room, Wbi, TLS WSS, and op=8 authentication use only trusted endpoint material | unit/integration | `go test -count=1 ./internal/live -run 'TestResolveRoom|TestWbi|TestLiveHandshake'` | Yes | Green |
| 03-02-02 | 02 | 2 | LIVE-05 | T-03-06, T-03-08 | Compression is bounded; heartbeat and cancellation cannot leave concurrent writers | unit/race | `go test -count=1 ./internal/live -run 'TestZlib|TestBrotli|TestPacketLimit|TestHeartbeat'; go test -race -count=1 ./internal/live` | Yes | Green |
| 03-02-03 | 02 | 2 | LIVE-04, LIVE-05 | T-03-05, T-03-08 | Connection controls expose only redacted state and cancel stale sessions | unit/build | `go test -count=1 ./cmd/gui-wails -run 'TestLiveViewRedaction|TestDisconnectCancelsSession'; npm --prefix cmd/gui-wails/frontend run build` | Yes | Green |
| 03-03-01 | 03 | 3 | LIVE-06 | T-03-09, T-03-10 | A fixed gift packet crosses normalization and plugin dispatch once | integration | `go test -count=1 ./internal/live -run 'TestDispatchSendGift'; go test -count=1 ./cmd/gui-wails -run 'TestLiveDispatchGift'` | Yes | Green |
| 03-03-02 | 03 | 3 | LIVE-06 | T-03-09, T-03-11 | Known event commands normalize and malformed packets are isolated | unit | `go test -count=1 ./internal/events ./internal/live -run 'TestMapBilibiliCmd|TestDispatch'` | Yes | Green |
| 03-03-03 | 03 | 3 | LIVE-06 | T-03-11, T-03-12 | Subscription filtering, queue ordering, and plugin failure isolation hold | integration | `go test -count=1 ./cmd/gui-wails -run 'TestDispatchFiltersSubscriptions|TestDispatchContinuesAfterPluginExit'` | Yes | Green |
| 03-04-01 | 04 | 4 | LIVE-07 | T-03-13, T-03-14 | Reconnect is bounded, rotates hosts, and permanently drops stale generations | unit/race | `go test -race -count=1 ./internal/live -run 'TestSupervisor'` | Yes | Green |
| 03-04-02 | 04 | 4 | LIVE-02, LIVE-03 | T-03-15 | Logout stops live work and diagnostics remain redacted | unit/build | `go test -count=1 ./cmd/gui-wails -run 'TestLogoutStopsLiveSession|TestLiveDiagnosticsRedaction'; npm --prefix cmd/gui-wails/frontend run build` | Yes | Green |
| 03-04-03 | 04 | 4 | LIVE-03, LIVE-06 | T-03-09, T-03-10, T-03-12 | Event schema v1, base, GUI, plugin, and docs remain synchronized | full suite | `go test -count=1 ./...; go vet ./...; npm --prefix cmd/gui-wails/frontend run build` | Yes | Green |
| 03-04-04 | 04 | 4 | LIVE-03, LIVE-07, LIVE-08 | T-03-13, T-03-14, T-03-15, T-03-16 | Real-room events, recovery, chain effects, and privacy are accepted without credential capture | e2e + human | UAT 10/10 passed 2026-11-04; automated reconnect/redaction suites above | Yes | Green |

*Status: pending / green / red / flaky*

---

## Wave 0 Requirements

Existing infrastructure covers all phase requirements. Real Bilibili responses are isolated behind injectable HTTP/WSS test servers and recorded fixtures.

---

## Manual-Only Verifications

| Behavior | Requirement | Why Manual | Test Instructions |
|----------|-------------|------------|-------------------|
| Real account QR confirmation | LIVE-01, LIVE-02 | Requires a real Bilibili account and mobile confirmation | Completed by the user on 2026-11-04; UAT 1 and 2 passed |
| Real-room event-to-chain and disconnect recovery | LIVE-07, LIVE-08 | Requires the actual account, live room, game, and network transition | Completed by the user on 2026-11-04; UAT 7, 8, and 10 passed |

The automated suite independently verifies state transitions, reconnect generation isolation, event mapping, plugin delivery, and redaction. The human results confirm the platform-specific end-to-end behavior.

---

## Validation Sign-Off

- [x] All tasks have automated verification or an automated proxy plus completed human acceptance
- [x] Sampling continuity: no 3 consecutive tasks without automated verification
- [x] Wave 0 has no missing dependencies
- [x] No watch-mode flags
- [x] Feedback latency is below 60 seconds
- [x] `nyquist_compliant: true` set in frontmatter

**Approval:** approved 2026-11-04
