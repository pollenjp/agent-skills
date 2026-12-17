#!/usr/bin/env node
// 任意の 2 つの図から差分アニメーションを 1 本作る。
//
// build.mjs (決め打ちの 4 トラック) や build-catalog.mjs (図種カタログ) と違い、
// **エージェントに運転させるための入口**。機械が測れることは report.json に
// 吐き、判断が要るところは mapping.json と caption で外から渡す。
//
//   node tools/anim-one.mjs --before <spec> --after <spec> [options]
//
//   <spec> は次のどちらか
//     path/to/file            作業ツリーのファイル
//     <rev>:path/to/file      git のリビジョン (例 HEAD~1:samples/03_class/before.puml)
//
//   --out <dir>          出力先 (既定 ./out/diagram-anim)
//   --title "..."        ヘッダの題
//   --caption "..."      変更の要旨。1 文でヘッダに載る
//   --format auto|puml|dot|drawio   既定 auto (拡張子から決める)
//   --align shared|center           既定 shared
//   --dot-layout union|each         dot のときだけ。既定 union
//   --mapping <file>     突合の補正表 (nodes / edges / ignore)
//   --report <file>      既定 <out>/report.json
//   --keep-unlabeled     ラベルの無い図形も要素として扱う (アクティビティ図の
//                        開始/終了の丸、合流の菱形など。矢じりは大きさで弾く)
//   --samples <n>        エッジを揃える点数 (既定 40)
//   --no-gif             GIF を作らない (速い)

import { execFileSync } from "node:child_process";
import { existsSync, mkdirSync, readFileSync, writeFileSync } from "node:fs";
import { basename, dirname, join, resolve } from "node:path";
import { fileURLToPath } from "node:url";

import * as puml from "./lib/extract-puml.mjs";
import * as pumlSeq from "./lib/extract-puml-sequence.mjs";
import * as dot from "./lib/extract-dot.mjs";
import * as drawio from "./lib/extract-drawio.mjs";
import { alignCanvas } from "./lib/geom.mjs";
import { buildModel, widenTo } from "./lib/diff.mjs";

import { buildHtml } from "./lib/build-html.mjs";
import { bakeGif, bakeStills } from "./lib/bake.mjs";
import { applyMapping, unusedMappingKeys } from "./lib/mapping.mjs";
import { buildReport } from "./lib/report.mjs";
import { renderNative } from "./lib/native.mjs";
import { writeSideBySide } from "./lib/side-by-side.mjs";
import { buildFrameSVG, headerMinWidth } from "./lib/frame.mjs";
import { reportBrokenRefs } from "./lib/check-links.mjs";

// 既定の出力先はカレント配下。skill は色々な repo から呼ばれるので、
// skill 自身のディレクトリへ書き出さない。
const cwd = process.cwd();

function usage() {
  process.stdout.write(
    readFileSync(fileURLToPath(import.meta.url), "utf8").split("\n").slice(1, 29).join("\n") + "\n",
  );
}

function parseArgs(argv) {
  const opt = {
    before: null,
    after: null,
    out: join(cwd, "out", "diagram-anim"),
    title: null,
    caption: "",
    format: "auto",
    align: "shared",
    dotLayout: "union",
    mapping: null,
    report: null,
    samples: 40,
    keepUnlabeled: false,
    gif: true,
  };
  for (let i = 0; i < argv.length; i++) {
    const a = argv[i];
    if (a === "--before") opt.before = argv[++i];
    else if (a === "--after") opt.after = argv[++i];
    else if (a === "--out") opt.out = resolve(argv[++i]);
    else if (a === "--title") opt.title = argv[++i];
    else if (a === "--caption") opt.caption = argv[++i];
    else if (a === "--format") opt.format = argv[++i];
    else if (a === "--align") opt.align = argv[++i];
    else if (a === "--dot-layout") opt.dotLayout = argv[++i];
    else if (a === "--mapping") opt.mapping = resolve(argv[++i]);
    else if (a === "--report") opt.report = resolve(argv[++i]);
    else if (a === "--samples") opt.samples = Number(argv[++i]);
    else if (a === "--keep-unlabeled") opt.keepUnlabeled = true;
    else if (a === "--no-gif") opt.gif = false;
    else if (a === "-h" || a === "--help") {
      usage();
      process.exit(0);
    } else throw new Error(`未知の引数: ${a}`);
  }
  if (!opt.before || !opt.after) {
    usage();
    throw new Error("--before と --after は必須");
  }
  if (!["shared", "center"].includes(opt.align)) throw new Error(`--align は shared か center: ${opt.align}`);
  if (!opt.report) opt.report = join(opt.out, "report.json");
  return opt;
}

/** "<rev>:path" と素のパスの両方を受ける */
function readSpec(spec) {
  if (existsSync(spec)) return { text: readFileSync(spec, "utf8"), path: spec };
  const i = spec.indexOf(":");
  if (i <= 0) throw new Error(`読めない: ${spec}`);
  const rev = spec.slice(0, i);
  const path = spec.slice(i + 1);
  const repoRoot = execFileSync("git", ["rev-parse", "--show-toplevel"], {
    cwd,
    encoding: "utf8",
  }).trim();
  const text = execFileSync("git", ["show", `${rev}:${path}`], {
    cwd: repoRoot,
    encoding: "utf8",
    maxBuffer: 32 * 1024 * 1024,
  });
  return { text, path };
}

