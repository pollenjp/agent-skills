// 各記述形式の「素の書き出し」を作る。
//
// 今回のアニメーションと並べて比べるためだけのもので、抽出には使わない。
// PR に普段どおり 2 枚貼ったとき何が見えるか、を再現する。
//
// drawio 本体だけはこのプロジェクトの flake に入れていない (Electron で閉包が
// 大きく、抽出には要らないため)。pjp-drawio skill が抱えているものを借りる。
// 無ければ null を返し、呼び出し側はその欄を空けて先へ進む。

import { execFileSync } from "node:child_process";
import { existsSync, mkdtempSync, readFileSync, realpathSync, rmSync, writeFileSync } from "node:fs";
import { homedir, tmpdir } from "node:os";
import { dirname, join, resolve } from "node:path";
import { fileURLToPath } from "node:url";

/**
 * pjp-drawio の drawio-export.sh を探す。
 * pjp-drawio は公開の agent-skills (pollenjp/agent-skills) にあり、dotfiles は scripts/ を写さずに clone の正本を指して配る。
 * 同一クローン内の隣スキル (agent-skills の Claude Code plugin は skill の名前から pjp- を外して置くので、drawio/ も見る) →
 * agent-skills-dir の state ファイル → ghq の既定の agent-skills の clone →
 * レガシー ~/.claude/skills/ (dotfiles が store から配っていた頃の写し。setup を流し直すまで残る) の順に調べる。
 */
export function findDrawioExport({
  here = dirname(realpathSync(fileURLToPath(import.meta.url))),
  home = homedir(),
  exists = existsSync,
  readFile = (p) => readFileSync(p, "utf8"),
} = {}) {
  const rel = "skills/pjp-drawio/scripts/drawio-export.sh";
  const candidates = [
    resolve(here, "../../../pjp-drawio/scripts/drawio-export.sh"),
    resolve(here, "../../../drawio/scripts/drawio-export.sh"),
  ];
  const sf = join(home, ".local/state/dotfiles/agent-skills-dir");
  if (exists(sf)) {
    try {
      const first = readFile(sf).split(/\r?\n/, 1)[0].trim();
      if (first) candidates.push(join(first, rel));
    } catch {
      // 読めない state ファイルは無視して次を探す
    }
  }
  candidates.push(
    join(home, "ghq/github.com/pollenjp/agent-skills", rel),
    join(home, ".claude/skills/pjp-drawio/scripts/drawio-export.sh"),
  );
  for (const cand of candidates) {
    if (exists(cand)) return cand;
  }
  return null;
}

function dotSvg(source) {
  return execFileSync("dot", ["-Tsvg"], { input: source, encoding: "utf8" });
}

function pumlSvg(source) {
  return execFileSync("plantuml", ["-charset", "UTF-8", "-tsvg", "-pipe"], {
    input: source,
    encoding: "utf8",
    maxBuffer: 32 * 1024 * 1024,
  });
}

function drawioSvg(source) {
  const drawioExport = findDrawioExport();
  if (!drawioExport) return null;
  const dir = mkdtempSync(join(tmpdir(), "native-drawio-"));
  try {
    writeFileSync(join(dir, "d.drawio"), source);
    execFileSync("bash", [drawioExport, "-f", "svg", "-o", "out", "d.drawio"], {
      cwd: dir,
      encoding: "utf8",
      stdio: ["ignore", "pipe", "pipe"],
      timeout: 180_000,
    });
    return readFileSync(join(dir, "out", "d.svg"), "utf8");
  } finally {
    rmSync(dir, { recursive: true, force: true });
  }
}

const RENDERERS = { dot: dotSvg, puml: pumlSvg, drawio: drawioSvg };

/**
 * 素の書き出しを返す。作れなければ理由つきで null。
 * ここで落ちてもアニメーション本体には影響しないので、例外は握りつぶす。
 */
export function renderNative(format, source) {
  const fn = RENDERERS[format];
  if (!fn) return { svg: null, reason: `未知の形式: ${format}` };
  try {
    const svg = fn(source);
    return svg ? { svg, reason: null } : { svg: null, reason: "drawio が見つからない" };
  } catch (err) {
    return { svg: null, reason: String(err.message || err).split("\n")[0] };
  }
}
