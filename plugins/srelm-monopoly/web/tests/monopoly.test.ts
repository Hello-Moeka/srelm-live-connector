import test from "node:test";
import assert from "node:assert/strict";

import { resolveRollSequence } from "../src/engine/gameLogic.ts";
import { createInitialGameState } from "../src/engine/presets.ts";
import {
  CrossWindowSync,
  sanitizeState,
  type SyncMessage,
} from "../src/engine/syncChannel.ts";
import { sanitizeUploadedFontUrl } from "../src/engine/themeEngine.ts";
import type { GameState } from "../src/types/monopoly.ts";

function jsonResp(status: number, body: unknown): Response {
  return new Response(JSON.stringify(body), {
    status,
    headers: { "Content-Type": "application/json" },
  });
}

function makeBoardState(overrides: Partial<GameState> = {}): GameState {
  const base = createInitialGameState();
  return {
    ...base,
    tiles: [
      { id: "t1", title: "起点", actionType: "none", isStart: true },
      { id: "t2", title: "前进一格", actionType: "forward", actionSteps: 1 },
      { id: "t3", title: "后退一格", actionType: "backward", actionSteps: 1 },
      { id: "t4", title: "终点", actionType: "none", isFinish: true },
    ],
    players: [
      {
        id: "p-1",
        uid: 1,
        name: "测试玩家",
        accentColor: "#ff4d8d",
        position: 0,
        laps: 0,
        rollsLeft: 5,
        totalRolls: 0,
        joinedAt: 1000,
      },
    ],
    selectedPlayerId: "p-1",
    configRevision: 1,
    sessionRevision: 1,
    ...overrides,
  };
}

test("sanitizeUploadedFontUrl allows only safe local /api/font URLs", () => {
  assert.equal(sanitizeUploadedFontUrl("/api/font"), "/api/font");
  assert.equal(sanitizeUploadedFontUrl(" /api/font?v=1734320000 "), "/api/font?v=1734320000");
  assert.equal(
    sanitizeUploadedFontUrl('bad"); } body { background: red; } /*'),
    "",
  );
  assert.equal(sanitizeUploadedFontUrl("https://evil.example.com/a.woff2"), "");
  assert.equal(sanitizeUploadedFontUrl("javascript:alert(1)"), "");

  const cleaned = sanitizeState({
    appearance: {
      ...createInitialGameState().appearance,
      uploadedFontUrl: 'foo"); background: url(https://evil.test);',
    },
  });
  assert.equal(cleaned.appearance.uploadedFontUrl, "");
});

test("resolveRollSequence stops ping-pong tile effect cycles", () => {
  const state = makeBoardState();
  const res = resolveRollSequence(state, "p-1", {
    forcedDiceValue: 1,
    commandSource: "unit-test",
  });
  assert.ok(res.result);
  const trace = res.result.rollEvent.effectTrace;
  // Lands on #2 (forward 1 -> #3), then #3 (backward 1 -> #2), stops because #2 was visited
  assert.equal(trace.length, 2);
  assert.equal(trace[0].targetIndex, 2);
  assert.equal(trace[1].targetIndex, 1);
  assert.equal(res.result.rollEvent.finalPosition, 1);
});

