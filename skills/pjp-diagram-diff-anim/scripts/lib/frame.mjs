// 1 フレーム分の SVG を組み立てる。
//
// **このファイルだけは import を書かないこと。** build-html.mjs が中身を
// そのまま <script> へ埋め込み、bake-gif.mjs は import して使う。両方が同じ
// 関数を通ることで、HTML のシークバーで見える絵と GIF のコマが一致する。
// (export 文は末尾の 1 行だけにまとめてあり、埋め込み時にそこを落とす)

// ---------------------------------------------------------------- 時間割
//
// t=0 が before、t=1 が after。3 つの局面をわずかに重ねて繋ぐ。
//   消える -> 動く -> 現れる
// 重ねないと「間」が空いて、変化が 3 回に割れて見える。
const PHASE_MOVING = {
  out: [0.0, 0.3], // 削除されたもの
  move: [0.2, 0.8], // 残ったものの移動
  in: [0.68, 1.0], // 追加されたもの
};

// 残ったものが 1px も動かないトラック (union レイアウト / drawio) 用。
// 移動に割く時間が要らないので、消えると現れるを詰める。そうしないと
// 中盤に「何も起きない間」ができて、変化が途切れて見える。
const PHASE_STATIC = {
  out: [0.0, 0.42],
  move: [0.0, 1.0],
  in: [0.38, 1.0],
};

function phasesOf(model) {
  return model.static ? PHASE_STATIC : PHASE_MOVING;
}

const HEADER_H = 76;
const HEADER_H_CAPTION = 98; // 変更の要旨を 1 行足すぶん
const PAD = 20;

/** 要旨 (caption) があるとヘッダが 1 行ぶん高くなる */
function headerHeight(model) {
  return model.caption ? HEADER_H_CAPTION : HEADER_H;
}

const ADD_FG = "#2e7d32";
const ADD_BG = "#e8f5e9";
const DEL_FG = "#c62828";
const DEL_BG = "#ffebee";
const INK = "#1f2328";
const MUTED = "#6b7280";

function clamp01(x) {
  return x < 0 ? 0 : x > 1 ? 1 : x;
}

function smoothstep(x) {
  const c = clamp01(x);
  return c * c * (3 - 2 * c);
}

function seg(t, range) {
  return smoothstep((t - range[0]) / (range[1] - range[0]));
}

function lerp(a, b, t) {
  return a + (b - a) * t;
}

function hexToRgb(h) {
  let s = String(h).replace("#", "");
  if (s.length === 3) {
    s = s
      .split("")
      .map((c) => c + c)
      .join("");
  }
  return [
    parseInt(s.slice(0, 2), 16),
    parseInt(s.slice(2, 4), 16),
    parseInt(s.slice(4, 6), 16),
  ];
}

function rgbToHex(rgb) {
  return (
    "#" +
    rgb
      .map((v) => {
        const n = Math.round(v < 0 ? 0 : v > 255 ? 255 : v);
        return n.toString(16).padStart(2, "0");
      })
      .join("")
  );
}

function mixHex(a, b, t) {
  const A = hexToRgb(a);
  const B = hexToRgb(b);
  return rgbToHex([0, 1, 2].map((i) => lerp(A[i], B[i], t)));
}

function esc(s) {
  return String(s)
    .replace(/&/g, "&amp;")
    .replace(/</g, "&lt;")
    .replace(/>/g, "&gt;");
}

function n2(v) {
  return Math.round(v * 100) / 100;
}

// ------------------------------------------------------------ 局面の名前
function phaseLabel(model, t) {
  if (t <= 0.005) return "変更前";
  if (t >= 0.995) return "変更後";
  const ph = phasesOf(model);
  if (t < ph.out[1]) return "削除されたものが消える";
  if (t < ph.in[0]) return "残ったものが移動する";
  return "追加されたものが現れる";
}

