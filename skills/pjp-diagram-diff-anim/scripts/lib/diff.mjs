// 正規化グラフ 2 つを突き合わせ、frame.mjs がそのまま描けるモデルにする。
//
// 突合は id だけで行う。id が同じなら「同じもの」、片方にしか無ければ
// 追加 / 削除。ラベルや座標は一致判定に使わない — 位置が動いただけの
// ノードを別物と見なさないため。

import { clipEdgesToNodes, resample } from "./geom.mjs";
import { lcsPairs } from "./lcs.mjs";

/** エッジの id は 3 形式で同じ形に揃える (形式ごとのセル id には依存させない) */
export function edgeId(from, to) {
  return `${from}->${to}`;
}

/**
 * 箱の中身を行単位で突き合わせる。
 *
 * クラス図でメソッドを 1 つ足したとき、見たいのは「cancel() が増えた」の
 * 1 行であって、箱全体が入れ替わる絵ではない。行の並びを LCS で対応づけて、
 * 増えた行と消えた行だけを色分けできるようにする。
 *
 * 行が 1 本しかないノード (普通のコンポーネント図など) では意味が無いので
 * null を返し、従来どおりラベルごと混ぜる。
 */
export function diffMembers(before, after, compBefore, compAfter) {
  const b = before || [];
  const a = after || [];
  const cb = compBefore || [];
  const ca = compAfter || [];
  if (b.length <= 1 && a.length <= 1) return null;

  const pairs = lcsPairs(b, a);
  const matchedB = new Map(pairs.map(([i, j]) => [i, j]));
  const matchedA = new Set(pairs.map(([, j]) => j));

  const lines = [];
  let j = 0;
  for (let i = 0; i < b.length; i++) {
    if (matchedB.has(i)) {
      // 対応する行より前に after 側だけの行があれば、先に挟む
      while (j < matchedB.get(i)) {
        if (!matchedA.has(j)) lines.push({ text: a[j], state: "added", comp: ca[j] ?? 0 });
        j++;
      }
      lines.push({ text: b[i], state: "kept", comp: ca[matchedB.get(i)] ?? cb[i] ?? 0 });
      j++;
    } else {
      lines.push({ text: b[i], state: "removed", comp: cb[i] ?? 0 });
    }
  }
  for (; j < a.length; j++) {
    if (!matchedA.has(j)) lines.push({ text: a[j], state: "added", comp: ca[j] ?? 0 });
  }

  return lines.some((l) => l.state !== "kept") ? lines : null;
}

const MOVE_EPS = 0.5; // これ未満のずれは「動いていない」と見なす (px)

function hasMovement(nodes, edges) {
  const moved = (a, b) => Math.abs(a - b) > MOVE_EPS;
  for (const n of nodes) {
    if (n.state !== "kept") continue;
    if (moved(n.x0, n.x1) || moved(n.y0, n.y1) || moved(n.w0, n.w1) || moved(n.h0, n.h1)) {
      return true;
    }
  }
  for (const e of edges) {
    if (e.state !== "kept") continue;
    for (let i = 0; i < e.pts0.length; i++) {
      if (moved(e.pts0[i][0], e.pts1[i][0]) || moved(e.pts0[i][1], e.pts1[i][1])) return true;
    }
  }
  return false;
}

/**
 * キャンバスを最低 minWidth まで広げ、中身を左右中央へ寄せる。
 * ヘッダのタイトルとチップが図幅より広いときに使う。前後を同じ量だけ
 * 動かすので、「動いていない」判定は変わらない。
 */
export function widenTo(model, minWidth) {
  if (model.width >= minWidth) return model;
  const dx = (minWidth - model.width) / 2;
  for (const n of model.nodes) {
    n.x0 += dx;
    n.x1 += dx;
  }
  for (const e of model.edges) {
    for (const p of e.pts0) p[0] += dx;
    for (const p of e.pts1) p[0] += dx;
  }
  for (const b of model.background || []) b.x += dx;
  model.width = minWidth;
  return model;
}

