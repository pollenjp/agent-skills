// PlantUML から正規化グラフを取り出す。2 つのモードを持つ。
//
//   precise … SVG に <g class="entity" data-qualified-name="..."> があるとき。
//             alias が突合キーになるので正確。コンポーネント / クラス /
//             状態遷移 / 配置 / ユースケース / ER(IE) / Archimate がこれ。
//   rough   … hook が無い図種 (アクティビティ / ガント / MindMap / WBS /
//             JSON / Salt など) 向けの当てずっぽう。**テキストの中身**を
//             キーにし、それを囲む図形を箱として使う。同名の要素が複数ある図や
//             ラベルを書き換えた図では壊れる。それでも「一応出る」ことを
//             優先している。
//
// **id="entNNNN" は使わない。** 宣言順の連番なので、行を 1 つ足しただけで
// 全部ずれる。data-qualified-name と id="<from>-to-<to>" は alias 由来で安定する。

import { execFileSync } from "node:child_process";
import { parseSvgPath } from "./geom.mjs";
import { edgeId } from "./diff.mjs";
import { resolveConnectors } from "./connectors.mjs";
import { TREE_TYPES, applySequenceIds, applyTreePaths, diagramType } from "./per-type.mjs";
import {
  area,
  attrOf,
  contains,
  groupsOf,
  normalizeShapes,
  shapePoints,
  shapesIn,
  textsIn,
  unionBBox,
} from "./svg-shapes.mjs";

export function renderSvg(source) {
  return execFileSync("plantuml", ["-charset", "UTF-8", "-tsvg", "-pipe"], {
    input: source,
    encoding: "utf8",
    maxBuffer: 32 * 1024 * 1024,
  });
}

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

function extendEnd(pts, by) {
  if (pts.length < 2) return;
  const a = pts[pts.length - 2];
  const b = pts[pts.length - 1];
  const len = Math.hypot(b[0] - a[0], b[1] - a[1]) || 1;
  pts[pts.length - 1] = [b[0] + ((b[0] - a[0]) / len) * by, b[1] + ((b[1] - a[1]) / len) * by];
}

/** 左右に余白を足した矩形 */
function padX(box, by) {
  return { x: box.x - by, y: box.y, w: box.w + by * 2, h: box.h };
}

function canvasOf(svg) {
  const vb = attrOf(svg.slice(0, 800), "viewBox");
  if (!vb) return null;
  const n = vb.split(/[\s,]+/).map(Number);
  return n.length === 4 ? { x: n[0], y: n[1], w: n[2], h: n[3] } : null;
}

/**
 * 箱を横切る仕切り線から**区画**を割り出し、各行をどの区画に属するか決める。
 *
 * クラス図の箱は「名前 / 属性 / メソッド」の 3 区画に分かれている。仕切り線を
 * ただの飾りとして描くと、文字は箱全体の中央に固まったまま線だけが横切って
 * 見える。**区画ごとに 1 つのテキストボックスとして置く**のが正しい。
 *
 * 座標は箱に対する 0..1。箱が伸び縮みしても区画の比率は保たれる。
 */
function findCompartments(shapes, texts, box) {
  if (!box || box.h <= 0) return null;
  const cuts = shapes
    .filter(
      (s) =>
        s.tag === "line" &&
        s.bbox.h <= 1.5 && // 水平
        s.bbox.w >= box.w * 0.8 && // 箱をほぼ横切る
        s.bbox.y > box.y + 1 &&
        s.bbox.y < box.y + box.h - 1,
    )
    .map((s) => (s.bbox.y - box.y) / box.h)
    .sort((a, b) => a - b);
  if (cuts.length === 0) return null;

  const bounds = [0, ...cuts, 1];
  const comps = [];
  for (let i = 0; i + 1 < bounds.length; i++) {
    const top = bounds[i];
    const bottom = bounds[i + 1];
    // その区画の左側にある小さな飾り (クラスの (C) アイコン、可視性の点) を
    // 避けて字下げする。避けないと文字と重なる。
    let inset = 0;
    for (const sh of shapes) {
      if (sh.tag === "line" || sh.bbox.w > box.w * 0.4) continue;
      const cy = (sh.bbox.y + sh.bbox.h / 2 - box.y) / box.h;
      if (cy < top || cy > bottom) continue;
      const right = (sh.bbox.x + sh.bbox.w - box.x) / box.w;
      if (right < 0.5) inset = Math.max(inset, right);
    }
    comps.push({ top, bottom, inset });
  }
  const compOf = (t) => {
    const v = (t.bbox.y + t.bbox.h / 2 - box.y) / box.h;
    for (let i = 0; i < comps.length; i++) {
      if (v < comps[i].bottom || i === comps.length - 1) return i;
    }
    return 0;
  };
  return { comps, compOf };
}

