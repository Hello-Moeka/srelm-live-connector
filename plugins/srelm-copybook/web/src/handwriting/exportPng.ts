import type { CopybookChar, HistoryWork } from "../types";
import { renderInkStrokes } from "./brush";

export function exportWorkToPNGDataURL(
  work: {
    uname: string;
    sourceLabel: string;
    completedAt?: string;
    chars: CopybookChar[];
    doneCount?: number;
    targetCount?: number;
  },
  fontCSS: string,
): string {
  const cols = 10;
  const cellSize = 96;
  const gap = 12;
  const padX = 56;
  const headerH = 148;
  const footerH = 92;

  const totalChars = work.chars.length;
  const rows = Math.max(1, Math.ceil(totalChars / cols));
  const width = padX * 2 + cols * cellSize + (cols - 1) * gap;
  const height = headerH + rows * (cellSize + gap) + footerH;

  const canvas = document.createElement("canvas");
  canvas.width = width;
  canvas.height = height;
  const ctx = canvas.getContext("2d");
  if (!ctx) return "";

  // Xuan paper warm gradient background
  const grad = ctx.createLinearGradient(0, 0, width, height);
  grad.addColorStop(0, "#fbf7ee");
  grad.addColorStop(0.5, "#f7f0e0");
  grad.addColorStop(1, "#f2e8d2");
  ctx.fillStyle = grad;
  ctx.fillRect(0, 0, width, height);

  // Subtle decorative border
  ctx.strokeStyle = "#c9b38c";
  ctx.lineWidth = 3;
  ctx.strokeRect(20, 20, width - 40, height - 40);
  ctx.strokeStyle = "rgba(180, 140, 86, 0.35)";
  ctx.lineWidth = 1;
  ctx.strokeRect(28, 28, width - 56, height - 56);

  // Header
  ctx.fillStyle = "#2b2118";
  ctx.font = `700 32px ${fontCSS}`;
  ctx.textAlign = "left";
  ctx.textBaseline = "top";
  ctx.fillText(`@${work.uname} 的直播定制字帖`, padX, 46);

  const writableTotal = work.chars.filter((c) => c.writable).length;
  const doneCnt = work.doneCount ?? work.chars.filter((c) => c.status === "done").length;
  ctx.fillStyle = "#786652";
  ctx.font = `500 18px "Microsoft YaHei", sans-serif`;
  ctx.fillText(
    `触发来源：${work.sourceLabel}    ·    手写完成：${doneCnt} / ${writableTotal} 字`,
    padX,
    94,
  );

  // Divider
  ctx.strokeStyle = "#d9c7a6";
  ctx.lineWidth = 1.5;
  ctx.beginPath();
  ctx.moveTo(padX, 128);
  ctx.lineTo(width - padX, 128);
  ctx.stroke();

  // Cells
  for (let i = 0; i < totalChars; i++) {
    const ch = work.chars[i];
    const r = Math.floor(i / cols);
    const c = i % cols;
    const x = padX + c * (cellSize + gap);
    const y = headerH + r * (cellSize + gap);

    if (!ch.writable) {
      // Punctuation cell: centered aesthetic display without grid box
      ctx.fillStyle = "#5c4d3c";
      ctx.font = `600 44px ${fontCSS}`;
      ctx.textAlign = "center";
      ctx.textBaseline = "middle";
      ctx.fillText(ch.char, x + cellSize / 2, y + cellSize / 2 + 2);
      continue;
    }

    // Tianzige box
    ctx.fillStyle = "rgba(255,255,255,0.55)";
    ctx.fillRect(x, y, cellSize, cellSize);
    ctx.strokeStyle = "#c88a78";
    ctx.lineWidth = 1.4;
    ctx.strokeRect(x, y, cellSize, cellSize);

    ctx.save();
    ctx.strokeStyle = "rgba(200, 138, 120, 0.42)";
    ctx.lineWidth = 1;
    ctx.setLineDash([4, 4]);
    ctx.beginPath();
    ctx.moveTo(x + cellSize / 2, y);
    ctx.lineTo(x + cellSize / 2, y + cellSize);
    ctx.moveTo(x, y + cellSize / 2);
    ctx.lineTo(x + cellSize, y + cellSize / 2);
    ctx.stroke();
    ctx.restore();

    // Faint template guide
    ctx.fillStyle = ch.status === "skipped" ? "rgba(180, 80, 60, 0.25)" : "rgba(120, 102, 82, 0.14)";
    ctx.font = `500 ${Math.round(cellSize * 0.68)}px ${fontCSS}`;
    ctx.textAlign = "center";
    ctx.textBaseline = "middle";
    ctx.fillText(ch.char, x + cellSize / 2, y + cellSize / 2 + 2);

    // Handwritten strokes
    if (ch.inkStrokes && ch.inkStrokes.length > 0) {
      ctx.save();
      ctx.translate(x, y);
      renderInkStrokes(ctx, ch.inkStrokes, cellSize, "#1b1917");
      ctx.restore();
    } else if (ch.status === "skipped") {
      ctx.fillStyle = "rgba(185, 62, 48, 0.65)";
      ctx.font = `600 13px "Microsoft YaHei", sans-serif`;
      ctx.textAlign = "right";
      ctx.textBaseline = "bottom";
      ctx.fillText("跳过", x + cellSize - 5, y + cellSize - 4);
    }
  }

  // Footer & seal
  const footerY = height - 62;
  ctx.fillStyle = "#8a7863";
  ctx.font = `400 15px "Microsoft YaHei", sans-serif`;
  ctx.textAlign = "left";
  ctx.textBaseline = "middle";
  const timeText = work.completedAt ? new Date(work.completedAt).toLocaleString("zh-CN") : new Date().toLocaleString("zh-CN");
  ctx.fillText(`Srelm 鼠标写字帖  ·  生成于 ${timeText}`, padX, footerY);

  // Red seal stamp
  const sealX = width - padX - 44;
  const sealY = footerY - 22;
  ctx.fillStyle = "#b83227";
  ctx.fillRect(sealX, sealY, 44, 44);
  ctx.strokeStyle = "#f9f1e2";
  ctx.lineWidth = 1.5;
  ctx.strokeRect(sealX + 3, sealY + 3, 38, 38);
  ctx.fillStyle = "#fdf6e9";
  ctx.font = `700 14px ${fontCSS}`;
  ctx.textAlign = "center";
  ctx.textBaseline = "middle";
  ctx.fillText("手书", sealX + 22, sealY + 15);
  ctx.fillText("墨宝", sealX + 22, sealY + 31);

  return canvas.toDataURL("image/png");
}

export function buildExportFileName(work: Pick<HistoryWork, "uname">): string {
  const safeName = (work.uname || "观众").replace(/[\\/:*?"<>|\s]+/g, "_");
  const ts = new Date().toISOString().slice(0, 10);
  return `写字帖_${safeName}_${ts}.png`;
}