// ------------------------------------------------------------ 文字幅の目安
//
// SVG には文字幅を測る手立てが無いので概算する。全角はほぼ 1em、
// 半角はその 0.55 倍として見積もる。ヘッダが収まる最小幅を出すのに使う。
function textWidth(s, size) {
  let w = 0;
  for (const ch of String(s)) {
    w += /[　-〿぀-ヿ一-鿿＀-￯]/.test(ch) ? size : size * 0.55;
  }
  return w;
}

function chipTexts(stats) {
  return [
    `ノード +${stats.nodesAdded} / -${stats.nodesRemoved}`,
    `エッジ +${stats.edgesAdded} / -${stats.edgesRemoved}`,
  ];
}

function chipWidth(text) {
  return textWidth(text, 11) + 18;
}

/**
 * ヘッダ (タイトル + チップ) が重ならずに収まる最小のキャンバス幅。
 * 図がこれより細いときは、build 側で左右に余白を足して広げる。
 */
function headerMinWidth(model) {
  const chips = chipTexts(model.stats);
  const chipsW = chips.reduce((a, t) => a + chipWidth(t), 0) + (chips.length - 1) * 8;
  return Math.ceil(PAD * 2 + textWidth(model.title, 15) + 16 + chipsW);
}

// -------------------------------------------------------------- パス生成
function pathFrom(pts) {
  let d = `M${n2(pts[0][0])},${n2(pts[0][1])}`;
  for (let i = 1; i < pts.length; i++) {
    d += ` L${n2(pts[i][0])},${n2(pts[i][1])}`;
  }
  return d;
}

// 終端の向きへ三角形を置く。線は矢じりの根元で止める。
function arrowAt(pts, size) {
  const end = pts[pts.length - 1];
  let prev = pts[pts.length - 2];
  for (let i = pts.length - 2; i >= 0; i--) {
    if (Math.hypot(end[0] - pts[i][0], end[1] - pts[i][1]) > 0.5) {
      prev = pts[i];
      break;
    }
  }
  const dx = end[0] - prev[0];
  const dy = end[1] - prev[1];
  const len = Math.hypot(dx, dy) || 1;
  const ux = dx / len;
  const uy = dy / len;
  const base = [end[0] - ux * size, end[1] - uy * size];
  const half = size * 0.42;
  return {
    base,
    points: [
      [end[0], end[1]],
      [base[0] - uy * half, base[1] + ux * half],
      [base[0] + uy * half, base[1] - ux * half],
    ],
  };
}