/**
 * その `<g>` が要素か。`entity` のほかに `start_entity` / `end_entity` も含める。
 * `\bentity\b` では拾えない (直前が "_" なので語境界にならない)。
 */
function isEntityClass(attrs) {
  return (attrOf(attrs, "class") || "")
    .split(/\s+/)
    .some((c) => /(^|_)entity$/.test(c));
}

/**
 * 線の端に付く装飾 (継承の白抜き三角、コンポジションの黒菱形、ER の鳥の足) を
 * **そのまま取り込む。**
 *
 * `data-link-type` を読んで自前で描き分ける手もあるが、それだと図種と記法の
 * 数だけ実装が要る。ER の crowfoot は属性からは多重度まで判らないので、
 * どのみち幾何を読むことになる。図形を点の並びで持ち回り、線の端に合わせて
 * 回転・平行移動するだけなら、**意味を知らなくても同じ絵が出る。**
 *
 * 端の向きを x 軸とする局所座標で持つので、線が動いても付いてくる。
 */
function captureDecorations(body, mainPath, pts) {
  const head = pts[0];
  const tail = pts[pts.length - 1];
  const angleAt = (a, b) => Math.atan2(b[1] - a[1], b[0] - a[0]);
  const startAngle = angleAt(pts[Math.min(1, pts.length - 1)], head);
  const endAngle = angleAt(pts[Math.max(0, pts.length - 2)], tail);

  const out = [];
  for (const m of body.matchAll(SHAPE_TAG_RE)) {
    if (m[0] === mainPath) continue;
    const sp = shapePoints(m[1], m[0]);
    if (!sp || sp.pts.length < 2) continue;

    const cx = sp.pts.reduce((a, p) => a + p[0], 0) / sp.pts.length;
    const cy = sp.pts.reduce((a, p) => a + p[1], 0) / sp.pts.length;
    const dHead = Math.hypot(cx - head[0], cy - head[1]);
    const dTail = Math.hypot(cx - tail[0], cy - tail[1]);
    const at = dHead < dTail ? "start" : "end";
    const origin = at === "start" ? head : tail;
    const ang = at === "start" ? startAngle : endAngle;
    const cos = Math.cos(-ang);
    const sin = Math.sin(-ang);

    out.push({
      at,
      closed: sp.closed,
      // 塗りが none なら白抜き (継承の三角、集約の菱形)
      filled: (attrOf(m[0], "fill") || "none") !== "none",
      fill: (attrOf(m[0], "fill") || "none").toLowerCase(),
      pts: sp.pts.map(([x, y]) => {
        const dx = x - origin[0];
        const dy = y - origin[1];
        return [dx * cos - dy * sin, dx * sin + dy * cos];
      }),
    });
  }
  return out;
}

const SHAPE_TAG_RE = /<(rect|ellipse|circle|polygon|polyline|line)\b[^>]*?\/?>/g;

/** PlantUML が始点 ● / 終点 ◉ に振る擬似的な名前。ラベルとしては出さない */
const PSEUDO_NODE = /^\.(start|end)\.$/;

