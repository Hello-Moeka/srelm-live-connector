import fs from "node:fs";
import path from "node:path";
import os from "node:os";
import { spawn } from "node:child_process";

function parseArgs(argv) {
  const opts = {
    cases: [],
    outDir: path.join(os.tmpdir(), `srelm-web-cdp-${Date.now()}`),
  };
  for (let i = 0; i < argv.length; i += 1) {
    const a = argv[i];
    if (a === "--case" && argv[i + 1]) {
      const parts = argv[++i].split("|");
      if (parts.length < 3) {
        throw new Error(`--case 格式必须为 "标签|宽x高|URL": ${argv[i]}`);
      }
      const [label, sizeStr, ...urlParts] = parts;
      const [wStr, hStr] = sizeStr.toLowerCase().split("x");
      opts.cases.push({
        label,
        w: Number(wStr) || 840,
        h: Number(hStr) || 380,
        url: urlParts.join("|"),
      });
    } else if (a === "--out-dir" && argv[i + 1]) {
      opts.outDir = argv[++i];
    }
  }
  return opts;
}

function findBrowserExecutable() {
  const candidates = [
    "C:\\Program Files (x86)\\Microsoft\\Edge\\Application\\msedge.exe",
    "C:\\Program Files\\Microsoft\\Edge\\Application\\msedge.exe",
    "C:\\Program Files\\Google\\Chrome\\Application\\chrome.exe",
    "C:\\Program Files (x86)\\Google\\Chrome\\Application\\chrome.exe",
  ];
  for (const p of candidates) {
    if (fs.existsSync(p)) return p;
  }
  throw new Error("未找到本机 msedge.exe 或 chrome.exe");
}

class CDPClient {
  constructor(wsUrl) {
    this.ws = new WebSocket(wsUrl);
    this.nextId = 1;
    this.pending = new Map();
    this.events = new Map();
  }

  async connect() {
    await new Promise((resolve, reject) => {
      this.ws.addEventListener("open", resolve, { once: true });
      this.ws.addEventListener("error", reject, { once: true });
    });
    this.ws.addEventListener("message", (ev) => {
      const msg = JSON.parse(String(ev.data));
      if (msg.id) {
        const entry = this.pending.get(msg.id);
        if (entry) {
          this.pending.delete(msg.id);
          if (msg.error) entry.reject(new Error(msg.error.message || JSON.stringify(msg.error)));
          else entry.resolve(msg.result || {});
        }
      } else if (msg.method) {
        const list = this.events.get(msg.method);
        if (list) {
          for (const fn of list) fn(msg.params || {});
        }
      }
    });
  }

  on(method, fn) {
    if (!this.events.has(method)) this.events.set(method, []);
    this.events.get(method).push(fn);
  }

  send(method, params = {}, sessionId = undefined) {
    const id = this.nextId++;
    const payload = { id, method, params };
    if (sessionId) payload.sessionId = sessionId;
    return new Promise((resolve, reject) => {
      this.pending.set(id, { resolve, reject });
      this.ws.send(JSON.stringify(payload));
    });
  }

  close() {
    try {
      this.ws.close();
    } catch {}
  }
}

async function launchBrowserWithCDP() {
  const exe = findBrowserExecutable();
  const profileDir = fs.mkdtempSync(path.join(os.tmpdir(), "srelm-base-cdp-"));
  const proc = spawn(
    exe,
    [
      "--headless=new",
      "--disable-gpu",
      "--no-first-run",
      "--no-default-browser-check",
      "--remote-debugging-port=0",
      `--user-data-dir=${profileDir}`,
      "about:blank",
    ],
    { stdio: ["ignore", "ignore", "pipe"] },
  );

  const wsUrl = await new Promise((resolve, reject) => {
    const timer = setTimeout(() => reject(new Error("等待 CDP DevTools 端口超时")), 15000);
    let buf = "";
    proc.stderr.on("data", (chunk) => {
      buf += chunk.toString("utf8");
      const m = buf.match(/DevTools listening on (ws:\/\/[^\s]+)/);
      if (m) {
        clearTimeout(timer);
        resolve(m[1]);
      }
    });
    proc.once("exit", (code) => {
      clearTimeout(timer);
      reject(new Error(`浏览器提前退出，code=${code}`));
    });
  });

  return {
    wsUrl,
    cleanup: async () => {
      try {
        proc.kill();
      } catch {}
      await new Promise((r) => setTimeout(r, 300));
      try {
        fs.rmSync(profileDir, { recursive: true, force: true });
      } catch {}
    },
  };
}

