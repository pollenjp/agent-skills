// DOT (graphviz) から正規化グラフを取り出す。
//
// レイアウトの取り方を 2 通り用意している。
//
//   layoutEach  … 状態ごとに dot を走らせる。ノードは状態間で位置が変わるので
//                 「動く」アニメーションになる。PlantUML と同じ土俵。
//   layoutUnion … before ∪ after を 1 回だけレイアウトし、各状態はその座標の
//                 部分集合として描く。**変わっていないものは 1px も動かない。**
//                 差分を読むという目的にはこちらが本命。

import { execFileSync } from "node:child_process";
import { sampleCubicChain } from "./geom.mjs";
import { edgeId } from "./diff.mjs";

function runDot(source) {
  const out = execFileSync("dot", ["-Tjson"], { input: source, encoding: "utf8" });
  return JSON.parse(out);
}

/**
 * graphviz のラベルは改行をエスケープのまま返す (`\n` 中央 / `\l` 左 / `\r` 右)。
 * JSON にも文字どおり 2 文字で入ってくるので、本物の改行へ直す。
 * これをしないと 1 行に潰れて箱からはみ出す。
 */
export function normalizeDotLabel(s) {
  return String(s).replace(/\\[nlr]/g, "\n");
}

function normColor(c, fallback) {
  if (!c) return fallback;
  const s = String(c).trim();
  if (s.startsWith("#")) return s.slice(0, 7);
  const named = {
    white: "#ffffff",
    black: "#000000",
    gray: "#808080",
    grey: "#808080",
    lightgrey: "#d3d3d3",
    lightgray: "#d3d3d3",
    none: fallback,
  };
  return named[s.toLowerCase()] || fallback;
}

/** graphviz の JSON を正規化グラフへ。y 軸は下向きへ反転する。 */
function jsonToGraph(j) {
  const bb = String(j.bb || "0,0,0,0").split(",").map(Number);
  const flipY = bb[3];

  const nameOf = new Map();
  const nodes = [];
  for (const o of j.objects || []) {
    if (o.nodes || o.edges || o.subgraphs) continue; // サブグラフは扱わない
    nameOf.set(o._gvid, o.name);
    const [cx, cy] = String(o.pos).split(",").map(Number);
    const w = Number(o.width) * 72;
    const h = Number(o.height) * 72;
    nodes.push({
      id: o.name,
      label: o.label && o.label !== "\\N" ? normalizeDotLabel(o.label) : o.name,
      x: cx - w / 2,
      y: flipY - cy - h / 2,
      w,
      h,
      fill: normColor(o.fillcolor, "#ffffff"),
      stroke: normColor(o.color, "#000000"),
    });
  }

  const edges = [];
  for (const e of j.edges || []) {
    const from = nameOf.get(e.tail);
    const to = nameOf.get(e.head);
    const bezier = (e._draw_ || []).find((op) => op.op === "b" || op.op === "B");
    if (!bezier) continue;
    const ctrl = bezier.points.map(([x, y]) => [x, flipY - y]);
    const pts = sampleCubicChain(ctrl);
    // graphviz のベジエは矢じりの根元で終わる。frame.mjs は終点に矢じりの
    // *先端* を置くので、その分だけ伸ばして枠に届かせる。
    extendEnd(pts, 9);
    edges.push({
      id: edgeId(from, to),
      from,
      to,
      pts,
      stroke: normColor(e.color, "#000000"),
    });
  }

  return { nodes, edges };
}

function extendEnd(pts, by) {
  if (pts.length < 2) return;
  const a = pts[pts.length - 2];
  const b = pts[pts.length - 1];
  const len = Math.hypot(b[0] - a[0], b[1] - a[1]) || 1;
  pts[pts.length - 1] = [b[0] + ((b[0] - a[0]) / len) * by, b[1] + ((b[1] - a[1]) / len) * by];
}

