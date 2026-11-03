---
phase: 03-live
plan: 01
subsystem: auth
tags: [bilibili, qr-login, dpapi, wails, react]

requires:
  - phase: 01-base
    provides: Base application lifecycle and plugin host
  - phase: 02-chain
    provides: Wails/React UI and plugin subpage boundaries
provides:
  - QR login state machine backed by the Bilibili passport API
  - Current-user DPAPI session storage outside the repository
  - Redacted Wails authentication and logout bindings
affects: [03-02, 03-03, 03-04]

actuals:
  tokens: not-measured
  tasks: 3
  commits: 1

tech-stack:
  added:
    - github.com/skip2/go-qrcode v0.0.0-20200617195104-da1b6568686e
  patterns:
    - Backend-owned credentials with a redacted view DTO
    - Generation-based invalidation for QR polling
    - Current-user DPAPI encryption with atomic file replacement

key-files:
  created:
    - internal/live/auth.go
    - internal/live/auth_test.go
    - internal/live/session_store_windows.go
    - internal/live/session_store_other.go
    - internal/live/session_store_test.go
    - cmd/gui-wails/live_auth.go
    - cmd/gui-wails/live_auth_test.go
  modified:
    - cmd/gui-wails/app.go
    - cmd/gui-wails/frontend/src/App.tsx
    - cmd/gui-wails/frontend/src/App.css
    - cmd/gui-wails/frontend/wailsjs/go/main/App.d.ts
    - cmd/gui-wails/frontend/wailsjs/go/main/App.js
    - cmd/gui-wails/frontend/wailsjs/go/models.ts
    - go.mod
    - go.sum

key-decisions:
  - "QR login is the official authentication path; BILI_SESSDATA remains a read-only development fallback."
  - "Only a redacted AuthView crosses the Wails boundary; cookies and polling keys remain in the backend."
  - "DPAPI uses the current Windows user and stores the session under LOCALAPPDATA."

patterns-established:
  - "Credential holders stay in internal/live and expose narrow DTOs to the frontend."
  - "Session files are atomically replaced and validated before restoring login state."

requirements-completed: [LIVE-01, LIVE-02]

coverage:
  - id: D1
    description: "QR login state machine reaches waiting, confirmed, success, expired, and error states without exposing authentication material."
    requirement: LIVE-01
    verification:
      - kind: unit
        ref: "go test ./internal/live -run 'TestQrLogin|TestAuthStateRedaction' -count=1"
        status: pass
    human_judgment: false
  - id: D2
    description: "A real Bilibili account can scan the app QR code and the UI displays the redacted nickname and UID."
    requirement: LIVE-02
    verification:
      - kind: manual_procedural
        ref: "User screenshot: login verified with nickname and UID"
        status: pass
    human_judgment: true
    rationale: "Only the account owner can complete the Bilibili mobile confirmation."
  - id: D3
    description: "DPAPI session persistence, invalid-session cleanup, logout cleanup, and read-only environment fallback."
    requirement: LIVE-03
    verification:
      - kind: unit
        ref: "go test ./internal/live -run 'TestSessionStore|TestLogoutClearsSession|TestEnvironmentFallbackReadOnly' -count=1"
        status: pass
    human_judgment: false

duration: not measured
completed: 2026-11-03
status: complete
---

# Phase 03 Plan 01: QR Login and Secure Session Summary

**Bilibili QR login with generation-safe polling, redacted frontend state, and current-user DPAPI session persistence**

## Performance

- **Duration:** not measured; implementation predated the Git baseline
- **Tasks:** 3
- **Files modified:** 16

## Accomplishments

- Added the complete QR login state machine and local fake-service tests.
- Added current-user DPAPI storage at `%LOCALAPPDATA%\SrelmB站玩法连接器\session.dat`.
- Added Wails login/logout bindings and a QR login panel that displays nickname and UID.
- Verified a real account scan; the GUI displayed `登录已验证` with the redacted account identity.

## Task Commits

1. **Task 1: QR generation, polling, and redacted account display** - `0879931` (baseline)
2. **Task 2: Real account QR login acceptance** - user-confirmed manual checkpoint
3. **Task 3: DPAPI restore, expiry, and logout cleanup** - `0879931` (baseline)

## Files Created/Modified

- `internal/live/auth.go` - QR login, polling, nav validation, and redacted auth state
- `internal/live/session_store_windows.go` - current-user DPAPI session storage
- `cmd/gui-wails/live_auth.go` - Wails authentication bindings
- `cmd/gui-wails/frontend/src/App.tsx` - QR login and account UI

## Decisions Made

- Kept Bilibili credentials inside the base process and exposed only a narrow auth DTO.
- Preserved the read-only `BILI_SESSDATA` fallback without writing it to disk.

## Deviations from Plan

The code was already present when the Git repository was initialized, so Tasks 1 and 3 share the baseline commit rather than separate task commits. Behavior and verification were completed as planned.

`LIVE-03` is declared by this plan but is shared across `03-02` through `03-04`. This summary deliberately does not mark it complete; the remaining plans must finish their own credential-boundary and redaction checks first.

## Issues Encountered

- The initial executable was built without Wails production tags; rebuilding with `wails build` resolved the startup error.

## User Setup Required

None - QR login is performed inside the application.

## Next Phase Readiness

Ready for `03-02` room resolution, Wbi signing, and the WSS handshake.

---
*Phase: 03-live*
*Completed: 2026-11-03*
