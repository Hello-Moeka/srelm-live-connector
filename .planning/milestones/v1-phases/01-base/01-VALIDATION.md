---
phase: "01"
slug: "base"
status: validated
nyquist_compliant: true
wave_0_complete: true
created: "2026-11-04"
---

# Phase 01 - Validation Strategy

> Per-phase validation contract reconstructed from the completed plan, summary, implementation, and test suite.

---

## Test Infrastructure

| Property | Value |
|----------|-------|
| **Framework** | Go `testing` |
| **Config file** | `go.mod` |
| **Quick run command** | `go test -count=1 ./internal/... ./cmd/base` |
| **Full suite command** | `go test -count=1 ./...` |
| **Estimated runtime** | ~10 seconds |

---

## Sampling Rate

- **After every task commit:** Run `go test -count=1 ./internal/... ./cmd/base`
- **After every plan wave:** Run `go test -count=1 ./...`
- **Before `$gsd-verify-work`:** Full suite must be green
- **Max feedback latency:** 30 seconds

---

## Per-Task Verification Map

| Task ID | Plan | Wave | Requirement | Threat Ref | Secure Behavior | Test Type | Automated Command | File Exists | Status |
|---------|------|------|-------------|------------|-----------------|-----------|-------------------|-------------|--------|
| 01-01 | 01 | 1 | BASE-01 | T-01-02, T-01-05 | Manifest, protocol, and entry validation reject unsafe or incompatible plugins | unit/integration | `go test -count=1 ./internal/ipc ./internal/plugin` | Yes | Green |
| 01-02 | 01 | 1 | BASE-01 | T-01-04 | Six event kinds and malformed payload handling are validated | unit | `go test -count=1 ./internal/events` | Yes | Green |
| 01-03 | 01 | 1 | BASE-01 | T-01-03, T-01-04 | Live-platform details remain behind a bounded, redacted adapter boundary | unit | `go test -count=1 ./internal/events ./internal/ipc` | Yes | Green |
| 01-04 | 01 | 1 | BASE-01 | T-01-01, T-01-02, T-01-03, T-01-04 | Plugin import, permissions, environment filtering, lifecycle, and failure isolation are enforced | unit/integration | `go test -count=1 ./internal/plugin` | Yes | Green |
| 01-05 | 01 | 1 | BASE-01 | T-01-04 | Simulator script and plugin-process delivery remain ordered and bounded | integration | `go test -count=1 ./internal/sim ./internal/plugin` | Yes | Green |
| 01-06 | 01 | 1 | BASE-01 | T-01-01, T-01-05 | Buildable distribution and full contract suite remain green | build/integration | `go test -count=1 ./...; go vet ./...` | Yes | Green |

*Status: pending / green / red / flaky*

---

## Wave 0 Requirements

Existing infrastructure covers all phase requirements.

---

## Manual-Only Verifications

All phase behaviors have automated verification. The completed milestone-level real-machine acceptance is recorded separately and does not replace these tests.

---

## Validation Sign-Off

- [x] All tasks have automated verification
- [x] Sampling continuity: no 3 consecutive tasks without automated verification
- [x] Wave 0 has no missing dependencies
- [x] No watch-mode flags
- [x] Feedback latency is below 30 seconds
- [x] `nyquist_compliant: true` set in frontmatter

**Approval:** approved 2026-11-04
