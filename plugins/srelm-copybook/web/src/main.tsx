import React, { useCallback, useEffect, useMemo, useRef, useState } from "react";
import ReactDOM from "react-dom/client";
import {
  CopybookWSClient,
  ensureCustomFontLoaded,
  fetchRuntimeInfo,
  fetchState,
} from "./api";
import type { LiveStrokePayload, RuntimeSnapshot } from "./types";
import { OverlayView } from "./views/OverlayView";
import { StudioView } from "./views/StudioView";
import "./styles.css";

const AppRoot: React.FC = () => {
  const params = useMemo(() => new URLSearchParams(window.location.search), []);
  const isOverlay = params.get("mode") === "overlay";
  const layoutOverride = params.get("layout") as "full" | "compact" | null;
  const orientationOverride = params.get("orientation") as "landscape" | "portrait" | null;
  const themeOverride = params.get("theme") as "transparent" | "paper" | null;

  const [snapshot, setSnapshot] = useState<RuntimeSnapshot | null>(null);
  const [liveStroke, setLiveStroke] = useState<LiveStrokePayload | null>(null);
  const [wsConnected, setWsConnected] = useState(false);
  const [errorMsg, setErrorMsg] = useState("");
  const wsRef = useRef<CopybookWSClient | null>(null);

  const applySnapshot = useCallback((next: RuntimeSnapshot) => {
    setSnapshot(next);
    if (next.customFont?.url) {
      void ensureCustomFontLoaded(next.customFont.url);
    }
  }, []);

  const refreshState = useCallback(async () => {
    const snap = await fetchState();
    applySnapshot(snap);
  }, [applySnapshot]);

  useEffect(() => {
    let active = true;
    const client = new CopybookWSClient(
      isOverlay ? "overlay" : "studio",
      (snap) => {
        if (active) applySnapshot(snap);
      },
      (stroke) => {
        if (active) setLiveStroke(stroke);
      },
      (connected) => {
        if (active) setWsConnected(connected);
      },
    );
    wsRef.current = client;

    Promise.all([fetchRuntimeInfo(), fetchState()])
      .then(([rt, snap]) => {
        if (!active) return;
        applySnapshot(snap);
        client.connect(rt.wsUrl);
      })
      .catch((err) => {
        if (active) {
          setErrorMsg(err instanceof Error ? err.message : "连接插件后端失败");
        }
      });

    return () => {
      active = false;
      client.dispose();
    };
  }, [isOverlay, applySnapshot]);

  const sendLiveStroke = useCallback((payload: LiveStrokePayload) => {
    wsRef.current?.sendLiveStroke(payload);
  }, []);

  if (errorMsg) {
    return (
      <div className="boot-screen error">
        <h2>无法连接到鼠标写字帖后端</h2>
        <p>{errorMsg}</p>
      </div>
    );
  }

  if (!snapshot) {
    return (
      <div className="boot-screen">
        <span>正在加载写字帖...</span>
      </div>
    );
  }

  if (isOverlay) {
    return (
      <OverlayView
        snapshot={snapshot}
        liveStroke={liveStroke}
        layoutOverride={layoutOverride}
        orientationOverride={orientationOverride}
        themeOverride={themeOverride}
      />
    );
  }

  return (
    <StudioView
      snapshot={snapshot}
      wsConnected={wsConnected}
      onSnapshotUpdate={applySnapshot}
      onRefreshState={refreshState}
      onSendLiveStroke={sendLiveStroke}
    />
  );
};

ReactDOM.createRoot(document.getElementById("root")!).render(
  <React.StrictMode>
    <AppRoot />
  </React.StrictMode>,
);
