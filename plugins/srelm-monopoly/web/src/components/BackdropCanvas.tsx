import { useEffect, useRef } from "react";
import type { BackdropPreset } from "../types/monopoly";

interface BackdropCanvasProps {
  preset: BackdropPreset;
  transparent?: boolean;
}

/**
 * 直播间背景模拟画布：
 * - vtuber：柔和动漫二次元直播间氛围光
 * - game：高饱和度多彩动作游戏画面模拟（用于测试半透明叠加时的文字可读性）
 * - dark：深邃夜空游戏背景
 * - checker：透明棋盘格
 */
export function BackdropCanvas({ preset, transparent = false }: BackdropCanvasProps) {
  const canvasRef = useRef<HTMLCanvasElement | null>(null);

  useEffect(() => {
    const canvas = canvasRef.current;
    if (!canvas || transparent) return;

    const ctx = canvas.getContext("2d");
    if (!ctx) return;

    let rafId = 0;
    const startTime = performance.now();

    const resize = () => {
      const rect = canvas.getBoundingClientRect();
      const dpr = Math.min(window.devicePixelRatio || 1, 1.5);
      canvas.width = Math.max(1, Math.floor(rect.width * dpr));
      canvas.height = Math.max(1, Math.floor(rect.height * dpr));
    };
    resize();
    const ro = new ResizeObserver(resize);
    ro.observe(canvas);

    const draw = (now: number) => {
      const t = (now - startTime) * 0.0004;
      const w = canvas.width;
      const h = canvas.height;

      if (preset === "checker") {
        const size = 24;
        for (let y = 0; y < h; y += size) {
          for (let x = 0; x < w; x += size) {
            const odd = (Math.floor(x / size) + Math.floor(y / size)) % 2 === 0;
            ctx.fillStyle = odd ? "#eef2f6" : "#cfd8e3";
            ctx.fillRect(x, y, size, size);
          }
        }
        return;
      }

      if (preset === "game") {
        // 高对比/高饱和度直播游戏画面模拟，检验半透明卡片上的字迹清晰度
        const g = ctx.createLinearGradient(0, 0, w, h);
        g.addColorStop(0, "#102a43");
        g.addColorStop(0.45, "#2b1954");
        g.addColorStop(1, "#0f3d3e");
        ctx.fillStyle = g;
        ctx.fillRect(0, 0, w, h);

        const patches = [
          { x: 0.2, y: 0.25, r: 0.34, c: "rgba(255, 195, 0, 0.42)" },
          { x: 0.78, y: 0.3, r: 0.35, c: "rgba(0, 229, 255, 0.38)" },
          { x: 0.45, y: 0.78, r: 0.38, c: "rgba(255, 64, 129, 0.4)" },
        ];
        patches.forEach((p, idx) => {
          const cx = w * (p.x + Math.sin(t + idx) * 0.06);
          const cy = h * (p.y + Math.cos(t * 1.1 + idx) * 0.06);
          const rad = Math.max(w, h) * p.r;
          const grad = ctx.createRadialGradient(cx, cy, 0, cx, cy, rad);
          grad.addColorStop(0, p.c);
          grad.addColorStop(1, "rgba(0,0,0,0)");
          ctx.fillStyle = grad;
          ctx.fillRect(0, 0, w, h);
        });

        // 模拟游戏 HUD 亮暗斜纹
        ctx.strokeStyle = "rgba(255, 255, 255, 0.14)";
        ctx.lineWidth = 2;
        for (let i = -h; i < w + h; i += 64) {
          ctx.beginPath();
          ctx.moveTo(i, 0);
          ctx.lineTo(i - h * 0.45, h);
          ctx.stroke();
        }
        rafId = requestAnimationFrame(draw);
        return;
      }

      const bg = ctx.createLinearGradient(0, 0, w, h);
      if (preset === "vtuber") {
        bg.addColorStop(0, "#fdf2f8");
        bg.addColorStop(0.5, "#eef6ff");
        bg.addColorStop(1, "#f3e8ff");
      } else {
        bg.addColorStop(0, "#0b1120");
        bg.addColorStop(0.5, "#191432");
        bg.addColorStop(1, "#0f1e2e");
      }
      ctx.fillStyle = bg;
      ctx.fillRect(0, 0, w, h);

      const blobs =
        preset === "dark"
          ? [
              { x: 0.25, y: 0.3, r: 0.36, c: "rgba(245, 158, 11, 0.25)" },
              { x: 0.72, y: 0.28, r: 0.38, c: "rgba(99, 102, 241, 0.3)" },
              { x: 0.52, y: 0.78, r: 0.42, c: "rgba(20, 184, 166, 0.22)" },
            ]
          : [
              { x: 0.22, y: 0.28, r: 0.38, c: "rgba(244, 114, 182, 0.28)" },
              { x: 0.76, y: 0.25, r: 0.35, c: "rgba(96, 165, 250, 0.3)" },
              { x: 0.5, y: 0.76, r: 0.42, c: "rgba(192, 132, 252, 0.26)" },
            ];

      blobs.forEach((b, idx) => {
        const cx = w * (b.x + Math.sin(t * (1 + idx * 0.25) + idx) * 0.06);
        const cy = h * (b.y + Math.cos(t * (0.9 + idx * 0.2) + idx) * 0.06);
        const rad = Math.max(w, h) * b.r;
        const grad = ctx.createRadialGradient(cx, cy, 0, cx, cy, rad);
        grad.addColorStop(0, b.c);
        grad.addColorStop(1, "rgba(255,255,255,0)");
        ctx.fillStyle = grad;
        ctx.fillRect(0, 0, w, h);
      });

      rafId = requestAnimationFrame(draw);
    };

    if (preset === "checker") {
      draw(startTime);
    } else {
      rafId = requestAnimationFrame(draw);
    }

    return () => {
      cancelAnimationFrame(rafId);
      ro.disconnect();
    };
  }, [preset, transparent]);

  if (transparent) return null;

  return (
    <canvas
      ref={canvasRef}
      aria-hidden="true"
      style={{
        position: "absolute",
        inset: 0,
        width: "100%",
        height: "100%",
        pointerEvents: "none",
        zIndex: 0,
      }}
    />
  );
}