function detectFormat(path) {
  const p = path.toLowerCase();
  if (p.endsWith(".puml") || p.endsWith(".plantuml") || p.endsWith(".pu")) return "puml";
  if (p.endsWith(".dot") || p.endsWith(".gv")) return "dot";
  if (p.endsWith(".drawio") || p.endsWith(".xml")) return "drawio";
  throw new Error(`拡張子から形式を決められない: ${path} (--format で指定する)`);
}

function extract(format, beforeText, afterText, opt) {
  if (format === "dot") {
    const raw =
      opt.dotLayout === "each"
        ? dot.layoutEach(beforeText, afterText)
        : dot.layoutUnion(beforeText, afterText);
    return { ...raw, mode: `dot-${opt.dotLayout}` };
  }
  if (format === "drawio") {
    return { ...drawio.layoutEach(beforeText, afterText), mode: "drawio" };
  }
  // puml — シーケンス図だけは順序列として扱う必要がある
  const beforeSvg = puml.renderSvg(beforeText);
  const afterSvg = puml.renderSvg(afterText);
  if (pumlSeq.isSequenceSvg(beforeSvg)) {
    return { ...pumlSeq.layoutFromSvg(beforeSvg, afterSvg), mode: "sequence" };
  }
  return puml.layoutFromSvg(beforeSvg, afterSvg, { keepUnlabeled: opt.keepUnlabeled });
}

function main() {
  const opt = parseArgs(process.argv.slice(2));
  const before = readSpec(opt.before);
  const after = readSpec(opt.after);
  const format = opt.format === "auto" ? detectFormat(after.path) : opt.format;

  const raw = extract(format, before.text, after.text, opt);

  let mapping = null;
  let unused = [];
  if (opt.mapping) {
    mapping = JSON.parse(readFileSync(opt.mapping, "utf8"));
    unused = unusedMappingKeys(raw.before, mapping);
    raw.before = applyMapping(raw.before, mapping);
  }

  const placed = alignCanvas(raw.before, raw.after, opt.align);
  const model = buildModel({
    title: opt.title || basename(after.path),
    caption: opt.caption,
    before: placed.before,
    after: placed.after,
    width: placed.width,
    height: placed.height,
    samples: opt.samples,
  });
  widenTo(model, headerMinWidth(model));

  mkdirSync(opt.out, { recursive: true });
  const htmlPath = join(opt.out, "anim.html");
  const html = buildHtml(model, {
    subtitle: `${opt.before} → ${opt.after}　(${raw.mode})`,
  });
  writeFileSync(htmlPath, html);
  writeFileSync(join(opt.out, "model.json"), JSON.stringify(model, null, 2));
  bakeStills(model, join(opt.out, "stills"));
  if (opt.gif) bakeGif(model, join(opt.out, "anim.gif"));

  // **素の書き出しと変更後のコマを 1 枚に並べる。**
  // 崩れは片方だけ見ていても気づけない。並べて初めて見える。
  const native = renderNative(format, after.text);
  writeSideBySide(native.svg, buildFrameSVG(model, 1), join(opt.out, "compare.png"));

  const report = buildReport(model, {
    mode: raw.mode,
    before: opt.before,
    after: opt.after,
    mappingApplied: Boolean(mapping),
    unusedMappingKeys: unused,
    droppedUnlabeled: opt.keepUnlabeled ? 0 : raw.droppedUnlabeled || 0,
  });
  mkdirSync(dirname(opt.report), { recursive: true });
  writeFileSync(opt.report, JSON.stringify(report, null, 2));

  if (reportBrokenRefs([[htmlPath, html]])) process.exitCode = 1;

  const s = report.stats;
  process.stdout.write(
    `${report.title}  [${raw.mode}]  ` +
      `ノード +${s.nodesAdded}/-${s.nodesRemoved} (残 ${s.nodesKept})  ` +
      `エッジ +${s.edgesAdded}/-${s.edgesRemoved} (残 ${s.edgesKept})  ` +
      `動いた割合 ${report.movedRatio}\n`,
  );
  if (report.suspicions.length === 0) {
    process.stdout.write("怪しい点: なし\n");
  } else {
    process.stdout.write(`怪しい点 ${report.suspicions.length} 件:\n`);
    for (const sus of report.suspicions) {
      process.stdout.write(`  - [${sus.kind}] ${sus.message}\n`);
      for (const c of sus.candidates || []) {
        process.stdout.write(
          `      "${c.removedLabel}" (${c.removedId}) ↔ "${c.addedLabel}" (${c.addedId})  近さ ${c.similarity}\n`,
        );
      }
    }
  }
  process.stdout.write(`\n${opt.out}/  (anim.html / stills / report.json)\n`);
}

main();