// ------------------------------------------------------------- precise
function parsePrecise(svg) {
  const groups = groupsOf(svg);
  const nodes = [];
  // 状態遷移図の始点 ● は class="start_entity"、終点 ◉ は "end_entity"。
  // \bentity\b では拾えない (直前が "_" なので語境界にならない)。
  // 拾わないと「どこから始まってどこで終わるか」が絵から消える。
  const aliasOfUid = new Map();
  for (const g of groups) {
    if (!isEntityClass(g.attrs)) continue;
    const id = attrOf(g.attrs, "data-qualified-name");
    if (!id) continue;
    const uid = attrOf(g.attrs, "id");
    if (uid) aliasOfUid.set(uid, id);
    const body = g.body;
    const shapes = shapesIn(body);
    if (shapes.length === 0) continue;
    // 一番大きい図形をその要素の「外枠」と見なし、色はそこから取る
    const primary = shapes.reduce((a, b) => (area(b.bbox) >= area(a.bbox) ? b : a));
    const texts = textsIn(body);
    // **テキストの矩形も囲む。** ユースケース図の actor は棒人間 (丸と線) の
    // 下にラベルが置かれるので、図形だけで囲むとラベルが枠からはみ出す。
    // ぴったりだと窮屈なので左右に余白を足す。
    const box = unionBBox([...shapes.map((s) => s.bbox), ...texts.map((t) => padX(t.bbox, 6))]);
    const comp = findCompartments(shapes, texts, box);
    const labels = texts.map((t) => t.label);
    nodes.push({
      id,
      label: labels.join("\n") || (PSEUDO_NODE.test(id) ? "" : id),
      // 箱の中の行。クラス図やオブジェクト図は「箱は残ったが中身が変わった」が
      // 起きるので、行単位で差分を取れるように並びのまま持っておく。
      members: labels,
      // 各行がどの区画に属するか / 区画の位置 (無ければ null)
      memberComps: comp ? texts.map((t) => comp.compOf(t)) : null,
      compartments: comp ? comp.comps : null,
      x: box.x,
      y: box.y,
      w: box.w,
      h: box.h,
      fill: fillOf(primary.text),
      stroke: strokeOf(primary.text),
      // 元の輪郭。丸も菱形も 3D 箱も、これがあれば同じ形で描ける
      shapes: normalizeShapes(shapes, box),
    });
  }

  const known = nodes.map((n) => n.id);
  // エッジの id の形は図種で変わる。矢印は "<a>-to-<b>"、ER(IE) の crowfoot は
  // "<a>-<b>"。alias に "-" が入りうるので、既知の id の組で総当たりする。
  const splitEdgeId = (raw) => {
    for (const a of known) {
      for (const b of known) {
        if (raw === `${a}-to-${b}` || raw === `${a}-${b}`) return [a, b];
      }
    }
    return null;
  };

  // エッジは <g class="link"> の中に、経路の path とラベルの text が入っている。
  // ラベルを拾うために、path を直に走査せずグループ単位で見る。
  const edges = [];
  const seen = new Set();
  const addEdge = (pathTag, labelTexts, knownPair = null, groupBody = null) => {
    const d = attrOf(pathTag, "d");
    if (!d) return;
    const pair = knownPair || splitEdgeId(attrOf(pathTag, "id") || "");
    if (!pair) return;
    const pts = parseSvgPath(d);
    if (pts.length < 2) return;
    const decor = groupBody ? captureDecorations(groupBody, pathTag, pts) : [];
    // 装飾があるなら、こちらで矢じりを描かないので伸ばさない。
    // 無いときだけ、矢じりの根元で終わっている分を先端まで伸ばす。
    if (decor.length === 0) extendEnd(pts, 5);
    const id = edgeId(pair[0], pair[1]);
    if (seen.has(id)) return;
    seen.add(id);
    edges.push({
      id,
      from: pair[0],
      to: pair[1],
      pts,
      stroke: strokeOf(pathTag),
      label: labelTexts.join(" "),
      decor,
      // 装飾を持つ線には自前の矢じりを足さない (二重になる)
      arrow: decor.length === 0,
    });
  };

  for (const g of groups) {
    if (!/class="[^"]*\blink\b[^"]*"/.test(g.attrs)) continue;
    const labels = textsIn(g.body).map((t) => t.label);
    // **端点は data-entity-1/2 から引く。** path の id は綴りが違うことがある
    // (始点は data-qualified-name が ".start." なのに id は "*start*-to-idle")。
    const a = aliasOfUid.get(attrOf(g.attrs, "data-entity-1"));
    const b = aliasOfUid.get(attrOf(g.attrs, "data-entity-2"));
    for (const p of g.body.matchAll(/<path\b[^>]*\/>/g)) {
      if (a && b) addEdge(p[0], labels, [a, b], g.body);
      else addEdge(p[0], labels, null, g.body);
    }
  }
  // link グループを持たない図種のために、素の path も拾っておく
  for (const p of svg.matchAll(/<path\b[^>]*\/>/g)) addEdge(p[0], []);

  return { nodes, edges };
}

