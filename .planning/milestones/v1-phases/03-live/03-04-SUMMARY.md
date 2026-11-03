---
phase: 03-live
plan: 04
subsystem: live
tags: [reconnect, supervisor, redaction, acceptance, e2e]

requires:
  - phase: 03-live
    provides: Authenticated live connection and normalized event dispatch from 03-02 and 03-03
provides:
  - Generation-safe live supervisor with capped reconnect and host rotation
  - Complete logout and session cleanup
  - Redacted connection diagnostics and recovery actions
  - User-confirmed real-room end-to-end acceptance
affects: [milestone-close]

actuals:
  tokens: not-measured
  tasks: 4
  commits: not-measured

tech-stack:
  added: []
  patterns:
    - One supervisor owns the active connection generation
    - Temporary failures reconnect with bounded exponential backoff and host rotation
    - Terminal failures stop reconnecting and expose actionable redacted state
    - Live acceptance evidence records outcomes without credentials

key-files:
  created:
    - internal/live/supervisor.go
    - internal/live/supervisor_test.go
  modified:
    - internal/live/client.go
    - internal/live/auth.go
    - cmd/gui-wails/live_connection.go
    - cmd/gui-wails/live_auth.go
    - cmd/gui-wails/frontend/src/App.tsx
    - contracts/event.schema.json
    - contracts/protocol.md
    - docs/EVENT-MAPPING.md

key-decisions:
  - "Only the current supervisor generation may dispatch events."
  - "Reconnect delays are capped at 30 seconds and rotate discovered hosts."
  - "Terminal authentication and room errors do not enter the reconnect loop."
  - "Acceptance records store outcomes only, never credentials or complete raw packets."

patterns-established:
  - "Live recovery is verified through current-generation and cancellation tests."
  - "Human acceptance is recorded separately from automated protocol tests."

requirements-completed: [LIVE-03, LIVE-07, LIVE-08]

coverage:
  - id: D1
    description: "Temporary network and heartbeat failures enter a bounded reconnect loop; cancellation and terminal errors stop it."
    requirement: LIVE-07
    verification:
      - kind: unit
        ref: "go test -race ./internal/live -count=1"
        status: pass
      - kind: manual_procedural
        ref: "User real-machine acceptance: disconnect and recovery passed"
        status: pass
    human_judgment: true
    rationale: "Reconnect and stale-event behavior must be confirmed under the real network and browser session."
  - id: D2
    description: "Real Bilibili events drive chain counts, overlay state, and plugin status without replay after recovery."
    requirement: LIVE-08
    verification:
      - kind: e2e
        ref: "User real-machine acceptance: event-to-effect flow passed"
        status: pass
    human_judgment: true
    rationale: "The live account, room events, and rendered game overlay cannot be fully reproduced by local automation."
  - id: D3
    description: "Diagnostics and acceptance records exclude cookies, QR keys, tokens, authentication keys, and complete raw packets."
    requirement: LIVE-03
    verification:
      - kind: unit
        ref: "go test ./cmd/gui-wails -run TestLiveDiagnosticsRedaction -count=1"
        status: pass
      - kind: manual_procedural
        ref: "User real-machine privacy check passed"
        status: pass
    human_judgment: true
    rationale: "The final GUI, logs, and local files must be inspected together on the real machine."

duration: not measured
completed: 2026-11-04
status: complete
---

# Phase 03 Plan 04: Recovery and Live Acceptance Summary

**Generation-safe reconnection, complete logout cleanup, redacted diagnostics, and user-confirmed real live acceptance**

## Performance

- **Duration:** not measured
- **Tasks:** 4
- **Files modified:** recovery, authentication, UI, contracts, and acceptance evidence

## Accomplishments

- Added one-active-generation supervision, capped reconnect delays, host rotation, and terminal-error classification.
- Verified cancellation and stale-generation isolation with automated tests.
- Completed logout cleanup and redacted connection diagnostics.
- Recorded user confirmation that all real-room, event, recovery, input, overlay, browser-source, and privacy acceptance items passed.

## Task Commits

1. **Tasks 1-3** - implemented in the pre-release worktree and included in the first public-release history.
2. **Task 4** - user-confirmed real-machine checkpoint; no credentials or raw packets recorded.

## Files Created/Modified

- `internal/live/supervisor.go` and `supervisor_test.go` - Reconnect generation and cancellation controls.
- `cmd/gui-wails/live_connection.go` - Redacted recovery state and actions.
- `cmd/gui-wails/frontend/src/App.tsx` - Reconnect, logout, and acceptance-facing status.
- `contracts` and `docs` - Frozen event and recovery contracts.

## Decisions Made

- Old generations are permanently barred from dispatch after a reconnect or cancellation.
- Recoverable and terminal failures are represented separately.
- Accept only outcome-level real-machine evidence; never persist credentials.

## Verification

- `go test -count=1 ./...`
- `go vet ./...`
- Targeted `go test -race`
- Frontend and Wails production builds
- User real-machine acceptance confirmed on 2026-11-04

## User Acceptance

The user explicitly stated that all real-machine acceptance was completed. The acceptance covers the complete Task 4 checklist: real login, room authentication, supported live events, chain count and overlay, disconnect recovery without replay, logout/session behavior, and credential-redaction checks.

## Next Phase Readiness

All implementation and human acceptance evidence is ready for milestone audit and closure.

## Self-Check: PASSED

---
*Phase: 03-live*
*Completed: 2026-11-04*
