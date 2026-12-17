// 抽出結果 (正規化グラフ) を扱う幾何ユーティリティ。ビルド時にだけ使う。
//
// 正規化グラフ:
//   { nodes: [{ id, label, x, y, w, h, fill, stroke }],   // x,y は左上
//     edges: [{ id, from, to, pts: [[x,y], ...], stroke }] }

/** 3 次ベジエ 1 区間を等間隔パラメータで刻む (端点込み) */
function sampleCubic(p0, p1, p2, p3, steps) {
  const out = [];
  for (let i = 1; i <= steps; i++) {
    const t = i / steps;
    const u = 1 - t;
    const a = u * u * u;
    const b = 3 * u * u * t;
    const c = 3 * u * t * t;
    const d = t * t * t;
    out.push([
      a * p0[0] + b * p1[0] + c * p2[0] + d * p3[0],
      a * p0[1] + b * p1[1] + c * p2[1] + d * p3[1],
    ]);
  }
  return out;
}

/**
 * 3n+1 個の制御点からなる 3 次ベジエの連なりを折れ線へ。
 * graphviz の `_draw_` op="b" も PlantUML の `M .. C ..` もこの形。
 */
export function sampleCubicChain(ctrl, perSegment = 10) {
  if (ctrl.length < 4) return ctrl.slice();
  const out = [ctrl[0]];
  for (let i = 0; i + 3 < ctrl.length; i += 3) {
    out.push(...sampleCubic(ctrl[i], ctrl[i + 1], ctrl[i + 2], ctrl[i + 3], perSegment));
  }
  return out;
}

/**
 * SVG の d 属性を折れ線へ。M / L / C (と相対版) だけを見る。
 * PlantUML が吐くのはこの範囲に収まる。
 */
export function parseSvgPath(d, perSegment = 10) {
  const tokens = d.match(/[MmLlCcHhVvZz]|-?\d*\.?\d+(?:e-?\d+)?/g) || [];
  const pts = [];
  let cur = [0, 0];
  let i = 0;
  const num = () => Number(tokens[i++]);
  while (i < tokens.length) {
    const cmd = tokens[i++];
    if (cmd === "M" || cmd === "m") {
      const x = num();
      const y = num();
      cur = cmd === "M" ? [x, y] : [cur[0] + x, cur[1] + y];
      pts.push(cur);
    } else if (cmd === "L" || cmd === "l") {
      const x = num();
      const y = num();
      cur = cmd === "L" ? [x, y] : [cur[0] + x, cur[1] + y];
      pts.push(cur);
    } else if (cmd === "C" || cmd === "c") {
      // 同じ C の後ろに制御点が続けて並ぶことがある
      while (i + 5 < tokens.length && /^-?[\d.]/.test(tokens[i])) {
        const raw = [num(), num(), num(), num(), num(), num()];
        const abs =
          cmd === "C"
            ? [
                [raw[0], raw[1]],
                [raw[2], raw[3]],
                [raw[4], raw[5]],
              ]
            : [
                [cur[0] + raw[0], cur[1] + raw[1]],
                [cur[0] + raw[2], cur[1] + raw[3]],
                [cur[0] + raw[4], cur[1] + raw[5]],
              ];
        pts.push(...sampleCubic(cur, abs[0], abs[1], abs[2], perSegment));
        cur = abs[2];
      }
    } else if (cmd === "Z" || cmd === "z") {
      break;
    } else if (/^-?[\d.]/.test(cmd)) {
      // 直前のコマンドの続き。ここでは扱わない形なので読み飛ばす
    }
  }
  return pts;
}

/**
 * 折れ線を弧長で n 等分し直す。
 *
 * **点数を揃えるのがアニメーションの肝。** 前後で点数が違う折れ線同士は
 * 点ごとに lerp できないので、両方を同じ n へ揃えてから混ぜる。
 */
