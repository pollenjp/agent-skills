// 「素の書き出し」と「アニメーションの変更後のコマ」を 1 枚に並べる。
//
// **これが無いと崩れに気づけない。** アニメーションだけを見ていると、丸が
// 四角になっていても、始点が消えていても、区画の文字が中央に固まっていても
// 「そういうものか」で通ってしまう。並べた瞬間に全部見える。
//
// 出力は 1 枚の PNG。エージェントはこれを開いて見比べる。

import { execFileSync } from "node:child_process";
import { mkdtempSync, rmSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";

const PANEL_W = 460;
const PANEL_H = 620;

/**
 * @param nativeSvg 素の書き出し (SVG 文字列)。null なら片側だけ
 * @param frameSvg  アニメーションの 1 コマ (SVG 文字列)
 * @param outPath   書き出す PNG
 */
export function writeSideBySide(nativeSvg, frameSvg, outPath) {
  const dir = mkdtempSync(join(tmpdir(), "sbs-"));
  try {
    const toPng = (svg, name) => {
      const svgPath = join(dir, `${name}.svg`);
      const pngPath = join(dir, `${name}.png`);
      writeFileSync(svgPath, svg);
      execFileSync("rsvg-convert", ["-f", "png", "-o", pngPath, svgPath]);
      return pngPath;
    };
    const fit = (i) =>
      `[${i}:v]scale=${PANEL_W}:${PANEL_H}:force_original_aspect_ratio=decrease,` +
      `pad=${PANEL_W + 12}:${PANEL_H + 12}:6:6:white`;

    if (!nativeSvg) {
      execFileSync("ffmpeg", ["-y", "-loglevel", "error", "-i", toPng(frameSvg, "anim"),
        "-vf", fit(0).replace("[0:v]", ""), outPath]);
      return;
    }
    execFileSync("ffmpeg", [
      "-y", "-loglevel", "error",
      "-i", toPng(nativeSvg, "native"),
      "-i", toPng(frameSvg, "anim"),
      "-filter_complex", `${fit(0)}[a];${fit(1)}[b];[a][b]hstack`,
      outPath,
    ]);
  } finally {
    rmSync(dir, { recursive: true, force: true });
  }
}
