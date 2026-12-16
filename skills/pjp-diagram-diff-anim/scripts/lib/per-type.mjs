// 図種ごとに変える処理。
//
// **分ける基準は「同一性の作り方が違うか」だけ。** 見た目 (形・矢じり・線の
// 引き回し・端の始末) はすべて汎用で吸収できたので、ここには持ち込まない。
//
// PlantUML は SVG のルートに data-diagram-type を付けてくれるので、
// それを分岐キーにする。
//
//   MINDMAP / WBS / JSON / YAML / NWDIAG … 木。ラベルではなくルートからのパスがキー
//   ACTIVITY                            … 流れ。集合ではなく順序列として突合する
//   CLASS                               … 箱の中身に差分がある。行単位で見る
//   GANTT                               … 日付軸は要素ではなく背景

import { edgeId } from "./diff.mjs";
import { attrOf } from "./svg-shapes.mjs";
import { alignedIds } from "./lcs.mjs";

/** SVG のルートに付く図種。取れなければ null。 */
export function diagramType(svg) {
  return attrOf(svg.slice(0, 1200), "data-diagram-type");
}

export const TREE_TYPES = new Set(["MINDMAP", "WBS", "JSON", "YAML", "NWDIAG"]);

// ------------------------------------------------------------------ A. 木
/**
 * ルートからのパスを id にする。
 *
 * ラベルの文字列をキーにすると、同じ名前の節が 2 箇所にあると壊れる
 * (WBS で「API」が複数の親にぶら下がる、など)。木であることが判っていれば
 * `サービス/フロント/Web` のようなパスが作れて、兄弟の同名も区別できる。
 *
 * 木でなければ (親が 2 つある / 循環がある) 何もしない。
 */
export function applyTreePaths(graph) {
  const parent = new Map();
  for (const e of graph.edges) {
    if (parent.has(e.to)) return graph; // 親が 2 つ = 木ではない
    parent.set(e.to, e.from);
  }

  const segment = (id) => {
    const n = graph.nodes.find((x) => x.id === id);
    const label = String(n?.label || id).replace(/\s+/g, " ").trim();
    return label || id;
  };

  const pathOf = new Map();
  const resolve = (id, seen) => {
    if (pathOf.has(id)) return pathOf.get(id);
    if (seen.has(id)) return null; // 循環
    seen.add(id);
    const p = parent.get(id);
    if (p === undefined) {
      pathOf.set(id, segment(id));
      return pathOf.get(id);
    }
    const up = resolve(p, seen);
    if (up === null) return null;
    const path = `${up}/${segment(id)}`;
    pathOf.set(id, path);
    return path;
  };

  for (const n of graph.nodes) {
    if (resolve(n.id, new Set()) === null) return graph; // 循環していた
  }

  // 同じパスが 2 つできたら連番で分ける (念のため)
  const used = new Map();
  const finalId = new Map();
  for (const n of graph.nodes) {
    const base = pathOf.get(n.id);
    const k = (used.get(base) || 0) + 1;
    used.set(base, k);
    finalId.set(n.id, k === 1 ? base : `${base}#${k}`);
  }

  return {
    ...graph,
    nodes: graph.nodes.map((n) => ({ ...n, id: finalId.get(n.id) })),
    edges: graph.edges.map((e) => {
      const from = finalId.get(e.from) ?? e.from;
      const to = finalId.get(e.to) ?? e.to;
      return { ...e, from, to, id: edgeId(from, to) };
    }),
  };
}

// ------------------------------------------------------- B. 流れ (順序列)
/**
 * アクティビティ図のステップを、集合ではなく**並び**として突合する。
 *
 * ラベルの文字列を id にすると、同じ文言のステップが 2 つあるだけで壊れる
 * (「検証する」が 2 箇所に出る、など)。並び順で対応づければ、1 つ挿入されても
 * 以降がずれない。シーケンス図でやっているのと同じ考え方。
 *
 * 図は上から下へ描かれるので、y (同じなら x) の順を流れの順と見なす。
 * 分岐があるとこの近似は完全ではないが、ラベル一致よりは崩れにくい。
 */
export function applySequenceIds(before, after) {
  const order = (g) =>
    [...g.nodes].sort((a, b) => a.y - b.y || a.x - b.x);
  const b = order(before);
  const a = order(after);
  const { beforeIds, afterIds } = alignedIds(b, a, (n) => n.label, "step");

  const rewrite = (graph, sorted, ids) => {
    const map = new Map(sorted.map((n, i) => [n.id, ids[i]]));
    return {
      ...graph,
      nodes: graph.nodes.map((n) => ({ ...n, id: map.get(n.id) ?? n.id })),
      edges: graph.edges.map((e) => {
        const from = map.get(e.from) ?? e.from;
        const to = map.get(e.to) ?? e.to;
        return { ...e, from, to, id: edgeId(from, to) };
      }),
    };
  };

  return { before: rewrite(before, b, beforeIds), after: rewrite(after, a, afterIds) };
}