// --------------------------------------------------------------- rough
/** 点と線分の距離。頂点だけを見ると、長い線の中ほどのラベルを取り逃がす。 */
function pointToSegment(px, py, [ax, ay], [bx, by]) {
  const vx = bx - ax;
  const vy = by - ay;
  const len2 = vx * vx + vy * vy;
  if (len2 === 0) return Math.hypot(px - ax, py - ay);
  let t = ((px - ax) * vx + (py - ay) * vy) / len2;
  t = t < 0 ? 0 : t > 1 ? 1 : t;
  return Math.hypot(px - (ax + vx * t), py - (ay + vy * t));
}

/** b が a の内側に完全に入っているか (同一は除く) */
function strictlyContains(a, b) {
  return (
    b.x >= a.x - 0.5 &&
    b.y >= a.y - 0.5 &&
    b.x + b.w <= a.x + a.w + 0.5 &&
    b.y + b.h <= a.y + a.h + 0.5 &&
    area(b) < area(a) - 1
  );
}

/** その図形自身と、その中に入れ子になっている図形 */
function nestedIn(all, host) {
  return [host, ...all.filter((s) => s !== host && strictlyContains(host.bbox, s.bbox))];
}

function sameBox(a, b, eps = 1.5) {
  return (
    Math.abs(a.x - b.x) < eps &&
    Math.abs(a.y - b.y) < eps &&
    Math.abs(a.w - b.w) < eps &&
    Math.abs(a.h - b.h) < eps
  );
}

// 矢じりと本物の図形を大きさで分ける。PlantUML の矢じりは 8x10 程度、
// 開始/終了の丸や合流の菱形は 20x20 以上ある。
const MIN_UNLABELED_SIDE = 10;
const MIN_UNLABELED_AREA = 100;

function isStructuralShape(s) {
  const b = s.bbox;
  return Math.min(b.w, b.h) >= MIN_UNLABELED_SIDE && area(b) >= MIN_UNLABELED_AREA;
}

