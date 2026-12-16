// シーケンス図だけは専用の抽出器を使う。
//
// **メッセージは集合ではなく順序列**なので、id での突合ができない。
// PlantUML が振る id="msg1", "msg2" は並び順の連番で、1 本挿入しただけで
// 全部ずれる。そこで (送信元, 送信先, 本文) をキーにした **LCS (最長共通
// 部分列)** で並びを対応づける。テキストの diff と同じ考え方。
//
// 引き換えに、この図種は**レイアウトが元から安定している**。実測すると、
// メッセージを 1 本挿入しても participant の x はほぼ動かず、挿入点より下の
// メッセージだけが縦に押し下がる。アーキテクチャ図より差分アニメに向く。

import { parseSvgPath } from "./geom.mjs";
import { renderSvg } from "./extract-puml.mjs";
import { attrOf, groupsOf, shapesIn, textsIn, unionBBox, area } from "./svg-shapes.mjs";
import { alignedIds, lcsPairs } from "./lcs.mjs";

const LIFELINE_STROKE = "#b9c0ca";

function strokeOf(tagText, fallback = "#000000") {
  const styled = (attrOf(tagText, "style") || "").match(/stroke:\s*(#[0-9a-fA-F]{3,8})/);
  if (styled) return styled[1].slice(0, 7).toLowerCase();
  const attr = attrOf(tagText, "stroke");
  return attr && attr.startsWith("#") ? attr.slice(0, 7).toLowerCase() : fallback;
}

function fillOf(tagText, fallback = "#ffffff") {
  const f = attrOf(tagText, "fill");
  if (!f || f === "none") return fallback;
  return f.startsWith("#") ? f.slice(0, 7).toLowerCase() : fallback;
}

function pointsOfShape(s) {
  if (s.tag === "line") {
    return [
      [Number(attrOf(s.text, "x1")), Number(attrOf(s.text, "y1"))],
      [Number(attrOf(s.text, "x2")), Number(attrOf(s.text, "y2"))],
    ];
  }
  if (s.tag === "path") return parseSvgPath(attrOf(s.text, "d") || "");
  return [];
}

function groupBox(body) {
  const shapes = shapesIn(body);
  if (shapes.length === 0) return null;
  const primary = shapes.reduce((a, b) => (area(b.bbox) >= area(a.bbox) ? b : a));
  // 図形だけで囲むと、図形の外に置かれたラベルがはみ出す (extract-puml.mjs と同じ)
  const texts = textsIn(body);
  const padX = (b, by) => ({ x: b.x - by, y: b.y, w: b.w + by * 2, h: b.h });
  return {
    box: unionBBox([...shapes.map((s) => s.bbox), ...texts.map((t) => padX(t.bbox, 6))]),
    primary,
  };
}

/** participant の箱 (上下) と、そのライフライン */
function parseParticipants(svg) {
  const heads = [];
  const tails = [];
  const lifelines = [];
  const aliasOfUid = new Map();

  for (const g of groupsOf(svg)) {
    const attrs = g.attrs;
    const cls = attrOf(attrs, "class") || "";
    const body = g.body;
    const alias = attrOf(attrs, "data-qualified-name");
    const uid = attrOf(attrs, "data-entity-uid");
    if (!alias) continue;
    if (uid) aliasOfUid.set(uid, alias);

    if (cls.includes("participant-head") || cls.includes("participant-tail")) {
      const g = groupBox(body);
      if (!g) continue;
      const label = textsIn(body).map((t) => t.label).join("\n") || alias;
      const isHead = cls.includes("participant-head");
      (isHead ? heads : tails).push({
        id: isHead ? alias : `tail:${alias}`,
        label,
        x: g.box.x,
        y: g.box.y,
        w: g.box.w,
        h: g.box.h,
        fill: fillOf(g.primary.text),
        stroke: strokeOf(g.primary.text),
      });
    } else if (cls.includes("participant-lifeline")) {
      const shapes = shapesIn(body);
      const pts = shapes.flatMap(pointsOfShape).filter((p) => p.every(Number.isFinite));
      if (pts.length >= 2) {
        lifelines.push({
          id: `life:${alias}`,
          from: alias,
          to: `tail:${alias}`,
          pts: [pts[0], pts[pts.length - 1]],
          stroke: LIFELINE_STROKE,
          arrow: false,
        });
      }
    }
  }
  return { heads, tails, lifelines, aliasOfUid };
}

function parseMessages(svg, aliasOfUid) {
  const out = [];
  for (const g of groupsOf(svg)) {
    if (!/class="[^"]*\bmessage\b[^"]*"/.test(g.attrs)) continue;
    const attrs = g.attrs;
    const body = g.body;
    const from = aliasOfUid.get(attrOf(attrs, "data-entity-1")) || attrOf(attrs, "data-entity-1");
    const to = aliasOfUid.get(attrOf(attrs, "data-entity-2")) || attrOf(attrs, "data-entity-2");
    const shapes = shapesIn(body).filter((s) => s.tag === "line" || s.tag === "path");
    const pts = shapes.flatMap(pointsOfShape).filter((p) => p.every(Number.isFinite));
    if (pts.length < 2) continue;
    const label = textsIn(body).map((t) => t.label).join(" ");
    out.push({
      from,
      to,
      label,
      pts,
      stroke: strokeOf(shapes[0].text),
      key: `${from}|${to}|${label}`,
    });
  }
  return out;
}

/** LCS の対応を使って、前後で一致する id を振る */
function assignMessageIds(beforeMsgs, afterMsgs) {
  const { beforeIds, afterIds } = alignedIds(beforeMsgs, afterMsgs, (m) => m.key, "msg");
  return { beforeId: beforeIds, afterId: afterIds };
}

function toGraph(svg, msgs, ids) {
  const { heads, tails, lifelines } = parseParticipants(svg);
  return {
    nodes: [...heads, ...tails],
    edges: [
      ...lifelines,
      ...msgs.map((m, i) => ({
        id: ids[i],
        from: m.from,
        to: m.to,
        pts: m.pts,
        stroke: m.stroke,
        label: m.label,
      })),
    ],
  };
}

/** SVG に class="message" と participant-head があればシーケンス図 */
export function isSequenceSvg(svg) {
  return svg.includes('class="message"') && svg.includes("participant-head");
}

export function layoutFromSvg(beforeSvg, afterSvg) {
  const beforeParts = parseParticipants(beforeSvg);
  const afterParts = parseParticipants(afterSvg);
  const beforeMsgs = parseMessages(beforeSvg, beforeParts.aliasOfUid);
  const afterMsgs = parseMessages(afterSvg, afterParts.aliasOfUid);
  const ids = assignMessageIds(beforeMsgs, afterMsgs);
  return {
    before: toGraph(beforeSvg, beforeMsgs, ids.beforeId),
    after: toGraph(afterSvg, afterMsgs, ids.afterId),
    mode: "precise",
  };
}

export function layoutEach(beforeSrc, afterSrc) {
  return layoutFromSvg(renderSvg(beforeSrc), renderSvg(afterSrc));
}

// テストや他モジュールが従来どおり参照できるように残す
export { lcsPairs };
