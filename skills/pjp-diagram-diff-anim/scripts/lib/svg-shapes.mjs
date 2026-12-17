// SVG の図形とテキストから外接矩形を取る。
//
// PlantUML の図種によって、1 つの要素が rect だったり ellipse だったり
// polygon (配置図の 3D 箱) だったり path (database の円柱) だったりする。
// **どれが来ても外接矩形が取れる**ようにしておかないと、図種ごとに
// 抽出器が枝分かれしてしまう。

const NUM = /-?\d*\.?\d+(?:e-?\d+)?/g;

export function attrOf(tagText, name) {
  const m = tagText.match(new RegExp(`\\b${name}="([^"]*)"`));
  return m ? m[1] : null;
}

function num(tagText, name, fallback = null) {
  const v = attrOf(tagText, name);
  if (v === null) return fallback;
  const n = Number(v);
  return Number.isFinite(n) ? n : fallback;
}

/** points="1,2,3,4" も points="1,2 3,4" も同じに読む */
function pointPairs(text) {
  const nums = (text || "").match(NUM);
  if (!nums) return [];
  const out = [];
  for (let i = 0; i + 1 < nums.length; i += 2) out.push([Number(nums[i]), Number(nums[i + 1])]);
  return out;
}

/**
 * d 属性から通過点を拾う。外接矩形が欲しいだけなので、曲線は
 * 制御点ごと含めてよい (常に実際の曲線を含む矩形になる)。
 * 円弧 (A) だけは rx/ry/回転/フラグが混ざるので、終点だけを取る。
 */
function pathPoints(d) {
  const tokens = (d || "").match(/[MmLlHhVvCcSsQqTtAaZz]|-?\d*\.?\d+(?:e-?\d+)?/g) || [];
  const pts = [];
  let cur = [0, 0];
  let i = 0;
  const take = () => Number(tokens[i++]);
  const push = (p) => {
    cur = p;
    pts.push(p);
  };
  while (i < tokens.length) {
    const cmd = tokens[i++];
    const rel = cmd === cmd.toLowerCase();
    const base = () => (rel ? cur : [0, 0]);
    switch (cmd.toUpperCase()) {
      case "M":
      case "L":
      case "T":
        while (i + 1 < tokens.length + 1 && /^-?[\d.]/.test(tokens[i] ?? "")) {
          const b = base();
          push([b[0] + take(), b[1] + take()]);
        }
        break;
      case "H":
        while (/^-?[\d.]/.test(tokens[i] ?? "")) push([base()[0] + take(), cur[1]]);
        break;
      case "V":
        while (/^-?[\d.]/.test(tokens[i] ?? "")) push([cur[0], base()[1] + take()]);
        break;
      case "C":
        while (/^-?[\d.]/.test(tokens[i] ?? "")) {
          const b = base();
          for (let k = 0; k < 3; k++) push([b[0] + take(), b[1] + take()]);
        }
        break;
      case "S":
      case "Q":
        while (/^-?[\d.]/.test(tokens[i] ?? "")) {
          const b = base();
          for (let k = 0; k < 2; k++) push([b[0] + take(), b[1] + take()]);
        }
        break;
      case "A":
        while (/^-?[\d.]/.test(tokens[i] ?? "")) {
          const b = base();
          take(); // rx
          take(); // ry
          take(); // x軸回転
          take(); // large-arc
          take(); // sweep
          push([b[0] + take(), b[1] + take()]);
        }
        break;
      default:
        break; // Z など
    }
  }
  return pts;
}

function fromPoints(pts) {
  if (pts.length === 0) return null;
  let minX = Infinity;
  let minY = Infinity;
  let maxX = -Infinity;
  let maxY = -Infinity;
  for (const [x, y] of pts) {
    if (x < minX) minX = x;
    if (y < minY) minY = y;
    if (x > maxX) maxX = x;
    if (y > maxY) maxY = y;
  }
  return { x: minX, y: minY, w: maxX - minX, h: maxY - minY };
}

