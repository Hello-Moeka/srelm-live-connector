import { execFile } from "node:child_process";
import fs from "node:fs";
import type { IncomingMessage, ServerResponse } from "node:http";
import path from "node:path";
import { defineConfig, type Connect, type Plugin } from "vite";
import react from "@vitejs/plugin-react";

function inferFontMime(fileName: string): string {
  const lower = fileName.toLowerCase();
  if (lower.endsWith(".woff2")) return "font/woff2";
  if (lower.endsWith(".woff")) return "font/woff";
  if (lower.endsWith(".otf")) return "font/otf";
  return "font/ttf";
}

function monopolySyncPlugin(): Plugin {
  const stateFile = path.resolve(__dirname, ".monopoly-state.json");
  const fontFile = path.resolve(__dirname, ".monopoly-custom-font.bin");
  const fontMetaFile = path.resolve(__dirname, ".monopoly-custom-font.json");

  let latestState: Record<string, unknown> | null = null;
  let configRevision = 1;
  let sessionRevision = 1;
  let fontMeta: { fileName: string; mime: string } | null = null;
  let cachedSystemFonts: string[] | null = null;
  let fontLoadPromise: Promise<string[]> | null = null;
  const sseClients = new Set<ServerResponse>();

  const CJK_FONT_KEYWORDS = [
    "microsoft yahei",
    "simhei",
    "kaiti",
    "simsun",
    "fangsong",
    "dengxian",
    "youyuan",
    "nsimsun",
    "harmonyos",
    "alimama",
    "source han",
    "noto sans sc",
    "noto serif sc",
    "smiley sans",
    "misans",
    "pingfang",
    "fz",
    "st",
  ];

  const isCjkPriorityFont = (name: string): boolean => {
    if (/[\u4e00-\u9fa5]/.test(name)) return true;
    const lower = name.toLowerCase();
    return CJK_FONT_KEYWORDS.some((kw) => lower.includes(kw));
  };

  const loadSystemFonts = async (forceRefresh = false): Promise<string[]> => {
    if (!forceRefresh && cachedSystemFonts) {
      return cachedSystemFonts;
    }

    if (process.platform !== "win32") {
      cachedSystemFonts = [];
      return cachedSystemFonts;
    }

    if (fontLoadPromise) {
      return fontLoadPromise;
    }

    const psCommand =
      "[Console]::OutputEncoding=[System.Text.Encoding]::UTF8; Add-Type -AssemblyName System.Drawing; (New-Object System.Drawing.Text.InstalledFontCollection).Families | ForEach-Object { $_.Name }";

    fontLoadPromise = (async () => {
      const rawStdout = await new Promise<string>((resolve, reject) => {
        execFile(
          "powershell.exe",
          ["-NoProfile", "-NonInteractive", "-Command", psCommand],
          { maxBuffer: 4 * 1024 * 1024, timeout: 10000, windowsHide: true },
          (err, stdout) => {
            if (err) {
              reject(err);
              return;
            }
            resolve(stdout);
          },
        );
      });

      const unique = new Set<string>();
      for (const line of rawStdout.split(/\r?\n/)) {
        const trimmed = line.trim();
        if (!trimmed || trimmed.startsWith("@")) continue;
        unique.add(trimmed);
      }

      const sorted = Array.from(unique).sort((a, b) => {
        const aCjk = isCjkPriorityFont(a);
        const bCjk = isCjkPriorityFont(b);
        if (aCjk !== bCjk) return aCjk ? -1 : 1;
        return a.localeCompare(b, "zh-CN");
      });

      cachedSystemFonts = sorted;
      return sorted;
    })().finally(() => {
      fontLoadPromise = null;
    });

    return fontLoadPromise;
  };

  try {
    if (fs.existsSync(stateFile)) {
      const raw = fs.readFileSync(stateFile, "utf-8");
      if (raw.trim()) latestState = JSON.parse(raw) as Record<string, unknown>;
    }
  } catch {
    latestState = null;
  }

  try {
    if (fs.existsSync(fontMetaFile) && fs.existsSync(fontFile)) {
      const raw = fs.readFileSync(fontMetaFile, "utf-8");
      if (raw.trim()) fontMeta = JSON.parse(raw) as { fileName: string; mime: string };
    }
  } catch {
    fontMeta = null;
  }

  const persistToDisk = (state: Record<string, unknown>) => {
    latestState = state;
    try {
      const tmp = `${stateFile}.tmp`;
      fs.writeFileSync(tmp, JSON.stringify(state), "utf-8");
      fs.renameSync(tmp, stateFile);
    } catch {
      // ignore disk write errors
    }
  };

  const broadcastSse = (payload: unknown) => {
    const line = `event: sync\ndata: ${JSON.stringify(payload)}\n\n`;
    for (const res of sseClients) {
      try {
        res.write(line);
      } catch {
        sseClients.delete(res);
      }
    }
  };

  const broadcastClientsCount = () => {
    broadcastSse({
      type: "CLIENTS_COUNT",
      clients: sseClients.size,
    });
  };

  const readRawBody = (req: IncomingMessage, maxBytes: number): Promise<Buffer> =>
    new Promise((resolve, reject) => {
      const chunks: Buffer[] = [];
      let total = 0;
      req.on("data", (chunk: Buffer) => {
        total += chunk.length;
        if (total > maxBytes) {
          reject(new Error("payload too large"));
          return;
        }
        chunks.push(chunk);
      });
      req.on("end", () => resolve(Buffer.concat(chunks)));
      req.on("error", reject);
    });

  const readJsonBody = async (req: IncomingMessage): Promise<Record<string, unknown>> => {
    const buf = await readRawBody(req, 4 * 1024 * 1024);
    const text = buf.toString("utf-8").trim();
    return text ? (JSON.parse(text) as Record<string, unknown>) : {};
  };

  const noCacheHeaders = {
    "Cache-Control": "no-store, no-cache, must-revalidate, proxy-revalidate",
    Pragma: "no-cache",
    Expires: "0",
    "X-Content-Type-Options": "nosniff",
  };

  const normalizeLatestState = (patch: Record<string, unknown>) => {
    const next: Record<string, unknown> = {
      ...(latestState ?? {}),
      ...patch,
      configRevision,
      sessionRevision,
      updatedAt: Date.now(),
    };
    persistToDisk(next);
    return next;
  };

  const attachRoutes = (middlewares: Connect.Server) => {
    middlewares.use(async (req, res, next) => {
      const reqUrl = req.url ?? "/";
      const parsedUrl = new URL(reqUrl, "http://127.0.0.1");
      const pathname = parsedUrl.pathname;

      if (pathname === "/api/system-fonts" && req.method === "GET") {
        const forceRefresh = parsedUrl.searchParams.get("refresh") === "1";
        try {
          const fonts = await loadSystemFonts(forceRefresh);
          res.writeHead(200, {
            ...noCacheHeaders,
            "Content-Type": "application/json; charset=utf-8",
          });
          res.end(
            JSON.stringify({
              ok: true,
              total: fonts.length,
              fonts,
            }),
          );
        } catch (err) {
          res.writeHead(500, {
            ...noCacheHeaders,
            "Content-Type": "application/json; charset=utf-8",
          });
          res.end(
            JSON.stringify({
              ok: false,
              total: 0,
              fonts: [],
              error: String(err),
            }),
          );
        }
        return;
      }

      if (pathname === "/api/font") {
        if (req.method === "GET") {
          if (!fontMeta || !fs.existsSync(fontFile)) {
            res.writeHead(404, noCacheHeaders);
            res.end();
            return;
          }
          try {
            const bin = fs.readFileSync(fontFile);
            res.writeHead(200, {
              ...noCacheHeaders,
              "Content-Type": fontMeta.mime || "font/ttf",
              "Content-Length": String(bin.length),
            });
            res.end(bin);
          } catch (err) {
            res.writeHead(500, noCacheHeaders);
            res.end(String(err));
          }
          return;
        }

        if (req.method === "POST") {
          try {
            const bin = await readRawBody(req, 20 * 1024 * 1024);
            if (bin.length === 0) {
              res.writeHead(400, {
                ...noCacheHeaders,
                "Content-Type": "application/json; charset=utf-8",
              });
              res.end(JSON.stringify({ ok: false, error: "empty font file" }));
              return;
            }
            const fileName = parsedUrl.searchParams.get("name") || "custom-font.ttf";
            const mime = inferFontMime(fileName);
            const tmp = `${fontFile}.tmp`;
            fs.writeFileSync(tmp, bin);
            fs.renameSync(tmp, fontFile);
            fontMeta = { fileName, mime };
            fs.writeFileSync(fontMetaFile, JSON.stringify(fontMeta), "utf-8");

            const url = `/api/font?v=${Date.now()}`;
            res.writeHead(200, {
              ...noCacheHeaders,
              "Content-Type": "application/json; charset=utf-8",
            });
            res.end(JSON.stringify({ ok: true, url, fileName }));
          } catch (err) {
            res.writeHead(400, {
              ...noCacheHeaders,
              "Content-Type": "application/json; charset=utf-8",
            });
            res.end(JSON.stringify({ ok: false, error: String(err) }));
          }
          return;
        }
      }

      if (pathname === "/api/state") {
        if (req.method === "GET") {
          const out =
            latestState !== null
              ? { ...latestState, configRevision, sessionRevision }
              : null;
          res.writeHead(200, {
            ...noCacheHeaders,
            "Content-Type": "application/json; charset=utf-8",
          });
          res.end(
            JSON.stringify({
              initialized: out !== null,
              state: out,
              clients: sseClients.size,
            }),
          );
          return;
        }

        if (req.method === "POST") {
          try {
            const body = await readJsonBody(req);
            if (body.state && typeof body.state === "object") {
              configRevision += 1;
              sessionRevision += 1;
              const saved = normalizeLatestState(
                body.state as Record<string, unknown>,
              );
              broadcastSse({
                type: "STATE_SYNC",
                senderId: typeof body.senderId === "string" ? body.senderId : "server",
                state: saved,
                clients: sseClients.size,
              });
              res.writeHead(200, {
                ...noCacheHeaders,
                "Content-Type": "application/json; charset=utf-8",
              });
              res.end(
                JSON.stringify({ ok: true, state: saved, clients: sseClients.size }),
              );
              return;
            }
            res.writeHead(200, {
              ...noCacheHeaders,
              "Content-Type": "application/json; charset=utf-8",
            });
            res.end(
              JSON.stringify({ ok: true, state: latestState, clients: sseClients.size }),
            );
          } catch (err) {
            res.writeHead(400, {
              ...noCacheHeaders,
              "Content-Type": "application/json; charset=utf-8",
            });
            res.end(JSON.stringify({ ok: false, error: String(err) }));
          }
          return;
        }
      }

      if (pathname === "/api/config" && req.method === "POST") {
        try {
          const body = await readJsonBody(req);
          const baseRev =
            typeof body.baseConfigRevision === "number" ? body.baseConfigRevision : 0;
          if (latestState !== null && (baseRev === 0 || baseRev !== configRevision)) {
            res.writeHead(409, {
              ...noCacheHeaders,
              "Content-Type": "application/json; charset=utf-8",
            });
            res.end(
              JSON.stringify({
                ok: false,
                conflict: true,
                state: { ...latestState, configRevision, sessionRevision },
                clients: sseClients.size,
              }),
            );
            return;
          }
          const cfg = (body.config ?? {}) as Record<string, unknown>;
          configRevision += 1;
          const saved = normalizeLatestState({
            tiles: cfg.tiles ?? latestState?.tiles ?? [],
            giftRules: cfg.giftRules ?? latestState?.giftRules ?? [],
            appearance: cfg.appearance ?? latestState?.appearance ?? {},
          });
          broadcastSse({
            type: "STATE_SYNC",
            senderId: typeof body.senderId === "string" ? body.senderId : "server",
            state: saved,
            clients: sseClients.size,
          });
          res.writeHead(200, {
            ...noCacheHeaders,
            "Content-Type": "application/json; charset=utf-8",
          });
          res.end(JSON.stringify({ ok: true, state: saved, clients: sseClients.size }));
        } catch (err) {
          res.writeHead(400, {
            ...noCacheHeaders,
            "Content-Type": "application/json; charset=utf-8",
          });
          res.end(JSON.stringify({ ok: false, error: String(err) }));
        }
        return;
      }

      if (pathname === "/api/session" && req.method === "POST") {
        try {
          const body = await readJsonBody(req);
          const baseRev =
            typeof body.baseSessionRevision === "number" ? body.baseSessionRevision : 0;
          if (latestState !== null && (baseRev === 0 || baseRev !== sessionRevision)) {
            res.writeHead(409, {
              ...noCacheHeaders,
              "Content-Type": "application/json; charset=utf-8",
            });
            res.end(
              JSON.stringify({
                ok: false,
                conflict: true,
                state: { ...latestState, configRevision, sessionRevision },
                clients: sseClients.size,
              }),
            );
            return;
          }
          const sess = (body.session ?? {}) as Record<string, unknown>;
          sessionRevision += 1;
          const saved = normalizeLatestState({
            players: sess.players ?? latestState?.players ?? [],
            selectedPlayerId: sess.selectedPlayerId ?? latestState?.selectedPlayerId ?? null,
            logs: sess.logs ?? latestState?.logs ?? [],
            lastRoll: sess.lastRoll ?? latestState?.lastRoll ?? null,
          });
          broadcastSse({
            type: "STATE_SYNC",
            senderId: typeof body.senderId === "string" ? body.senderId : "server",
            state: saved,
            clients: sseClients.size,
          });
          res.writeHead(200, {
            ...noCacheHeaders,
            "Content-Type": "application/json; charset=utf-8",
          });
          res.end(JSON.stringify({ ok: true, state: saved, clients: sseClients.size }));
        } catch (err) {
          res.writeHead(400, {
            ...noCacheHeaders,
            "Content-Type": "application/json; charset=utf-8",
          });
          res.end(JSON.stringify({ ok: false, error: String(err) }));
        }
        return;
      }

      if (pathname === "/api/roll" && req.method === "POST") {
        try {
          const body = await readJsonBody(req);
          const baseRev =
            typeof body.baseSessionRevision === "number" ? body.baseSessionRevision : 0;
          if (latestState !== null && (baseRev === 0 || baseRev !== sessionRevision)) {
            res.writeHead(409, {
              ...noCacheHeaders,
              "Content-Type": "application/json; charset=utf-8",
            });
            res.end(
              JSON.stringify({
                ok: false,
                conflict: true,
                state: { ...latestState, configRevision, sessionRevision },
                clients: sseClients.size,
              }),
            );
            return;
          }
          let saved = latestState;
          const sessPatch =
            (body.session as Record<string, unknown> | undefined) ??
            (body.state as Record<string, unknown> | undefined);
          if (sessPatch && typeof sessPatch === "object") {
            sessionRevision += 1;
            saved = normalizeLatestState({
              players: sessPatch.players ?? latestState?.players ?? [],
              selectedPlayerId:
                sessPatch.selectedPlayerId ?? latestState?.selectedPlayerId ?? null,
              logs: sessPatch.logs ?? latestState?.logs ?? [],
              lastRoll: sessPatch.lastRoll ?? latestState?.lastRoll ?? null,
            });
          }
          broadcastSse({
            type: "ROLL_TRIGGER",
            senderId: typeof body.senderId === "string" ? body.senderId : "server",
            state: saved,
            rollEvent: body.rollEvent,
            clients: sseClients.size,
          });
          res.writeHead(200, {
            ...noCacheHeaders,
            "Content-Type": "application/json; charset=utf-8",
          });
          res.end(JSON.stringify({ ok: true, state: saved, clients: sseClients.size }));
        } catch (err) {
          res.writeHead(400, {
            ...noCacheHeaders,
            "Content-Type": "application/json; charset=utf-8",
          });
          res.end(JSON.stringify({ ok: false, error: String(err) }));
        }
        return;
      }

      if (pathname === "/api/events" && req.method === "GET") {
        res.writeHead(200, {
          ...noCacheHeaders,
          "Content-Type": "text/event-stream; charset=utf-8",
          Connection: "keep-alive",
        });
        res.write(": connected\n\n");

        sseClients.add(res);
        if (latestState !== null) {
          res.write(
            `event: sync\ndata: ${JSON.stringify({
              type: "STATE_SYNC",
              senderId: "server-init",
              state: latestState,
              clients: sseClients.size,
            })}\n\n`,
          );
        }
        broadcastClientsCount();

        const heartbeat = setInterval(() => {
          try {
            res.write(": ping\n\n");
          } catch {
            clearInterval(heartbeat);
            sseClients.delete(res);
          }
        }, 15000);

        req.on("close", () => {
          clearInterval(heartbeat);
          sseClients.delete(res);
          broadcastClientsCount();
        });
        return;
      }

      if (pathname === "/" || pathname === "/index.html") {
        res.setHeader("Cache-Control", "no-store, no-cache, must-revalidate");
      }

      next();
    });
  };

  return {
    name: "srelm-monopoly-sync-server",
    configureServer(server) {
      attachRoutes(server.middlewares);
    },
    configurePreviewServer(server) {
      attachRoutes(server.middlewares);
    },
  };
}

export default defineConfig({
  plugins: [react(), monopolySyncPlugin()],
  server: {
    port: 5173,
    strictPort: true,
    headers: {
      "Cache-Control": "no-store",
    },
  },
});
