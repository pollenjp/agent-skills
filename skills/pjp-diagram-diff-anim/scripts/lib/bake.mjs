// HTML と同じ buildFrameSVG を使ってコマを起こし、GIF にする。
//
// ブラウザのスクリーンショットを撮る手もあるが、コマ数ぶん chromium を
// 起動することになる。ここでは同じ SVG を rsvg-convert でラスタライズする。
// 速いうえに、HTML で見えている絵と原理的に同じものが焼ける。

import { execFileSync } from "node:child_process";
import { mkdtempSync, mkdirSync, writeFileSync, rmSync } from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { buildFrameSVG } from "./frame.mjs";

const FPS = 20;
const TRANSITION_FRAMES = 50;
const HOLD_START_FRAMES = 8;
const HOLD_END_FRAMES = 18;

/** GIF に焼く t の並び。前後で少し止めないと、変化が始まる前に一周してしまう。 */
export function timeline() {
  const ts = [];
  for (let i = 0; i < HOLD_START_FRAMES; i++) ts.push(0);
  for (let i = 0; i < TRANSITION_FRAMES; i++) ts.push(i / (TRANSITION_FRAMES - 1));
  for (let i = 0; i < HOLD_END_FRAMES; i++) ts.push(1);
  return ts;
}

function svgToPng(svg, pngPath, workDir, stem) {
  const svgPath = join(workDir, `${stem}.svg`);
  writeFileSync(svgPath, svg);
  execFileSync("rsvg-convert", ["-f", "png", "-o", pngPath, svgPath]);
}

export function bakeGif(model, outPath) {
  const dir = mkdtempSync(join(tmpdir(), "diagram-anim-"));
  try {
    timeline().forEach((t, i) => {
      const stem = `f${String(i).padStart(4, "0")}`;
      svgToPng(buildFrameSVG(model, t), join(dir, `${stem}.png`), dir, stem);
    });
    execFileSync("ffmpeg", [
      "-y",
      "-loglevel",
      "error",
      "-framerate",
      String(FPS),
      "-i",
      join(dir, "f%04d.png"),
      "-filter_complex",
      "[0:v] split [a][b];[a] palettegen=stats_mode=full [p];[b][p] paletteuse=dither=none",
      "-loop",
      "0",
      outPath,
    ]);
  } finally {
    rmSync(dir, { recursive: true, force: true });
  }
}

/** 目視確認用のコマ。図の崩れは動画より静止画のほうが気付きやすい。 */
export function bakeStills(model, outDir, ts = [0, 0.35, 0.62, 1]) {
  mkdirSync(outDir, { recursive: true });
  const dir = mkdtempSync(join(tmpdir(), "diagram-still-"));
  try {
    for (const t of ts) {
      const stem = `t${String(Math.round(t * 100)).padStart(3, "0")}`;
      svgToPng(buildFrameSVG(model, t), join(outDir, `${stem}.png`), dir, stem);
    }
  } finally {
    rmSync(dir, { recursive: true, force: true });
  }
}