export function buildModel({ title, caption, before, after, width, height, samples = 40 }) {
  // 描く矩形と、元の図での線の終わり方はずれる (楕円や菱形を矩形で囲むため)。
  // 端を矩形の境界へ寄せてから混ぜる。
  before = clipEdgesToNodes(before);
  after = clipEdgesToNodes(after);

  const bNodes = new Map(before.nodes.map((n) => [n.id, n]));
  const aNodes = new Map(after.nodes.map((n) => [n.id, n]));

  // before の並びを基本にし、after で増えたものを後ろへ足す。
  const nodeIds = [...bNodes.keys()];
  for (const id of aNodes.keys()) if (!bNodes.has(id)) nodeIds.push(id);

  const nodes = nodeIds.map((id) => {
    const b = bNodes.get(id);
    const a = aNodes.get(id);
    const from = b || a;
    const to = a || b;
    return {
      id,
      label: to.label,
      // リネームを追えるように前後のラベルを両方持つ。同じなら描き分けない。
      label0: from.label,
      label1: to.label,
      state: b && a ? "kept" : b ? "removed" : "added",
      x0: from.x,
      y0: from.y,
      w0: from.w,
      h0: from.h,
      x1: to.x,
      y1: to.y,
      w1: to.w,
      h1: to.h,
      fill0: from.fill,
      fill1: to.fill,
      stroke0: from.stroke,
      stroke1: to.stroke,
      // 元の輪郭 (丸・菱形・楕円・3D 箱)。無ければ角丸矩形で描く
      shapes0: from.shapes || [],
      shapes1: to.shapes || [],
      // 箱が残ったまま中身だけ変わった行 (null なら従来どおりラベルを混ぜる)
      memberLines:
        b && a ? diffMembers(b.members, a.members, b.memberComps, a.memberComps) : null,
      // 区画 (クラス図の「名前 / 属性 / メソッド」)。無ければ箱全体に 1 つ
      compartments0: from.compartments || null,
      compartments1: to.compartments || null,
      lines0: (from.members || []).map((t, i) => ({ text: t, comp: (from.memberComps || [])[i] ?? 0 })),
      lines1: (to.members || []).map((t, i) => ({ text: t, comp: (to.memberComps || [])[i] ?? 0 })),
    };
  });

  const bEdges = new Map(before.edges.map((e) => [e.id, e]));
  const aEdges = new Map(after.edges.map((e) => [e.id, e]));
  const edgeIds = [...bEdges.keys()];
  for (const id of aEdges.keys()) if (!bEdges.has(id)) edgeIds.push(id);

  const edges = edgeIds.map((id) => {
    const b = bEdges.get(id);
    const a = aEdges.get(id);
    const from = b || a;
    const to = a || b;
    return {
      id,
      from: to.from,
      to: to.to,
      state: b && a ? "kept" : b ? "removed" : "added",
      // 矢じりを描かない線 (シーケンス図のライフラインなど)
      arrow: to.arrow !== false,
      // 線の上に出すラベル (シーケンス図の本文、状態遷移のイベント名など)
      label: to.label || "",
      // 端に付く装飾 (継承の三角、コンポジションの菱形、ER の鳥の足)
      decor0: from.decor || [],
      decor1: to.decor || [],
      // 残るエッジを点ごとに混ぜられるよう、両端とも同じ点数へ揃える
      pts0: resample(from.pts, samples),
      pts1: resample(to.pts, samples),
      stroke0: from.stroke,
      stroke1: to.stroke,
    };
  });

  const count = (arr, s) => arr.filter((x) => x.state === s).length;

  return {
    title,
    // 変更の要旨。エージェントが一文で書いてヘッダに載せる
    caption: caption || "",
    // 差分を取らずに薄く敷くもの (ガントの日付軸)。目盛は共通の物差しなので
    // 広いほう (after) を使う。
    background: after.background?.length ? after.background : before.background || [],
    width,
    height,
    // 残ったものが 1 つも動かないか。frame.mjs はこれを見て時間割を変える
    // (移動に割く時間が要らないぶん、消える/現れるを詰められる)。
    static: !hasMovement(nodes, edges),
    nodes,
    edges,
    stats: {
      nodesAdded: count(nodes, "added"),
      nodesRemoved: count(nodes, "removed"),
      nodesKept: count(nodes, "kept"),
      // 残ったが名前が変わったもの。対応表で繋いだリネームがここに出る
      nodesRelabeled: nodes.filter((n) => n.state === "kept" && n.label0 !== n.label1).length,
      edgesAdded: count(edges, "added"),
      edgesRemoved: count(edges, "removed"),
      edgesKept: count(edges, "kept"),
    },
  };
}
