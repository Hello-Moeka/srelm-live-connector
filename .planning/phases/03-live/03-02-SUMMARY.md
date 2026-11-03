---
phase: 03-live
plan: 02
subsystem: live
tags: [bilibili, websocket, wbi, brotli, zlib, wails]

requires:
  - phase: 03-live
    provides: QR login and current-user DPAPI session storage from 03-01
provides:
  - Resolved room identity, Wbi signing, danmu host discovery, and op=8 authentication
  - Bounded plain/zlib/Brotli packet decoding and 30-second heartbeat
  - Redacted connection state and save/connect/cancel/disconnect UI controls
affects: [03-03, 03-04]

actuals:
  tokens: not-measured
  tasks: 3
  commits: 2

tech-stack:
  added:
    - github.com/gorilla/websocket
    - github.com/andybalholm/brotli
  patterns:
    - Generation IDs reject stale connection state after cancellation
    - TLS-only WSS endpoints discovered through getDanmuInfo
    - Strictly bounded recursive packet decompression
    - Redacted LiveConnectionView across the Wails boundary

key-files:
  created:
    - internal/live/room.go
    - internal/live/room_test.go
    - internal/live/wbi.go
    - internal/live/wbi_test.go
    - internal/live/client.go
    - internal/live/client_test.go
    - cmd/gui-wails/live_connection.go
    - cmd/gui-wails/live_connection_test.go
  modified:
    - internal/live/packet.go
    - internal/live/packet_test.go
    - cmd/gui-wails/app.go
    - cmd/gui-wails/frontend/src/App.tsx
    - cmd/gui-wails/frontend/src/App.css
    - cmd/gui-wails/frontend/wailsjs/go/main/App.d.ts
    - cmd/gui-wails/frontend/wailsjs/go/main/App.js
    - cmd/gui-wails/frontend/wailsjs/go/models.ts
    - go.mod
    - go.sum

key-decisions:
  - "Only op=8 changes the connection to authenticated; a successful TCP or WSS connection is insufficient."
  - "Danmu host selection accepts only TLS WSS endpoints returned by getDanmuInfo."
  - "Authentication material remains in internal/live and never crosses into the Wails DTO or plugin event boundary."
  - "Packet decoding has a 16 MiB output cap and a maximum nesting depth of four."

patterns-established:
  - "Connection lifecycle is owned by one generation-scoped supervisor."
  - "Connection diagnostics expose state, room identity, popularity, and error codes without URLs or credentials."

requirements-completed: [LIVE-04, LIVE-05]

coverage:
  - id: D1
    description: "Short room IDs resolve through room_init, Wbi parameters are signed, getDanmuInfo returns a TLS WSS endpoint, and op=7 authentication reaches authenticated only after op=8."
    requirement: LIVE-04
    verification:
      - kind: unit
        ref: "go test ./internal/live -run 'TestResolveRoom|TestWbi|TestLiveHandshake' -count=1"
        status: pass
      - kind: integration
        ref: "go test ./... -count=1"
        status: pass
    human_judgment: true
    rationale: "A real authenticated Bilibili room still requires the account owner and network environment."
  - id: D2
    description: "Plain, zlib, and Brotli packets decode within bounds; op=3 popularity is separated from op=5 business packets; heartbeat and cancellation stop cleanly."
    requirement: LIVE-05
    verification:
      - kind: unit
        ref: "go test ./internal/live -count=1"
        status: pass
      - kind: unit
        ref: "go test -race ./internal/live -count=1"
        status: pass
    human_judgment: false
  - id: D3
    description: "The live page separates saving, connecting, cancelling, and disconnecting while displaying only redacted connection diagnostics."
    verification:
      - kind: unit
        ref: "go test ./cmd/gui-wails -run 'TestLiveViewRedaction|TestDisconnectCancelsSession' -count=1"
        status: pass
      - kind: automated_ui
        ref: "npm --prefix cmd/gui-wails/frontend run build"
        status: pass
    human_judgment: true
    rationale: "Visual state transitions and real-room usability require desktop interaction."

duration: not measured
completed: 2026-11-03
status: complete
---

# Phase 03 Plan 02: Live Connection Summary

**Generation-safe Bilibili room resolution, Wbi signing, bounded WSS decoding, and redacted connection controls**

## Performance

- **Duration:** not measured across the interrupted implementation session
- **Tasks:** 3
- **Files modified:** 22

## Accomplishments

- Added `room_init` short-ID resolution with room, anchor, and live-state details.
- Added Wbi mixin-key extraction and deterministic parameter signing.
- Added `getDanmuInfo`, TLS-only host selection, `op=7` authentication, and `op=8` state confirmation.
- Added bounded plain, zlib, and Brotli packet decoding with 16 MiB and four-level limits.
- Added 30-second `op=2` heartbeat, `op=3` popularity handling, and cancel-safe shutdown.
- Added live page save, connect, cancel, disconnect, redacted status, and error-code presentation.

## Task Commits

1. **Tasks 1-2: Room resolution, Wbi, WSS authentication, decoding, and heartbeat** - `efa7220` (feat)
2. **Task 3: Live connection controls and redacted UI** - `a927471` (feat)

## Files Created/Modified

- `internal/live/room.go` and `room_test.go` - Short-ID resolution and room metadata.
- `internal/live/wbi.go` and `wbi_test.go` - Mixin-key construction and signed request parameters.
- `internal/live/client.go` and `client_test.go` - Cancellable HTTP/WSS session, authentication, packet loop, and heartbeat.
- `internal/live/packet.go` and `packet_test.go` - Bounded zlib/Brotli decoding and popularity frames.
- `cmd/gui-wails/live_connection.go` and `live_connection_test.go` - Wails bindings and redacted connection DTO.
- `cmd/gui-wails/frontend/src/App.tsx` and `App.css` - Connection controls and status cards.

## Decisions Made

- Kept all authentication material inside `internal/live`; the frontend receives only redacted connection state.
- Rejected non-TLS WSS endpoints and treated `op=8` as the sole authenticated signal.
- Used generation IDs so a cancelled session cannot publish later state over a replacement session.

## Deviations from Plan

Tasks 1 and 2 were landed in one protocol-layer commit because their room, WBI, WSS, packet, and heartbeat tests share one fake session harness. No product scope was skipped.

## Issues Encountered

- Windows race instrumentation with a non-ASCII default Go cache path needed an ASCII temporary cache and an unsandboxed run. The race suite itself passed.
- A Wails executable built without production tags failed at startup; the production `wails build` path is required.

## User Setup Required

None for automated verification. A real Bilibili account and an active room are required for live acceptance.

## Next Phase Readiness

Ready for `03-03` event normalization and shared plugin dispatch. Real-room authentication, network recovery, and in-game effects remain user acceptance items.

## Self-Check: PASSED

---
*Phase: 03-live*
*Completed: 2026-11-03*
