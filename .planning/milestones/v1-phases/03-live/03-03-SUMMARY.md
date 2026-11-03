---
phase: 03-live
plan: 03
subsystem: live
tags: [bilibili, websocket, event-normalization, plugin-dispatch, wails]

requires:
  - phase: 03-live
    provides: Authenticated room connection and decoded op=5 business packets from 03-02
provides:
  - Minimal normalized live events with standard user identity
  - Batch gift, guard, superchat, interaction, like, and unknown command mapping
  - Shared simulator and live plugin dispatch with subscription filtering
affects: [03-04]

actuals:
  tokens: not-measured
  tasks: 3
  commits: 2

tech-stack:
  added: []
  patterns:
    - Standard user identity is carried as user.uid and user.uname
    - Raw platform packets and connection credentials never cross the plugin boundary
    - Aggregate gift display packets are dropped to avoid duplicate delivery
    - Simulator and live connection use one ordered plugin dispatch path

key-files:
  created:
    - internal/live/dispatch_test.go
    - internal/live/testdata/op5_send_gift.json
    - internal/live/testdata/op5_send_gift_batch.json
    - internal/live/testdata/op5_danmu.json
    - internal/live/testdata/op5_guard.json
    - internal/live/testdata/op5_superchat.json
    - internal/live/testdata/op5_interact.json
    - internal/live/testdata/op5_like.json
    - internal/live/testdata/op5_unknown.json
    - cmd/gui-wails/live_dispatch.go
    - cmd/gui-wails/live_dispatch_test.go
  modified:
    - internal/events/events.go
    - internal/events/events_test.go
    - internal/live/dispatch.go
    - cmd/gui-wails/live_connection.go
    - cmd/gui-wails/plugin_actions.go
    - internal/plugin/process_test.go
    - contracts/protocol.md
    - README.md

key-decisions:
  - "All events from a known sender use the same user object with uid and uname instead of command-specific user fields."
  - "Plugins receive only fields needed for behavior; raw WebSocket payloads, avatars, cookies, and authentication material stay in the base process."
  - "A SEND_GIFT batch is forwarded once with data.num and a single-item data.price; combo and derived aggregate packets are ignored."
  - "SC text uses the common text field and its amount uses data.price."
  - "Interaction msg_type uses the stable mapping 1 enter, 2 follow, 3 share, 4 special follow, 5 mutual follow, 6 like."

patterns-established:
  - "Normalization validates command shape, numeric bounds, and event size before dispatch."
  - "Dispatch filters by subscription and isolates stopped or failing plugins from healthy subscribers."
  - "Dispatch diagnostics include event ID, plugin name, and error category only."

requirements-completed: [LIVE-06]

coverage:
  - id: D1
    description: "Known Bilibili business commands normalize into the six-event plugin contract while unknown commands stay isolated as system events."
    requirement: LIVE-06
    verification:
      - kind: unit
        ref: "go test ./internal/events ./internal/live -count=1"
        status: pass
      - kind: integration
        ref: "go test ./cmd/gui-wails -run 'TestLiveDispatchGift|TestDispatchFiltersSubscriptions|TestDispatchContinuesAfterPluginExit' -count=1"
        status: pass
    human_judgment: false
  - id: D2
    description: "Danmu, gift, guard, superchat, interaction, and like events carry standard user.uid and user.uname when Bilibili supplies a sender."
    requirement: LIVE-06
    verification:
      - kind: unit
        ref: "go test ./internal/live -run 'TestDispatchKnownAndUnknownCommands|TestDispatchBatchGiftKeepsQuantityOnce|TestDispatchInteractionTypesAndIdentity' -count=1"
        status: pass
      - kind: integration
        ref: "go test ./internal/plugin -run TestRunningSendEventPreservesMinimalNormalizedPayload -count=1"
        status: pass
    human_judgment: false
  - id: D3
    description: "Batch gifts are delivered once with quantity and price, while duplicate combo and derived aggregate packets are discarded."
    requirement: LIVE-06
    verification:
      - kind: unit
        ref: "go test ./internal/live -run 'TestDispatchBatchGiftKeepsQuantityOnce|TestDispatchIgnoresBatchDisplayDuplicates' -count=1"
        status: pass
    human_judgment: false