export function resample(pts, n) {
  if (pts.length === 0) return [];
  if (pts.length === 1) return Array.from({ length: n }, () => pts[0].slice());

  const acc = [0];
  for (let i = 1; i < pts.length; i++) {
    acc.push(acc[i - 1] + Math.hypot(pts[i][0] - pts[i - 1][0], pts[i][1] - pts[i - 1][1]));
  }
  const total = acc[acc.length - 1];
  if (total === 0) return Array.from({ length: n }, () => pts[0].slice());

  const out = [];
  let j = 1;
  for (let k = 0; k < n; k++) {
    const target = (total * k) / (n - 1);
    while (j < pts.length - 1 && acc[j] < target) j++;
    const span = acc[j] - acc[j - 1];
    const f = span === 0 ? 0 : (target - acc[j - 1]) / span;
    out.push([
      pts[j - 1][0] + (pts[j][0] - pts[j - 1][0]) * f,
      pts[j - 1][1] + (pts[j][1] - pts[j - 1][1]) * f,
    ]);
  }
  return out;
}

export function bboxOf(graph) {
  let minX = Infinity;
  let minY = Infinity;
  let maxX = -Infinity;
  let maxY = -Infinity;
  const hit = (x, y) => {
    if (x < minX) minX = x;
    if (y < minY) minY = y;
    if (x > maxX) maxX = x;
    if (y > maxY) maxY = y;
  };
  for (const n of graph.nodes) {
    hit(n.x, n.y);
    hit(n.x + n.w, n.y + n.h);
  }
  for (const e of graph.edges) {
    for (const p of e.pts) hit(p[0], p[1]);
  }
  // 背景 (ガントの日付軸) も枠に含める。含めないと軸が画面の外へ出る
  for (const b of graph.background || []) {
    hit(b.x, b.y - (b.size || 10));
    hit(b.x + (b.size || 10) * String(b.text).length * 0.6, b.y);
  }
  if (minX === Infinity) return { x: 0, y: 0, w: 0, h: 0 };
  return { x: minX, y: minY, w: maxX - minX, h: maxY - minY };
}

export function translateGraph(graph, dx, dy) {
  return {
    ...graph,
    nodes: graph.nodes.map((n) => ({ ...n, x: n.x + dx, y: n.y + dy })),
    edges: graph.edges.map((e) => ({ ...e, pts: e.pts.map((p) => [p[0] + dx, p[1] + dy]) })),
    // 背景も一緒に動かす。忘れると軸だけ元の座標に取り残される
    background: (graph.background || []).map((b) => ({ ...b, x: b.x + dx, y: b.y + dy })),
  };
}

/**
 * 2 状態を同じキャンバスへ載せる。
 *
 * - "shared": 両方の和集合で 1 つの枠を取り、**同じ量だけ**動かす。
 *   union レイアウトのように座標が既に共通のときはこちら。動かないものは動かない。
 * - "center": 状態ごとに枠の中心を合わせる。レイアウトが状態ごとに組み直される
 *   (PlantUML など) ときはこちらのほうが「図が育った」ように見える。
 */
export function alignCanvas(before, after, mode = "shared", margin = 28) {
  if (mode === "shared") {
    const a = bboxOf(before);
    const b = bboxOf(after);
    const minX = Math.min(a.x, b.x);
    const minY = Math.min(a.y, b.y);
    const maxX = Math.max(a.x + a.w, b.x + b.w);
    const maxY = Math.max(a.y + a.h, b.y + b.h);
    return {
      before: translateGraph(before, margin - minX, margin - minY),
      after: translateGraph(after, margin - minX, margin - minY),
      width: Math.ceil(maxX - minX + margin * 2),
      height: Math.ceil(maxY - minY + margin * 2),
    };
  }

  const a = bboxOf(before);
  const b = bboxOf(after);
  const width = Math.ceil(Math.max(a.w, b.w) + margin * 2);
  const height = Math.ceil(Math.max(a.h, b.h) + margin * 2);
  const centerOn = (g, bb) =>
    translateGraph(g, (width - bb.w) / 2 - bb.x, (height - bb.h) / 2 - bb.y);
  return { before: centerOn(before, a), after: centerOn(after, b), width, height };
}

/**
 * 線分が矩形へ入る位置 (0..1)。入らなければ null。Liang–Barsky。
 */