function parseRough(svg, { keepUnlabeled = false } = {}) {
  const canvas = canvasOf(svg);
  const all = shapesIn(svg).filter((s) => {
    // 背景いっぱいの矩形は要素ではない
    if (!canvas) return true;
    return area(s.bbox) < area(canvas) * 0.8;
  });
  const texts = textsIn(svg);

  // テキストごとに、それを含む一番小さい図形を探す
  const byShape = new Map();
  const orphanTexts = [];
  for (const t of texts) {
    const cx = t.bbox.x + t.bbox.w / 2;
    const cy = t.bbox.y + t.bbox.h / 2;
    const holders = all.filter((s) => contains(s.bbox, cx, cy) && area(s.bbox) > 0);
    if (holders.length === 0) {
      orphanTexts.push(t);
      continue;
    }
    const holder = holders.reduce((a, b) => (area(b.bbox) < area(a.bbox) ? b : a));
    if (!byShape.has(holder.index)) byShape.set(holder.index, { shape: holder, texts: [] });
    byShape.get(holder.index).texts.push(t);
  }

  const nodes = [];
  const consumed = new Set();
  const used = new Map(); // ラベルの重複に連番を振る
  const keyFor = (label) => {
    const n = (used.get(label) || 0) + 1;
    used.set(label, n);
    return n === 1 ? label : `${label}#${n}`;
  };

  const placed = [];
  for (const { shape, texts: ts } of byShape.values()) {
    // 塗りと枠で同じ矩形が 2 枚重なることがある (ガントのバーなど)
    if (placed.some((b) => sameBox(b, shape.bbox))) continue;
    placed.push(shape.bbox);
    consumed.add(shape.index);
    const label = ts
      .sort((a, b) => a.bbox.y - b.bbox.y || a.bbox.x - b.bbox.x)
      .map((t) => t.label)
      .join("\n");
    nodes.push({
      id: keyFor(label),
      label,
      x: shape.bbox.x,
      y: shape.bbox.y,
      w: shape.bbox.w,
      h: shape.bbox.h,
      fill: fillOf(shape.text),
      stroke: strokeOf(shape.text, "#8a8a8a"),
      shapes: normalizeShapes(nestedIn(all, shape), shape.bbox),
    });
  }

  // ガントの日付軸のように、要素ではないが**目盛として意味がある**テキストは
  // 背景として残す (差分は取らない)。捨てるとバーがどれだけずれたのか読めない。
  const background =
    diagramType(svg) === "GANTT"
      ? orphanTexts.map((t) => ({
          x: t.bbox.x,
          y: t.bbox.y + t.bbox.h * 0.8,
          size: t.bbox.h / 1.15,
          text: t.label,
        }))
      : [];

  // **図形に囲まれていないテキストは、基本は捨てる。** 軸の目盛 (ガントの
  // 日付)、エッジのラベル、タイトルなどが該当し、拾うとノイズにしかならない
  // (ガントでは日付だけで 17 個のノードになった)。
  //
  // ただし図形が 1 つも取れなかったときだけは拾う。サンキー図やタイミング図の
  // ように「文字は出るが箱が無い」図種で、何も出ないよりはましなため。
  if (nodes.length === 0) {
    for (const t of orphanTexts) {
      nodes.push({
        id: keyFor(t.label),
        label: t.label,
        x: t.bbox.x,
        y: t.bbox.y,
        w: t.bbox.w,
        h: t.bbox.h,
        fill: "#ffffff",
        stroke: "#c9ced6",
      });
    }
  }

  // **ラベルの無い図形をどうするか。**
  //
  // 既定では捨てる。アクティビティ図の開始/終了の丸や合流の菱形のように
  // 構造上意味があるものも一緒に落ちるが、装飾なのか要素なのかは機械には
  // 判らない。keepUnlabeled が立っていれば拾う (矢じりは大きさで弾く)。
  //
  // id は「タグ + 出てきた順」なので弱い。要素が前に挿入されるとずれる。
  // それでも「開始と終了が消えている絵」よりはましという判断。
  const structural = all.filter(
    (s) => !consumed.has(s.index) && s.tag !== "line" && s.tag !== "path" && isStructuralShape(s),
  );
  // **入れ子は 1 つの節にまとめる。** 終了 ◉ は外側の丸と内側の丸の 2 つで
  // できているので、別々のノードにすると内側にまで「+」バッジが付く。
  const unlabeled = structural.filter(
    (s) => !structural.some((o) => o !== s && strictlyContains(o.bbox, s.bbox)),
  );
  const droppedUnlabeled = unlabeled.length;
  if (keepUnlabeled) {
    const seq = new Map();
    for (const s of unlabeled) {
      const n = (seq.get(s.tag) || 0) + 1;
      seq.set(s.tag, n);
      consumed.add(s.index);
      const parts = nestedIn(structural, s);
      for (const q of parts) consumed.add(q.index);
      nodes.push({
        id: `«${s.tag}»#${n}`,
        label: "",
        x: s.bbox.x,
        y: s.bbox.y,
        w: s.bbox.w,
        h: s.bbox.h,
        fill: fillOf(s.text, "#3c4149"),
        stroke: strokeOf(s.text, "#3c4149"),
        shapes: normalizeShapes(parts, s.bbox),
      });
    }
  }

  // ---- 残った線からエッジを復元する
  //
  // **1 本の線 = 1 本のエッジではない。** WBS のような木は「親から 1 本下りて、
  // 横棒が走り、そこから各子へ下りる」形で描かれるので、線分ごとに端点を見ると
  // 横棒の両端がたまたま近いノードどうしを繋いでしまう (設計 → テスト という
  // 嘘のエッジが実際にできていた)。線分を繋いで網にしてから辿る。
  const connectorShapes = all.filter(
    (s) => !consumed.has(s.index) && (s.tag === "line" || s.tag === "path"),
  );
  const polylines = connectorShapes.map((s) =>
    s.tag === "line"
      ? [
          [Number(attrOf(s.text, "x1")), Number(attrOf(s.text, "y1"))],
          [Number(attrOf(s.text, "x2")), Number(attrOf(s.text, "y2"))],
        ]
      : parseSvgPath(attrOf(s.text, "d") || ""),
  ).filter((pl) => pl.length >= 2 && pl.every((pt) => pt.every(Number.isFinite)));

  // 矢じり。**無い図種もある** (WBS の木にはひとつも無い) ので、
  // 実際に矢じりが置かれている端だけ矢印を描く。
  const arrowHeads = all
    .filter((s) => !consumed.has(s.index) && s.tag === "polygon" && !isStructuralShape(s))
    .map((s) => [s.bbox.x + s.bbox.w / 2, s.bbox.y + s.bbox.h / 2]);
  const hasArrowNear = (p) => arrowHeads.some((a) => Math.hypot(a[0] - p[0], a[1] - p[1]) <= 14);

  const stroke = connectorShapes.length ? strokeOf(connectorShapes[0].text, "#8a8a8a") : "#8a8a8a";
  const seen = new Set();
  const edges = [];
  for (const e of resolveConnectors(polylines, nodes)) {
    const id = edgeId(e.from, e.to);
    if (seen.has(id)) continue;
    seen.add(id);
    edges.push({
      id,
      from: e.from,
      to: e.to,
      pts: e.pts,
      stroke,
      arrow: hasArrowNear(e.pts[e.pts.length - 1]),
    });
  }

  // 囲まれていないテキストのうち、線のすぐ脇にあるものはエッジのラベル。
  // アクティビティ図の yes / no がこれにあたる。距離は線分で測る
  // (頂点だけ見ると、長い線の中ほどに置かれたラベルを取り逃がす)。
  const LABEL_NEAR = 20;
  for (const t of orphanTexts) {
    const cx = t.bbox.x + t.bbox.w / 2;
    const cy = t.bbox.y + t.bbox.h / 2;
    let best = null;
    let bestD = LABEL_NEAR;
    for (const e of edges) {
      if (e.label) continue;
      for (let i = 0; i + 1 < e.pts.length; i++) {
        const d = pointToSegment(cx, cy, e.pts[i], e.pts[i + 1]);
        if (d < bestD) {
          bestD = d;
          best = e;
        }
      }
    }
    if (best) best.label = t.label;
  }

  return { nodes, edges, background, droppedUnlabeled };
}