// ---------------------------------------------------------------- 本体
function buildFrameSVG(model, t) {
  const ph = phasesOf(model);
  const pOut = seg(t, ph.out);
  const pMove = seg(t, ph.move);
  const pIn = seg(t, ph.in);

  const W = model.width;
  const headH = headerHeight(model);
  const H = model.height + headH;
  const out = [];

  out.push(
    `<svg xmlns="http://www.w3.org/2000/svg" width="${W}" height="${H}" ` +
      `viewBox="0 0 ${W} ${H}" font-family="Helvetica, Arial, sans-serif">`,
  );
  out.push(`<rect x="0" y="0" width="${W}" height="${H}" fill="#ffffff"/>`);

  // ---- ヘッダ
  out.push(
    `<text x="${PAD}" y="28" font-size="15" font-weight="600" fill="${INK}">${esc(model.title)}</text>`,
  );
  // 要旨があれば題の下に置き、局面の名前をその下へ送る
  const phaseY = model.caption ? 70 : 48;
  if (model.caption) {
    out.push(
      `<text x="${PAD}" y="50" font-size="12.5" fill="#374151">${esc(model.caption)}</text>`,
    );
  }
  out.push(
    `<text x="${PAD}" y="${phaseY}" font-size="12" fill="${MUTED}">${esc(phaseLabel(model, t))}</text>`,
  );

  const chips = chipTexts(model.stats);
  let cx = W - PAD;
  for (let i = chips.length - 1; i >= 0; i--) {
    const wChip = chipWidth(chips[i]);
    cx -= wChip;
    out.push(
      `<rect x="${n2(cx)}" y="16" width="${n2(wChip)}" height="24" rx="12" fill="#f3f4f6"/>`,
    );
    out.push(
      `<text x="${n2(cx + wChip / 2)}" y="32" font-size="11" text-anchor="middle" fill="${INK}">${esc(chips[i])}</text>`,
    );
    cx -= 8;
  }

  // 進捗バー
  const barY = headH - 14;
  out.push(
    `<rect x="${PAD}" y="${barY}" width="${W - PAD * 2}" height="3" rx="1.5" fill="#e5e7eb"/>`,
  );
  out.push(
    `<rect x="${PAD}" y="${barY}" width="${n2((W - PAD * 2) * clamp01(t))}" height="3" rx="1.5" fill="#3b82f6"/>`,
  );

  out.push(`<g transform="translate(0,${headH})">`);

  // ---- 背景 (ガントの日付軸など)。差分は取らず、薄く敷くだけ
  for (const bg of model.background || []) {
    out.push(
      `<text x="${n2(bg.x)}" y="${n2(bg.y)}" font-size="${n2(bg.size || 10)}" ` +
        `fill="${MUTED}" opacity="0.55">${esc(bg.text)}</text>`,
    );
  }

  // ---- エッジ (ノードの下に敷く)
  for (const e of model.edges) {
    let pts;
    let stroke;
    let opacity;
    if (e.state === "kept") {
      pts = e.pts0.map((p, i) => [
        lerp(p[0], e.pts1[i][0], pMove),
        lerp(p[1], e.pts1[i][1], pMove),
      ]);
      stroke = mixHex(e.stroke0, e.stroke1, pMove);
      opacity = 1;
    } else if (e.state === "removed") {
      pts = e.pts0;
      stroke = mixHex(e.stroke0, DEL_FG, pOut);
      opacity = 1 - pOut;
    } else {
      pts = e.pts1;
      stroke = mixHex(ADD_FG, e.stroke1, pIn);
      opacity = pIn;
    }
    if (opacity <= 0.002) continue;

    // arrow === false は矢じりを描かない線 (シーケンス図のライフラインなど)
    const withArrow = e.arrow !== false;
    const arrow = withArrow ? arrowAt(pts, 9) : null;
    const line = withArrow ? pts.slice(0, -1).concat([arrow.base]) : pts;
    out.push(
      `<path d="${pathFrom(line)}" fill="none" stroke="${stroke}" stroke-width="1.6" ` +
        `stroke-linejoin="round" stroke-linecap="round" opacity="${n2(opacity)}"/>`,
    );
    if (withArrow) {
      out.push(
        `<polygon points="${arrow.points.map((p) => `${n2(p[0])},${n2(p[1])}`).join(" ")}" ` +
          `fill="${stroke}" opacity="${n2(opacity)}"/>`,
      );
    }

    // 端に付く装飾。継承の白抜き三角、コンポジションの黒菱形、ER の鳥の足など。
    // 元の図から点の並びとして取り込んであるので、**意味を知らなくても**
    // 線の端に合わせて置き直すだけで同じ絵になる。
    const decor = e.state === "removed" ? e.decor0 : e.decor1;
    for (const d of decor || []) {
      const atStart = d.at === "start";
      const origin = atStart ? pts[0] : pts[pts.length - 1];
      const near = atStart ? pts[Math.min(1, pts.length - 1)] : pts[Math.max(0, pts.length - 2)];
      const ang = atStart
        ? Math.atan2(origin[1] - near[1], origin[0] - near[0])
        : Math.atan2(origin[1] - near[1], origin[0] - near[0]);
      const cos = Math.cos(ang);
      const sin = Math.sin(ang);
      const mapped = d.pts.map(([lx, ly]) => [
        origin[0] + lx * cos - ly * sin,
        origin[1] + lx * sin + ly * cos,
      ]);
      const pointStr = mapped.map((p) => `${n2(p[0])},${n2(p[1])}`).join(" ");
      const fill = d.filled ? stroke : "#ffffff";
      out.push(
        d.closed
          ? `<polygon points="${pointStr}" fill="${fill}" stroke="${stroke}" ` +
              `stroke-width="1.4" opacity="${n2(opacity)}"/>`
          : `<polyline points="${pointStr}" fill="none" stroke="${stroke}" ` +
              `stroke-width="1.4" opacity="${n2(opacity)}"/>`,
      );
    }

    // 線の上のラベル。シーケンス図や状態遷移図はこれが無いと読めない。
    if (e.label) {
      const mid = pts[Math.floor(pts.length / 2)];
      const lw = textWidth(e.label, 11) + 10;
      out.push(
        `<rect x="${n2(mid[0] - lw / 2)}" y="${n2(mid[1] - 8.5)}" width="${n2(lw)}" height="16" ` +
          `rx="3" fill="#ffffff" opacity="${n2(opacity * 0.92)}"/>`,
      );
      out.push(
        `<text x="${n2(mid[0])}" y="${n2(mid[1] + 3.5)}" font-size="11" text-anchor="middle" ` +
          `fill="${MUTED}" opacity="${n2(opacity)}">${esc(e.label)}</text>`,
      );
    }
  }

  // ---- ノード
  for (const nd of model.nodes) {
    let x;
    let y;
    let w;
    let h;
    let fill;
    let stroke;
    let opacity;
    let scale;
    let badge = null;

    if (nd.state === "kept") {
      x = lerp(nd.x0, nd.x1, pMove);
      y = lerp(nd.y0, nd.y1, pMove);
      w = lerp(nd.w0, nd.w1, pMove);
      h = lerp(nd.h0, nd.h1, pMove);
      fill = mixHex(nd.fill0, nd.fill1, pMove);
      stroke = mixHex(nd.stroke0, nd.stroke1, pMove);
      opacity = 1;
      scale = 1;
    } else if (nd.state === "removed") {
      x = nd.x0;
      y = nd.y0;
      w = nd.w0;
      h = nd.h0;
      fill = mixHex(nd.fill0, DEL_BG, pOut);
      stroke = mixHex(nd.stroke0, DEL_FG, pOut);
      opacity = 1 - pOut;
      scale = 1 - 0.12 * pOut;
      badge = { sign: "−", color: DEL_FG };
    } else {
      x = nd.x1;
      y = nd.y1;
      w = nd.w1;
      h = nd.h1;
      fill = mixHex(ADD_BG, nd.fill1, pIn);
      stroke = mixHex(ADD_FG, nd.stroke1, pIn);
      opacity = pIn;
      scale = 0.88 + 0.12 * pIn;
      badge = { sign: "+", color: ADD_FG };
    }
    if (opacity <= 0.002) continue;

    const mx = x + w / 2;
    const my = y + h / 2;
    out.push(
      `<g opacity="${n2(opacity)}" transform="translate(${n2(mx)},${n2(my)}) scale(${n2(scale)}) translate(${n2(-mx)},${n2(-my)})">`,
    );
    // **元の輪郭があればそれを描く。** 丸・菱形・楕円・3D 箱を角丸矩形で
    // 代用すると、アクティビティ図の開始 ● が四角になってしまう。
    // 0..1 で持っているので、箱が伸び縮みしても付いてくる。
    const outline = nd.state === "removed" ? nd.shapes0 : nd.shapes1;
    if (outline && outline.length > 0) {
      // 各図形の色も、ノードと同じ規則で追加/削除の色へ寄せる
      const tint = (c, bg) => {
        if (!c || c === "none") return "none";
        if (nd.state === "removed") return mixHex(c, bg, pOut);
        if (nd.state === "added") return mixHex(bg, c, pIn);
        return c;
      };
      for (const sh of outline) {
        const sf = tint(sh.fill, nd.state === "added" ? ADD_BG : DEL_BG);
        const ss = tint(sh.stroke, nd.state === "added" ? ADD_FG : DEL_FG);
        if (sh.rx) {
          // 角丸の矩形は点の並びにすると角が立つので、矩形のまま描く
          const us = sh.pts.map((p) => p[0]);
          const vs = sh.pts.map((p) => p[1]);
          const rx0 = x + Math.min(...us) * w;
          const ry0 = y + Math.min(...vs) * h;
          out.push(
            `<rect x="${n2(rx0)}" y="${n2(ry0)}" ` +
              `width="${n2((Math.max(...us) - Math.min(...us)) * w)}" ` +
              `height="${n2((Math.max(...vs) - Math.min(...vs)) * h)}" rx="${n2(sh.rx)}" ` +
              `fill="${sf}" stroke="${ss}" stroke-width="1.6"/>`,
          );
          continue;
        }
        const pointStr = sh.pts
          .map(([u, v]) => `${n2(x + u * w)},${n2(y + v * h)}`)
          .join(" ");
        out.push(
          sh.closed
            ? `<polygon points="${pointStr}" fill="${sf}" stroke="${ss}" stroke-width="1.6"/>`
            : `<polyline points="${pointStr}" fill="none" stroke="${ss}" stroke-width="1.6"/>`,
        );
      }
    } else {
      out.push(
        `<rect x="${n2(x)}" y="${n2(y)}" width="${n2(w)}" height="${n2(h)}" rx="6" ` +
          `fill="${fill}" stroke="${stroke}" stroke-width="1.6"/>`,
      );
    }
    // クラス図やオブジェクト図は 1 つの箱に複数行入る。改行で分けて中央へ積む。
    const drawLabel = (text, textOpacity, dy = 0) => {
      if (textOpacity <= 0.002) return;
      const lines = String(text).split("\n").filter((l) => l !== "");
      if (lines.length === 0) return;
      // **箱に入りきらないラベルは字を縮める。** 抽出元によっては箱より広い
      // ラベルが来る (ユースケース図の actor など)。はみ出すより、小さくても
      // 収まっているほうがまし。下限は 9px。
      // **複数行は左寄せ。** ER 図の属性やクラスのメンバ、JSON の値のように
      // 行が並ぶものは、中央揃えだと桁が揃わず読みにくい。元の図もそう描かれる。
      const multi = lines.length > 1;
      const pad = 9;
      const BASE = 13;
      const room = Math.max(w - (multi ? pad * 2 : 8), 8);
      const widest = Math.max(...lines.map((l) => textWidth(l, BASE)));
      const size = widest > room ? Math.max(9, (BASE * room) / widest) : BASE;
      const lineH = size + 2;
      const top = my - ((lines.length - 1) * lineH) / 2 + size * 0.35 + dy;
      const tx = multi ? x + pad : mx;
      const anchor = multi ? "start" : "middle";
      lines.forEach((ln, li) => {
        out.push(
          `<text x="${n2(tx)}" y="${n2(top + li * lineH)}" font-size="${n2(size)}" ` +
            `text-anchor="${anchor}" fill="${INK}" opacity="${n2(textOpacity)}">${esc(ln)}</text>`,
        );
      });
    };

    // **区画ごとに 1 つのテキストボックスとして置く。**
    // クラス図の箱は「名前 / 属性 / メソッド」に分かれている。仕切り線を
    // 飾りとして描くだけだと、文字が箱全体の中央に固まったまま線だけが
    // 横切って見える。区画の帯の中に収める。
    const comps =
      nd.state === "removed" ? nd.compartments0 : nd.compartments1 || nd.compartments0;
    const lines =
      nd.state === "kept" && nd.memberLines
        ? nd.memberLines
        : (nd.state === "removed" ? nd.lines0 : nd.lines1 || nd.lines0) || [];

    if (comps && comps.length > 0 && lines.length > 0) {
      const BASE = 13;
      const pad = 9;
      const room = Math.max(w - pad * 2, 8);
      const widest = Math.max(...lines.map((l) => textWidth(l.text, BASE)), 1);
      const size = widest > room ? Math.max(9, (BASE * room) / widest) : BASE;
      const lineH = size + 2;

      comps.forEach((c, ci) => {
        const mine = lines.filter((l) => (l.comp ?? 0) === ci);
        if (mine.length === 0) return;
        const bandTop = y + c.top * h;
        const bandH = (c.bottom - c.top) * h;
        // 区画に 1 行だけなら中央、複数なら左寄せ (元の図もそう組まれている)
        // 飾り (アイコンや可視性の点) の右から始める
        const leftEdge = x + Math.max(pad, (c.inset || 0) * w + 8);
        const rightEdge = x + w - pad;
        const single = mine.length === 1;
        // 1 行だけなら「飾りを除いた残りの幅」の中央へ。箱全体の中央にすると
        // 飾りに被る (クラス名が (C) アイコンに重なっていた)
        const tx = single ? (leftEdge + rightEdge) / 2 : leftEdge;
        const anchor = single ? "middle" : "start";
        const top = bandTop + bandH / 2 - ((mine.length - 1) * lineH) / 2 + size * 0.35;
        mine.forEach((l, li) => {
          const st = l.state || "kept";
          const opacity = st === "added" ? pMove : st === "removed" ? 1 - pMove : 1;
          if (opacity <= 0.02) return;
          const color = st === "added" ? ADD_FG : st === "removed" ? DEL_FG : INK;
          out.push(
            `<text x="${n2(tx)}" y="${n2(top + li * lineH)}" font-size="${n2(size)}" ` +
              `text-anchor="${anchor}" fill="${color}" opacity="${n2(opacity)}">${esc(l.text)}</text>`,
          );
        });
      });
      out.push("</g>");
      continue;
    }

    // 区画が無い箱で、中身の行だけが変わったとき (アコーディオン)
    if (nd.state === "kept" && nd.memberLines) {
      const pad = 9;
      const BASE = 13;
      const room = Math.max(w - pad * 2, 8);
      const widest = Math.max(...nd.memberLines.map((l) => textWidth(l.text, BASE)), 1);
      const size = widest > room ? Math.max(9, (BASE * room) / widest) : BASE;
      const lineH = size + 2;
      const weightOf = (st) => (st === "kept" ? 1 : st === "removed" ? 1 - pMove : pMove);
      const total = nd.memberLines.reduce((acc, l) => acc + weightOf(l.state), 0);
      let cursor = my - (total * lineH) / 2;
      for (const line of nd.memberLines) {
        const wt = weightOf(line.state);
        if (wt > 0.02) {
          const color =
            line.state === "added" ? ADD_FG : line.state === "removed" ? DEL_FG : INK;
          out.push(
            `<text x="${n2(x + pad)}" y="${n2(cursor + (wt * lineH) / 2 + size * 0.35)}" ` +
              `font-size="${n2(size)}" text-anchor="start" fill="${color}" ` +
              `opacity="${n2(wt)}">${esc(line.text)}</text>`,
          );
        }
        cursor += wt * lineH;
      }
      out.push("</g>");
      continue;
    }

    // 名前が変わった (リネームを対応表で繋いだ) ノードは、ラベルも混ぜる。
    // そうしないと「同じもの」と判定した瞬間に変化が絵から消える。
    const renamed = nd.state === "kept" && nd.label0 !== undefined && nd.label0 !== nd.label1;
    if (renamed) {
      // 真上に重ねると濁って読めないので、上下へずらしながら入れ替える
      const slide = 7;
      drawLabel(nd.label0, 1 - pMove, -slide * pMove);
      drawLabel(nd.label1, pMove, slide * (1 - pMove));
    } else {
      drawLabel(nd.label, 1);
    }
    if (badge) {
      out.push(
        `<circle cx="${n2(x + w)}" cy="${n2(y)}" r="9" fill="#ffffff" stroke="${badge.color}" stroke-width="1.6"/>`,
      );
      out.push(
        `<text x="${n2(x + w)}" y="${n2(y + 4.5)}" font-size="13" font-weight="700" ` +
          `text-anchor="middle" fill="${badge.color}">${badge.sign}</text>`,
      );
    }
    out.push("</g>");
  }

  out.push("</g></svg>");
  return out.join("");
}

export { buildFrameSVG, HEADER_H, headerHeight, headerMinWidth, phaseLabel };
