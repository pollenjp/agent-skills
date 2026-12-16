// .drawio (mxGraphModel XML) から正規化グラフを取り出す。
//
// この形式は 3 つの中で突合が一番きれい。mxCell の id は GUI で編集しても
// 保たれ、座標 (mxGeometry) は人が置いたものなので、動かさない限り動かない。
// つまり before/after の対応も位置の安定も、追加の工夫なしで手に入る。
//
// 引き換えに、**drawio 本体の見た目は再現しない。** ここでは幾何情報から
// 自前で SVG を組み立てている (角丸矩形 + 直交ルーティング)。凝った style を
// 使う図で見た目を合わせたいなら mxgraph.js をブラウザ側で使う必要がある。

import { edgeId } from "./diff.mjs";

function attr(s, name) {
  const m = s.match(new RegExp(`\\b${name}="([^"]*)"`));
  return m ? m[1] : null;
}

function parseStyle(style) {
  const out = {};
  for (const part of String(style || "").split(";")) {
    const i = part.indexOf("=");
    if (i > 0) out[part.slice(0, i).trim()] = part.slice(i + 1).trim();
  }
  return out;
}

function plainLabel(value) {
  return String(value || "")
    .replace(/&#10;/g, "\n")
    .replace(/<br\s*\/?>/gi, "\n")
    .replace(/<[^>]*>/g, "")
    .replace(/&lt;/g, "<")
    .replace(/&gt;/g, ">")
    .replace(/&quot;/g, '"')
    .replace(/&#39;/g, "'")
    .replace(/&amp;/g, "&")
    .trim();
}

/** 相手の方を向いた辺の上の点 */
function attachPoint(box, toward) {
  const cx = box.x + box.w / 2;
  const cy = box.y + box.h / 2;
  const dx = toward[0] - cx;
  const dy = toward[1] - cy;
  if (Math.abs(dx) * box.h > Math.abs(dy) * box.w) {
    return [dx > 0 ? box.x + box.w : box.x, cy];
  }
  return [cx, dy > 0 ? box.y + box.h : box.y];
}

/**
 * drawio の edgeStyle=orthogonalEdgeStyle をおおまかに真似る。
 * 縦か横に揃っていれば直線、そうでなければ縦 -> 横 -> 縦 の 3 折れ。
 */
function routeOrthogonal(a, b) {
  const acx = a.x + a.w / 2;
  const acy = a.y + a.h / 2;
  const bcx = b.x + b.w / 2;
  const bcy = b.y + b.h / 2;
  const dx = bcx - acx;
  const dy = bcy - acy;
  const EPS = 8;

  if (Math.abs(dx) <= EPS) {
    return [
      [acx, dy > 0 ? a.y + a.h : a.y],
      [acx, dy > 0 ? b.y : b.y + b.h],
    ];
  }
  if (Math.abs(dy) <= EPS) {
    return [
      [dx > 0 ? a.x + a.w : a.x, acy],
      [dx > 0 ? b.x : b.x + b.w, bcy],
    ];
  }
  const y0 = dy > 0 ? a.y + a.h : a.y;
  const y1 = dy > 0 ? b.y : b.y + b.h;
  const mid = (y0 + y1) / 2;
  return [
    [acx, y0],
    [acx, mid],
    [bcx, mid],
    [bcx, y1],
  ];
}

export function parseDrawio(xml) {
  const cells = [];
  const cellRe = /<mxCell\s+([^>]*?)(?:\/>|>([\s\S]*?)<\/mxCell>)/g;
  let m;
  while ((m = cellRe.exec(xml)) !== null) {
    cells.push({ attrs: m[1], body: m[2] || "" });
  }

  const nodes = [];
  const boxes = new Map();
  for (const c of cells) {
    if (attr(c.attrs, "vertex") !== "1") continue;
    const geo = c.body.match(/<mxGeometry\b[^>]*\/?>/);
    if (!geo) continue;
    const g = geo[0];
    const style = parseStyle(attr(c.attrs, "style"));
    const box = {
      x: Number(attr(g, "x") || 0),
      y: Number(attr(g, "y") || 0),
      w: Number(attr(g, "width") || 0),
      h: Number(attr(g, "height") || 0),
    };
    const id = attr(c.attrs, "id");
    boxes.set(id, box);
    nodes.push({
      id,
      label: plainLabel(attr(c.attrs, "value")) || id,
      ...box,
      fill: (style.fillColor || "#ffffff").toLowerCase(),
      stroke: (style.strokeColor || "#000000").toLowerCase(),
    });
  }

  const edges = [];
  for (const c of cells) {
    if (attr(c.attrs, "edge") !== "1") continue;
    const from = attr(c.attrs, "source");
    const to = attr(c.attrs, "target");
    const a = boxes.get(from);
    const b = boxes.get(to);
    if (!a || !b) continue; // 端点が浮いているエッジは扱わない

    const wpBlock = c.body.match(/<Array\b[^>]*as="points"[^>]*>([\s\S]*?)<\/Array>/);
    const waypoints = wpBlock
      ? [...wpBlock[1].matchAll(/<mxPoint\b[^>]*\/?>/g)].map((p) => [
          Number(attr(p[0], "x") || 0),
          Number(attr(p[0], "y") || 0),
        ])
      : [];

    const pts = waypoints.length
      ? [
          attachPoint(a, waypoints[0]),
          ...waypoints,
          attachPoint(b, waypoints[waypoints.length - 1]),
        ]
      : routeOrthogonal(a, b);

    const style = parseStyle(attr(c.attrs, "style"));
    edges.push({
      id: edgeId(from, to),
      from,
      to,
      pts,
      stroke: (style.strokeColor || "#000000").toLowerCase(),
      // endArrow=none の線は矢じりを描かない (シーケンス図のライフラインなど)
      arrow: style.endArrow !== "none",
    });
  }

  return { nodes, edges };
}

export function layoutEach(beforeSrc, afterSrc) {
  return { before: parseDrawio(beforeSrc), after: parseDrawio(afterSrc) };
}