// ------------------------------------------------------- union 用の再合成
const DROP_ATTRS = new Set([
  "_gvid",
  "name",
  "pos",
  "tail",
  "head",
  "nodes",
  "edges",
  "subgraphs",
  "bb",
  "directed",
  "strict",
  "xdotversion",
]);

function attrsToDot(o) {
  const parts = [];
  for (const [k, v] of Object.entries(o)) {
    if (DROP_ATTRS.has(k) || k.startsWith("_")) continue;
    if (typeof v !== "string" && typeof v !== "number") continue;
    parts.push(`${k}="${String(v).replace(/"/g, '\\"')}"`);
  }
  return parts.length ? ` [${parts.join(", ")}]` : "";
}

/** 2 つの DOT を読み、両方のノード / エッジを併せ持つ 1 枚の DOT を組み立てる */
function unionSource(beforeJson, afterJson) {
  const graphAttrs = [];
  for (const [k, v] of Object.entries(afterJson)) {
    if (DROP_ATTRS.has(k) || k.startsWith("_")) continue;
    if (typeof v !== "string" && typeof v !== "number") continue;
    graphAttrs.push(`  ${k}="${String(v).replace(/"/g, '\\"')}";`);
  }

  const seenNode = new Map();
  const orderedNodes = [];
  const takeNodes = (j) => {
    for (const o of j.objects || []) {
      if (o.nodes || o.edges || o.subgraphs) continue;
      if (!seenNode.has(o.name)) orderedNodes.push(o.name);
      // after 側の属性を優先する (色やラベルを変えたときは新しいほうへ寄せる)
      seenNode.set(o.name, o);
    }
  };
  takeNodes(beforeJson);
  takeNodes(afterJson);

  const seenEdge = new Map();
  const orderedEdges = [];
  const takeEdges = (j) => {
    const nameOf = new Map(
      (j.objects || [])
        .filter((o) => !o.nodes && !o.edges && !o.subgraphs)
        .map((o) => [o._gvid, o.name]),
    );
    for (const e of j.edges || []) {
      const key = edgeId(nameOf.get(e.tail), nameOf.get(e.head));
      if (!seenEdge.has(key)) orderedEdges.push({ key, from: nameOf.get(e.tail), to: nameOf.get(e.head) });
      seenEdge.set(key, e);
    }
  };
  takeEdges(beforeJson);
  takeEdges(afterJson);

  const lines = ["digraph union {", ...graphAttrs];
  for (const name of orderedNodes) {
    lines.push(`  "${name}"${attrsToDot(seenNode.get(name))};`);
  }
  for (const e of orderedEdges) {
    lines.push(`  "${e.from}" -> "${e.to}"${attrsToDot(seenEdge.get(e.key))};`);
  }
  lines.push("}");
  return lines.join("\n");
}

function subsetTo(unionGraph, stateJson) {
  const nameOf = new Map(
    (stateJson.objects || [])
      .filter((o) => !o.nodes && !o.edges && !o.subgraphs)
      .map((o) => [o._gvid, o.name]),
  );
  const nodeIds = new Set(nameOf.values());
  const edgeIds = new Set(
    (stateJson.edges || []).map((e) => edgeId(nameOf.get(e.tail), nameOf.get(e.head))),
  );
  return {
    nodes: unionGraph.nodes.filter((n) => nodeIds.has(n.id)),
    edges: unionGraph.edges.filter((e) => edgeIds.has(e.id)),
  };
}

/** 状態ごとに個別レイアウト。ノードは動く。 */
export function layoutEach(beforeSrc, afterSrc) {
  return {
    before: jsonToGraph(runDot(beforeSrc)),
    after: jsonToGraph(runDot(afterSrc)),
  };
}

/** union を 1 回レイアウトし、各状態はその部分集合。ノードは動かない。 */
export function layoutUnion(beforeSrc, afterSrc) {
  const bj = runDot(beforeSrc);
  const aj = runDot(afterSrc);
  const unionGraph = jsonToGraph(runDot(unionSource(bj, aj)));
  return {
    before: subsetTo(unionGraph, bj),
    after: subsetTo(unionGraph, aj),
  };
}