/** 1 つの図形タグから外接矩形。取れなければ null。 */
export function shapeBBox(tag, tagText) {
  switch (tag) {
    case "rect": {
      const x = num(tagText, "x", 0);
      const y = num(tagText, "y", 0);
      const w = num(tagText, "width");
      const h = num(tagText, "height");
      return w === null || h === null ? null : { x, y, w, h };
    }
    case "ellipse": {
      const cx = num(tagText, "cx");
      const cy = num(tagText, "cy");
      const rx = num(tagText, "rx");
      const ry = num(tagText, "ry");
      if ([cx, cy, rx, ry].some((v) => v === null)) return null;
      return { x: cx - rx, y: cy - ry, w: rx * 2, h: ry * 2 };
    }
    case "circle": {
      const cx = num(tagText, "cx");
      const cy = num(tagText, "cy");
      const r = num(tagText, "r");
      if ([cx, cy, r].some((v) => v === null)) return null;
      return { x: cx - r, y: cy - r, w: r * 2, h: r * 2 };
    }
    case "polygon":
    case "polyline":
      return fromPoints(pointPairs(attrOf(tagText, "points")));
    case "path":
      return fromPoints(pathPoints(attrOf(tagText, "d")));
    case "line": {
      const x1 = num(tagText, "x1");
      const y1 = num(tagText, "y1");
      const x2 = num(tagText, "x2");
      const y2 = num(tagText, "y2");
      if ([x1, y1, x2, y2].some((v) => v === null)) return null;
      return fromPoints([
        [x1, y1],
        [x2, y2],
      ]);
    }
    case "path": {
      const pts = pathPoints(attrOf(tagText, "d"));
      if (pts.length < 2) return null;
      return { pts, closed: /[Zz]\s*$/.test(attrOf(tagText, "d") || "") };
    }
    default:
      return null;
  }
}

export const SHAPE_RE = /<(rect|ellipse|circle|polygon|polyline|path|line)\b[^>]*?\/?>/g;

/** 断片に含まれる図形をすべて拾う */
export function shapesIn(fragment) {
  const out = [];
  for (const m of fragment.matchAll(SHAPE_RE)) {
    const bbox = shapeBBox(m[1], m[0]);
    if (bbox) out.push({ tag: m[1], text: m[0], bbox, index: m.index });
  }
  return out;
}

export function unionBBox(boxes) {
  const pts = [];
  for (const b of boxes) {
    pts.push([b.x, b.y], [b.x + b.w, b.y + b.h]);
  }
  return fromPoints(pts);
}

const TEXT_RE = /<text\b([^>]*)>([\s\S]*?)<\/text>/g;