test("CrossWindowSync serializes config writes and updates revisions without 409", async () => {
  let serverConfigRev = 5;
  let serverSessionRev = 3;
  let inFlight = 0;
  let maxInFlight = 0;
  const sentBaseRevs: number[] = [];
  const messages: SyncMessage[] = [];

  const mockFetch = (async (input: RequestInfo | URL, init?: RequestInit) => {
    const url = String(input);
    if (url.startsWith("/api/state")) {
      return jsonResp(200, {
        initialized: true,
        state: makeBoardState({
          configRevision: serverConfigRev,
          sessionRevision: serverSessionRev,
        }),
        clients: 1,
      });
    }
    if (url === "/api/config") {
      inFlight += 1;
      maxInFlight = Math.max(maxInFlight, inFlight);
      const body = JSON.parse(String(init?.body ?? "{}")) as {
        baseConfigRevision: number;
        config: { tiles: GameState["tiles"] };
      };
      sentBaseRevs.push(body.baseConfigRevision);
      await new Promise((r) => setTimeout(r, 25));
      inFlight -= 1;
      if (body.baseConfigRevision !== serverConfigRev) {
        return jsonResp(409, {
          ok: false,
          conflict: true,
          state: makeBoardState({
            configRevision: serverConfigRev,
            sessionRevision: serverSessionRev,
          }),
        });
      }
      serverConfigRev += 1;
      return jsonResp(200, {
        ok: true,
        state: makeBoardState({
          tiles: body.config.tiles,
          configRevision: serverConfigRev,
          sessionRevision: serverSessionRev,
        }),
      });
    }
    return jsonResp(404, { ok: false });
  }) as typeof fetch;

  const sync = new CrossWindowSync(
    "control",
    (msg) => messages.push(msg),
    undefined,
    { fetchImpl: mockFetch, skipAutoConnect: true, throttleMs: 10 },
  );

  await sync.bootstrapFromServer();

  const s1 = makeBoardState({
    configRevision: 5,
    sessionRevision: 3,
    tiles: [{ id: "t1", title: "第一轮编辑", actionType: "none" }],
  });
  sync.broadcastConfig(s1);
  // Wait for first request to enter flight before queueing second edit
  await new Promise((r) => setTimeout(r, 15));

  const s2 = makeBoardState({
    configRevision: 5, // Still carrying pre-ack React revision 5
    sessionRevision: 3,
    tiles: [{ id: "t1", title: "连续第二次编辑", actionType: "none" }],
  });
  sync.broadcastConfig(s2);

  await new Promise((r) => setTimeout(r, 90));
  sync.close();

  assert.equal(maxInFlight, 1, "config requests must stay single-flight");
  assert.deepEqual(sentBaseRevs, [5, 6]);
  const conflicts = messages.filter(
    (m) => m.type === "STATE_SYNC" && m.conflict === true,
  );
  assert.equal(conflicts.length, 0);
});

test("CrossWindowSync queues session writes before bootstrap finishes without baseRevision=0", async () => {
  let serverSessionRev = 8;
  const sentBaseRevs: number[] = [];

  const mockFetch = (async (input: RequestInfo | URL, init?: RequestInit) => {
    const url = String(input);
    if (url.startsWith("/api/state")) {
      await new Promise((r) => setTimeout(r, 20));
      return jsonResp(200, {
        initialized: true,
        state: makeBoardState({ configRevision: 2, sessionRevision: serverSessionRev }),
        clients: 1,
      });
    }
    if (url === "/api/session") {
      const body = JSON.parse(String(init?.body ?? "{}")) as {
        baseSessionRevision: number;
      };
      sentBaseRevs.push(body.baseSessionRevision);
      serverSessionRev += 1;
      return jsonResp(200, {
        ok: true,
        state: makeBoardState({ configRevision: 2, sessionRevision: serverSessionRev }),
      });
    }
    return jsonResp(404, { ok: false });
  }) as typeof fetch;

  const sync = new CrossWindowSync(
    "control",
    () => {},
    undefined,
    { fetchImpl: mockFetch, skipAutoConnect: true, throttleMs: 10 },
  );

  const bootstrapPromise = sync.bootstrapFromServer();
  // Fire rapid edits before bootstrap completes, carrying stale revision 0
  sync.broadcastSession(makeBoardState({ configRevision: 0, sessionRevision: 0 }));
  sync.broadcastSession(makeBoardState({ configRevision: 0, sessionRevision: 0 }));
  await bootstrapPromise;
  await new Promise((r) => setTimeout(r, 30));
  sync.close();

  assert.deepEqual(sentBaseRevs, [8]);
});

test("CrossWindowSync deduplicates duplicate ROLL_TRIGGER events by rollId", async () => {
  const received: SyncMessage[] = [];
  const sync = new CrossWindowSync(
    "overlay",
    (msg) => received.push(msg),
    undefined,
    { skipAutoConnect: true },
  );

  const rollState = makeBoardState({ configRevision: 1, sessionRevision: 2 });
  const deliver = (sync as unknown as { deliverMessage: (m: SyncMessage) => void })
    .deliverMessage.bind(sync);

  const rollEvent = {
    rollId: "roll-dup-1",
    playerId: "p-1",
    playerName: "测试玩家",
    diceValue: 3,
    diceSides: 6,
    startPosition: 0,
    stepsPath: [1, 2, 3],
    effectTrace: [],
    finalPosition: 3,
    lapsDelta: 0,
    triggeredTileTitle: "终点",
    timestamp: Date.now(),
    commandSource: "test",
  };

  deliver({ type: "ROLL_TRIGGER", senderId: "ctl-a", state: rollState, rollEvent });
  deliver({ type: "ROLL_TRIGGER", senderId: "server", state: rollState, rollEvent });
  sync.close();

  const rolls = received.filter((m) => m.type === "ROLL_TRIGGER");
  assert.equal(rolls.length, 1);
});