/**
 * hook があれば precise、無ければ rough。どちらのモードで読んだかを
 * mode に載せて返す (カタログで「正確 / 当てずっぽう」を出し分けるため)。
 */
export function parsePlantumlSvg(svg, opts = {}) {
  const type = diagramType(svg);
  const precise = parsePrecise(svg);
  if (precise.nodes.length > 0) {
    return { ...precise, mode: "precise", type, droppedUnlabeled: 0 };
  }
  let graph = { ...parseRough(svg, opts), mode: "rough", type };
  // 木と判っている図種は、ラベルではなくルートからのパスを id にする
  if (TREE_TYPES.has(type)) graph = { ...applyTreePaths(graph), mode: "rough", type };
  return graph;
}

/** 既に描画済みの SVG から。カタログのように 2 度描きたくない場面用。 */
export function layoutFromSvg(beforeSvg, afterSvg, opts = {}) {
  let before = parsePlantumlSvg(beforeSvg, opts);
  let after = parsePlantumlSvg(afterSvg, opts);

  // 流れの図は、ラベルではなく並び順で突合する (2 つのグラフが揃って初めて
  // できるので、ここで当てる)
  if (before.type === "ACTIVITY" && after.type === "ACTIVITY") {
    const aligned = applySequenceIds(before, after);
    before = { ...before, ...aligned.before };
    after = { ...after, ...aligned.after };
  }

  return {
    before,
    after,
    mode: before.mode === "precise" && after.mode === "precise" ? "precise" : "rough",
    // ラベルが無いという理由で落とした図形の数 (keepUnlabeled を勧めるため)
    droppedUnlabeled: Math.max(before.droppedUnlabeled || 0, after.droppedUnlabeled || 0),
  };
}

export function layoutEach(beforeSrc, afterSrc, opts = {}) {
  return layoutFromSvg(renderSvg(beforeSrc), renderSvg(afterSrc), opts);
}