export function unescapeXml(s) {
  return String(s)
    .replace(/&#(\d+);/g, (_, d) => String.fromCodePoint(Number(d)))
    .replace(/&#x([0-9a-fA-F]+);/g, (_, h) => String.fromCodePoint(parseInt(h, 16)))
    .replace(/&lt;/g, "<")
    .replace(/&gt;/g, ">")
    .replace(/&quot;/g, '"')
    .replace(/&#39;/g, "'")
    .replace(/&amp;/g, "&");
}

/**
 * テキストとその外接矩形。PlantUML は textLength を必ず付けてくるので、
 * 幅を推定せずに済む。y はベースラインなので font-size から上下へ伸ばす。
 */
export function textsIn(fragment) {
  const out = [];
  for (const m of fragment.matchAll(TEXT_RE)) {
    const attrs = m[1];
    const label = unescapeXml(m[2]).trim();
    if (!label) continue;
    const x = num(attrs, "x", 0);
    const y = num(attrs, "y", 0);
    const size = num(attrs, "font-size", 12);
    const len = num(attrs, "textLength", label.length * size * 0.6);
    out.push({
      label,
      bbox: { x, y: y - size * 0.85, w: len, h: size * 1.15 },
      index: m.index,
    });
  }
  return out;
}

export function contains(box, px, py) {
  return px >= box.x && px <= box.x + box.w && py >= box.y && py <= box.y + box.h;
}

export function area(box) {
  return box.w * box.h;
}

/**
 * `<g>` を入れ子を数えながら取り出す。
 *
 * **非貪欲な `<g ...>([\s\S]*?)</g>` は使えない。** PlantUML はクラス図の
 * メンバ可視性アイコンなどを `<g data-visibility-modifier>` として入れ子にする
 * ので、最初の `</g>` で切れて中身が丸ごと落ちる (実際にクラス名しか
 * 取れていなかった)。
 *
 * 入れ子の g も含めて全部返す。呼ぶ側が attrs で絞る。
 */
export function groupsOf(svg) {
  const out = [];
  const open = /<g\b([^>]*)>/g;
  let m;
  while ((m = open.exec(svg)) !== null) {
    const bodyStart = m.index + m[0].length;
    const token = /<g\b[^>]*>|<\/g>/g;
    token.lastIndex = bodyStart;
    let depth = 1;
    let bodyEnd = -1;
    let t;
    while ((t = token.exec(svg)) !== null) {
      if (t[0] === "</g>") {
        depth -= 1;
        if (depth === 0) {
          bodyEnd = t.index;
          break;
        }
      } else {
        depth += 1;
      }
    }
    if (bodyEnd < 0) continue;
    out.push({ attrs: m[1], body: svg.slice(bodyStart, bodyEnd) });
  }
  return out;
}

/**
 * 図形を点の並びへ。装飾 (矢じり・菱形・鳥の足) をそのまま持ち回るために使う。
 * 楕円は 16 角形で近似する。
 * @returns { pts, closed } / 取れなければ null
 */
export function shapePoints(tag, tagText) {
  const num = (name, fb = 0) => {
    const v = attrOf(tagText, name);
    const n = Number(v);
    return Number.isFinite(n) ? n : fb;
  };
  switch (tag) {
    case "line":
      return { pts: [[num("x1"), num("y1")], [num("x2"), num("y2")]], closed: false };
    case "polygon":
    case "polyline": {
      const nums = (attrOf(tagText, "points") || "").match(NUM) || [];
      const pts = [];
      for (let i = 0; i + 1 < nums.length; i += 2) pts.push([Number(nums[i]), Number(nums[i + 1])]);
      return pts.length ? { pts, closed: tag === "polygon" } : null;
    }
    case "rect": {
      const x = num("x");
      const y = num("y");
      const w = num("width");
      const h = num("height");
      return { pts: [[x, y], [x + w, y], [x + w, y + h], [x, y + h]], closed: true };
    }
    case "ellipse":
    case "circle": {
      const cx = num("cx");
      const cy = num("cy");
      const rx = tag === "circle" ? num("r") : num("rx");
      const ry = tag === "circle" ? num("r") : num("ry");
      if (!rx || !ry) return null;
      const pts = [];
      for (let i = 0; i < 16; i++) {
        const a = (i / 16) * Math.PI * 2;
        pts.push([cx + rx * Math.cos(a), cy + ry * Math.sin(a)]);
      }
      return { pts, closed: true };
    }
    default:
      return null;
  }
}

/**
 * 図形の輪郭を、箱に対する 0..1 の座標へ正規化して持つ。
 *
 * 正規化グラフは外接矩形しか持っていなかったので、丸も菱形も楕円も
 * 角丸矩形として描かれていた (アクティビティ図の開始 ● が四角になる)。
 * 輪郭を持ち回れば、**意味を知らなくても**元の形が出せる。
 * 0..1 で持つのは、箱が伸び縮みしても付いてくるようにするため。
 */
export function normalizeShapes(shapes, box) {
  if (!box || box.w <= 0 || box.h <= 0) return [];
  const out = [];
  for (const s of shapes) {
    const sp = shapePoints(s.tag, s.text);
    if (!sp || sp.pts.length < 2) continue;
    // 角丸の矩形は角丸のまま描けるように半径を覚えておく (点の並びにすると角が立つ)
    const rx = s.tag === "rect" ? Number(attrOf(s.text, "rx")) : 0;
    out.push({
      pts: sp.pts.map(([x, y]) => [(x - box.x) / box.w, (y - box.y) / box.h]),
      closed: sp.closed,
      ...(Number.isFinite(rx) && rx > 0 ? { rx } : {}),
      fill: (attrOf(s.text, "fill") || "none").toLowerCase().slice(0, 7),
      stroke: (() => {
        const st = (attrOf(s.text, "style") || "").match(/stroke:\s*(#[0-9a-fA-F]{3,8})/);
        if (st) return st[1].slice(0, 7).toLowerCase();
        const a = attrOf(s.text, "stroke");
        return a && a.startsWith("#") ? a.slice(0, 7).toLowerCase() : "#000000";
      })(),
    });
  }
  return out;
}