async function buildOverviewGrid(cdp, sessionId, shots, outPath) {
  const items = shots.map((s) => ({
    label: s.label,
    src: "data:image/png;base64," + fs.readFileSync(s.file).toString("base64"),
  }));
  await cdp.send("Emulation.setDeviceMetricsOverride", {
    width: 1400,
    height: 900,
    deviceScaleFactor: 1,
    mobile: false,
  }, sessionId);
  await cdp.send("Page.navigate", { url: "about:blank" }, sessionId);
  const dataUrl = await cdp.send(
    "Runtime.evaluate",
    {
      awaitPromise: true,
      returnByValue: true,
      expression: `(async () => {
        const items = ${JSON.stringify(items)};
        const loaded = await Promise.all(items.map(it => new Promise((res, rej) => {
          const img = new Image();
          img.onload = () => res({ label: it.label, img });
          img.onerror = rej;
          img.src = it.src;
        })));
        const cols = 2;
        const pad = 20;
        const titleH = 28;
        const cellW = 680;
        const scaled = loaded.map(({ label, img }) => {
          const scale = Math.min(1, (cellW - 16) / img.width);
          const w = Math.round(img.width * scale);
          const h = Math.round(img.height * scale);
          return { label, img, w, h };
        });
        const rows = [];
        for (let i = 0; i < scaled.length; i += cols) rows.push(scaled.slice(i, i + cols));
        const rowHeights = rows.map(r => Math.max(...r.map(x => x.h)) + titleH + pad);
        const totalW = cols * cellW + pad * 2;
        const totalH = rowHeights.reduce((a, b) => a + b, pad);
        const c = document.createElement("canvas");
        c.width = totalW;
        c.height = totalH;
        const ctx = c.getContext("2d");
        ctx.fillStyle = "#18181b";
        ctx.fillRect(0, 0, totalW, totalH);
        let y = pad;
        for (let r = 0; r < rows.length; r++) {
          for (let col = 0; col < rows[r].length; col++) {
            const it = rows[r][col];
            const x = pad + col * cellW;
            ctx.fillStyle = "#f4f4f5";
            ctx.font = "bold 14px sans-serif";
            ctx.fillText(it.label, x + 8, y + 18);
            ctx.drawImage(it.img, x + 8, y + titleH, it.w, it.h);
          }
          y += rowHeights[r];
        }
        return c.toDataURL("image/png");
      })()`,
    },
    sessionId,
  );
  const b64 = String(dataUrl.result.value).replace(/^data:image\/png;base64,/, "");
  fs.writeFileSync(outPath, Buffer.from(b64, "base64"));
}

async function main() {
  const t0 = Date.now();
  const opts = parseArgs(process.argv.slice(2));
  if (opts.cases.length === 0) {
    throw new Error('请至少传入一个 --case "标签|宽x高|URL"');
  }
  fs.mkdirSync(opts.outDir, { recursive: true });

  let browser = null;
  let cdp = null;
  const consoleErrors = [];
  const networkFailures = [];
  const shots = [];

  try {
    browser = await launchBrowserWithCDP();
    cdp = new CDPClient(browser.wsUrl);
    await cdp.connect();

    const { targetId } = await cdp.send("Target.createTarget", { url: "about:blank" });
    const { sessionId } = await cdp.send("Target.attachToTarget", { targetId, flatten: true });
    await cdp.send("Page.enable", {}, sessionId);
    await cdp.send("Runtime.enable", {}, sessionId);
    await cdp.send("Network.enable", {}, sessionId);

    cdp.on("Runtime.exceptionThrown", (p) => {
      consoleErrors.push(p.exceptionDetails?.text || "Runtime exception");
    });
    cdp.on("Runtime.consoleAPICalled", (p) => {
      if (p.type === "error") {
        consoleErrors.push((p.args || []).map((a) => a.value ?? a.description).join(" "));
      }
    });
    cdp.on("Network.responseReceived", (p) => {
      if (p.response && p.response.status >= 400 && !p.response.url.endsWith("/favicon.ico")) {
        networkFailures.push(`${p.response.status} ${p.response.url}`);
      }
    });

    for (let i = 0; i < opts.cases.length; i += 1) {
      const c = opts.cases[i];
      await cdp.send("Emulation.setDeviceMetricsOverride", {
        width: c.w,
        height: c.h,
        deviceScaleFactor: 1,
        mobile: false,
      }, sessionId);
      await cdp.send("Page.navigate", { url: c.url }, sessionId);
      await new Promise((r) => setTimeout(r, 800));
      const overflow = await cdp.send(
        "Runtime.evaluate",
        {
          returnByValue: true,
          expression: `(() => {
            const de = document.documentElement;
            return { sw: de.scrollWidth, cw: de.clientWidth, sh: de.scrollHeight, ch: de.clientHeight };
          })()`,
        },
        sessionId,
      );
      const ov = overflow.result.value;
      if (ov.sw > ov.cw + 2 || ov.sh > ov.ch + 2) {
        throw new Error(`${c.label} 发生页面溢出: scroll=${ov.sw}x${ov.sh}, client=${ov.cw}x${ov.ch}`);
      }
      const shot = await cdp.send("Page.captureScreenshot", { format: "png" }, sessionId);
      const file = path.join(opts.outDir, `case-${i + 1}.png`);
      fs.writeFileSync(file, Buffer.from(shot.data, "base64"));
      shots.push({ label: c.label, file });
    }

    if (consoleErrors.length > 0) {
      throw new Error(`检测到控制台错误: ${consoleErrors.join(" | ")}`);
    }
    if (networkFailures.length > 0) {
      throw new Error(`检测到 HTTP >=400 请求失败: ${networkFailures.join(" | ")}`);
    }

    const overviewPath = path.join(opts.outDir, "overview.png");
    await buildOverviewGrid(cdp, sessionId, shots, overviewPath);

    console.log(
      JSON.stringify({
        ok: true,
        elapsedMs: Date.now() - t0,
        consoleErrors: 0,
        networkFailures: 0,
        overviewPath,
        shots: shots.map((s) => s.file),
      }),
    );
  } finally {
    if (cdp) cdp.close();
    if (browser) await browser.cleanup();
  }
}

main().catch((err) => {
  console.error(err);
  process.exit(1);
});