duration: not measured
completed: 2026-11-03
status: complete
---

# Phase 03 Plan 03: Live Event Normalization Summary

**Minimal plugin events with standard sender identity, batch-safe gifts, and one shared live/simulator dispatch path**

## Performance

- **Duration:** not measured across the interrupted implementation session
- **Tasks:** 3
- **Files modified:** 20

## Accomplishments

- Added `user.uid` and `user.uname` as the shared identity fields for danmu, gift, guard, superchat, interact, and like events.
- Added bounded `op=5` normalization for gift name, batch quantity, unit price, guard level, SC text and amount, interaction type, and unknown commands.
- Discarded `COMBO_SEND`, `COMBO_END`, `GIFT_STAR_PROCESS`, and `LIKE_INFO_V3_UPDATE` so batch and aggregate display packets do not double-count business effects.
- Moved simulator and real live delivery onto one ordered plugin dispatch function with subscription filtering and per-plugin failure isolation.
- Confirmed the plugin boundary contains business fields only and excludes raw packets and sender fields duplicated under `data`.

## Task Commits

1. **Tasks 1-2: Normalize live events and preserve sender identity** - `66089ee` (feat)
2. **Task 3: Share live and simulator plugin dispatch** - `d7f8406` (feat)

## Files Created/Modified

- `internal/events/events.go` - Standard user type and expanded command mapping
- `internal/live/dispatch.go` - Minimal event normalization and duplicate packet filtering
- `cmd/gui-wails/live_dispatch.go` - Shared ordered dispatch for simulator and live events
- `cmd/gui-wails/live_connection.go` - Routes authenticated live events through the shared dispatcher
- `internal/live/dispatch_test.go` and `internal/live/testdata/*` - Golden packets for all supported event classes
- `cmd/gui-wails/live_dispatch_test.go` - Plugin process, subscription, generation, and redaction tests
- `contracts/protocol.md` and `README.md` - Plugin event field contract

## Decisions Made

- User identity is always a standard nested object, regardless of which platform packet carried it.
- Gift `num` is the current batch quantity and `price` remains the single-gift price; quantity multiplication belongs to the plugin rule layer.
- SC text uses `text`, while the amount uses `data.price`.
- Unknown commands remain `system` events with command and unknown marker fields only.

## Deviations from Plan

The original plan expected unknown events and known events to retain the full raw packet in `Data["raw"]`. The current user instruction tightened the boundary to only necessary business fields, so raw packets are parsed internally and never forwarded to plugins. The 03-03 tests explicitly assert that `raw` does not cross the plugin boundary.

`LIVE-03` is shared with the remaining live recovery work and is intentionally not marked complete by this summary. Log redaction and event-boundary checks pass here, but the final connection diagnostics and full acceptance remain in `03-04`.

## Issues Encountered

- Windows race instrumentation initially failed inside the sandbox because the bundled GCC executable could not be launched. The permitted sandbox-external race run passed.
- A plain Go build of the Wails executable is not a valid production launch path. The production Wails build completed successfully.

## Verification

- `go test ./... -count=1`
- `go vet ./...`
- `go mod verify`
- `go test -race ./internal/live ./cmd/gui-wails ./internal/plugin -count=1`
- `npm --prefix cmd/gui-wails/frontend run build`
- `wails build -m -nosyncgomod -skipbindings -trimpath -nopackage -platform windows/amd64`
- `git diff --check`

Real-room event field positions, live end-to-end delivery, disconnect recovery, and chain overlay behavior remain user acceptance items.

## Next Phase Readiness

Ready for `03-04` supervisor reconnection, logout cleanup, redacted diagnostics, and user acceptance handoff.

## Self-Check: PASSED

---
*Phase: 03-live*
*Completed: 2026-11-03*
