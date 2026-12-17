// 突合の補正表を正規化グラフへ当てる。
//
// 抽出器は id が一致するかどうかしか見ない。リネームしたり図形を作り直したり
// すると、同じものが「削除 + 追加」になる。機械には**意図**が判らないので、
// そこはエージェント (や人) が判断して対応表を渡す。
//
//   { "nodes":  { "<before の id>": "<after の id>" },
//     "edges":  { "<before の id>": "<after の id>" },
//     "ignore": ["拾ってほしくない id", ...] }
//
// nodes を書き換えると、それを端点に持つエッジの id (<from>-><to>) も
// 自動で追随する。エッジまで手で書く必要は無い。

import { edgeId } from "./diff.mjs";

export const EMPTY_MAPPING = { nodes: {}, edges: {}, ignore: [] };

export function normalizeMapping(raw) {
  const m = raw || {};
  return {
    nodes: m.nodes || {},
    edges: m.edges || {},
    ignore: m.ignore || [],
  };
}

/** before 側のグラフへ当てて、after 側と id が噛み合うようにする */
export function applyMapping(graph, mapping) {
  const { nodes: nodeMap, edges: edgeMap, ignore } = normalizeMapping(mapping);
  const dropped = new Set(ignore);

  const nodes = graph.nodes
    .filter((n) => !dropped.has(n.id))
    .map((n) => ({ ...n, id: nodeMap[n.id] ?? n.id }));

  const alive = new Set(nodes.map((n) => n.id));

  const edges = graph.edges
    .filter((e) => !dropped.has(e.id))
    .map((e) => {
      const from = nodeMap[e.from] ?? e.from;
      const to = nodeMap[e.to] ?? e.to;
      // id が <from>-><to> 由来のものだけ付け替えに追随させる。
      // シーケンス図の msg:0 のような別体系の id は触らない。
      const derived = e.id === edgeId(e.from, e.to);
      const id = edgeMap[e.id] ?? (derived ? edgeId(from, to) : e.id);
      return { ...e, from, to, id };
    })
    .filter((e) => !dropped.has(e.id))
    // 端点を ignore で落としたエッジは宙に浮くので一緒に落とす
    .filter((e) => alive.has(e.from) && alive.has(e.to));

  return { ...graph, nodes, edges };
}

/** 対応表が 1 つも効かなかったら、書き間違いの可能性が高い */
export function unusedMappingKeys(graph, mapping) {
  const { nodes: nodeMap, edges: edgeMap, ignore } = normalizeMapping(mapping);
  const nodeIds = new Set(graph.nodes.map((n) => n.id));
  const edgeIds = new Set(graph.edges.map((e) => e.id));
  const unused = [];
  for (const k of Object.keys(nodeMap)) if (!nodeIds.has(k)) unused.push(`nodes.${k}`);
  for (const k of Object.keys(edgeMap)) if (!edgeIds.has(k)) unused.push(`edges.${k}`);
  for (const k of ignore) if (!nodeIds.has(k) && !edgeIds.has(k)) unused.push(`ignore.${k}`);
  return unused;
}