function enterT(a, b, box) {
  const dx = b[0] - a[0];
  const dy = b[1] - a[1];
  const p = [-dx, dx, -dy, dy];
  const q = [a[0] - box.x, box.x + box.w - a[0], a[1] - box.y, box.y + box.h - a[1]];
  let t0 = 0;
  let t1 = 1;
  for (let i = 0; i < 4; i++) {
    if (p[i] === 0) {
      if (q[i] < 0) return null; // 平行で外側
    } else {
      const r = q[i] / p[i];
      if (p[i] < 0) {
        if (r > t1) return null;
        if (r > t0) t0 = r;
      } else {
        if (r < t0) return null;
        if (r < t1) t1 = r;
      }
    }
  }
  return t0;
}

function inside(box, p) {
  return p[0] >= box.x && p[0] <= box.x + box.w && p[1] >= box.y && p[1] <= box.y + box.h;
}

function lerpPt(a, b, t) {
  return [a[0] + (b[0] - a[0]) * t, a[1] + (b[1] - a[1]) * t];
}

/**
 * エッジの端を、**描画する矩形の境界**へ合わせる。
 *
 * 元の図で矢印が楕円や菱形の縁で終わっていても、こちらはそれを囲む矩形を
 * 描くので、矢じりが矩形の内側に潜って見えなくなる (ユースケース図で実際に
 * 隠れていた)。逆に届かず手前で止まることもある。どちらも境界へ寄せて直す。
 *
 * @param maxExtend 届いていないときに伸ばしてよい距離。離れすぎているものは触らない
 */
export function clipEdgesToNodes(graph, { maxExtend = 40 } = {}) {
  const byId = new Map(graph.nodes.map((n) => [n.id, n]));

  const clipTail = (pts, box) => {
    // 終端側: 箱の外にある最後の点を探し、そこから箱へ入る位置で切る
    for (let i = pts.length - 2; i >= 0; i--) {
      if (inside(box, pts[i])) continue;
      const t = enterT(pts[i], pts[i + 1], box);
      if (t === null) break;
      return [...pts.slice(0, i + 1), lerpPt(pts[i], pts[i + 1], t)];
    }
    // 全部外にある = 届いていない。最後の向きへ伸ばして境界を探す
    const a = pts[pts.length - 2];
    const b = pts[pts.length - 1];
    if (!a || inside(box, b)) return pts;
    const len = Math.hypot(b[0] - a[0], b[1] - a[1]) || 1;
    const far = [b[0] + ((b[0] - a[0]) / len) * maxExtend, b[1] + ((b[1] - a[1]) / len) * maxExtend];
    const t = enterT(b, far, box);
    if (t === null) return pts;
    return [...pts.slice(0, -1), b, lerpPt(b, far, t)];
  };

  const clipHead = (pts, box) => {
    // 始端側: 箱の中から出る位置まで切り詰める
    for (let i = 1; i < pts.length; i++) {
      if (inside(box, pts[i])) continue;
      const t = enterT(pts[i], pts[i - 1], box);
      if (t === null) break;
      return [lerpPt(pts[i], pts[i - 1], t), ...pts.slice(i)];
    }
    return pts;
  };

  return {
    ...graph,
    edges: graph.edges.map((e) => {
      let pts = e.pts;
      if (pts.length < 2) return e;
      const from = byId.get(e.from);
      const to = byId.get(e.to);
      // **装飾が付いている端は動かさない。** 継承の三角や ER の鳥の足は
      // 端点より先 (節の側) に描かれるので、線を箱の縁まで伸ばすと装飾が
      // 箱の下に潜って消える。元の図はその分を空けて線を終えている。
      const hasStart = (e.decor || []).some((d) => d.at === "start");
      const hasEnd = (e.decor || []).some((d) => d.at === "end");
      if (from && !hasStart) pts = clipHead(pts, from);
      if (to && !hasEnd && pts.length >= 2) pts = clipTail(pts, to);
      return pts === e.pts ? e : { ...e, pts };
    }),
  };
}
