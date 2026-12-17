// バラバラの線分から「どのノードとどのノードが繋がっているか」を復元する。
//
// **1 本の線 = 1 本のエッジ、とは限らない。** WBS のような木は
//
//     プロジェクト
//          │            ← 親から 1 本下りて
//   ┌──────┼──────┐     ← 横棒が走り (バス)
//   │      │      │     ← そこから各子へ下りる
//  設計   実装  テスト
//
// という形で描かれる。線分ごとに端点を見ると、横棒の両端がたまたま
// 設計 と テスト の近くにあるので「設計 → テスト」という嘘のエッジができる
// (実際にできていた)。
//
// そこで線分を繋いで網にし、ノードに触れている点どうしが網の上で繋がって
// いるかを見る。T 字の交点で線分を割るのが肝で、これをやらないと
// 「親から下りた線」と「横棒」が別々の連結成分になる。

const SNAP = 1; // 座標を丸める桁 (小数第 1 位)

function key(p) {
  return `${p[0].toFixed(SNAP)},${p[1].toFixed(SNAP)}`;
}

function dist(a, b) {
  return Math.hypot(a[0] - b[0], a[1] - b[1]);
}

/** 点が線分の上に (ほぼ) 乗っているか。端点そのものは除く。 */
function onSegment(p, a, b, eps = 1.2) {
  const vx = b[0] - a[0];
  const vy = b[1] - a[1];
  const len2 = vx * vx + vy * vy;
  if (len2 === 0) return false;
  const t = ((p[0] - a[0]) * vx + (p[1] - a[1]) * vy) / len2;
  if (t <= 0.01 || t >= 0.99) return false;
  const px = a[0] + vx * t;
  const py = a[1] + vy * t;
  return Math.hypot(p[0] - px, p[1] - py) <= eps;
}

/**
 * 点がノードのどの辺に触れているか。
 *
 * 木の親子はこれで決まる。**親は下 (または右) から線を出し、子は上 (または左) で
 * 受ける。** 上下の木も左右の木も同じ規則で扱える。座標の大小 (一番上が親) では
 * 左右に伸びる木を取り違える (マインドマップで実際に向きが逆になった)。
 */
export function attachSide(box, p) {
  const d = {
    top: Math.abs(p[1] - box.y),
    bottom: Math.abs(p[1] - (box.y + box.h)),
    left: Math.abs(p[0] - box.x),
    right: Math.abs(p[0] - (box.x + box.w)),
  };
  return Object.keys(d).reduce((a, b) => (d[b] < d[a] ? b : a));
}

function boxDistance(box, p) {
  const dx = Math.max(box.x - p[0], 0, p[0] - (box.x + box.w));
  const dy = Math.max(box.y - p[1], 0, p[1] - (box.y + box.h));
  return Math.hypot(dx, dy);
}

/**
 * @param polylines  折れ線の配列 (線分 1 本でもよい)
 * @param nodes      { id, x, y, w, h } の配列
 * @param opts.attach 点がノードに「触れている」と見なす距離
 * @returns [{ from, to, pts }]
 */
export function resolveConnectors(polylines, nodes, { attach = 12 } = {}) {
  // ---- 線分に展開する
  let segs = [];
  for (const pl of polylines) {
    for (let i = 0; i + 1 < pl.length; i++) {
      if (dist(pl[i], pl[i + 1]) > 0.5) segs.push([pl[i], pl[i + 1]]);
    }
  }
  if (segs.length === 0) return [];

  // ---- T 字の交点で割る。これをやらないと網が繋がらない
  const points = [];
  for (const s of segs) points.push(s[0], s[1]);
  for (let round = 0; round < 2; round++) {
    const next = [];
    for (const [a, b] of segs) {
      const cuts = points
        .filter((p) => onSegment(p, a, b))
        .sort((p, q) => dist(a, p) - dist(a, q));
      let cur = a;
      for (const c of cuts) {
        if (dist(cur, c) > 0.5) next.push([cur, c]);
        cur = c;
      }
      if (dist(cur, b) > 0.5) next.push([cur, b]);
    }
    segs = next;
  }

  // ---- 網を作る
  const adj = new Map(); // key -> Set(key)
  const coord = new Map(); // key -> [x, y]
  const link = (p, q) => {
    const kp = key(p);
    const kq = key(q);
    coord.set(kp, p);
    coord.set(kq, q);
    if (!adj.has(kp)) adj.set(kp, new Set());
    if (!adj.has(kq)) adj.set(kq, new Set());
    adj.get(kp).add(kq);
    adj.get(kq).add(kp);
  };
  for (const [a, b] of segs) link(a, b);

  // ---- どの点がどのノードに触れているか
  const nodeAt = new Map(); // key -> node
  for (const [k, p] of coord) {
    let best = null;
    let bestD = attach;
    for (const n of nodes) {
      const d = boxDistance(n, p);
      if (d < bestD) {
        bestD = d;
        best = n;
      }
    }
    if (best) nodeAt.set(k, best);
  }

  // ---- 連結成分ごとに、触れているノードを集める
  const seen = new Set();
  const edges = [];
  for (const start of adj.keys()) {
    if (seen.has(start)) continue;
    const comp = [];
    const stack = [start];
    seen.add(start);
    while (stack.length) {
      const k = stack.pop();
      comp.push(k);
      for (const nb of adj.get(k)) {
        if (!seen.has(nb)) {
          seen.add(nb);
          stack.push(nb);
        }
      }
    }

    // ノードごとに 1 点だけ代表を取る。
    //
    // **一番近い点を選ぶこと。** 最初に見つかった点で決めると、幹が箱の脇を
    // 通っているときに幹の上の点を掴んでしまい、箱へ入る短い枝が経路から
    // 落ちる (WBS で 実装 -> API の線が箱の 10px 手前で止まっていた)。
    const best = new Map(); // node.id -> { key, dist }
    for (const k of comp) {
      const n = nodeAt.get(k);
      if (!n) continue;
      const d = boxDistance(n, coord.get(k));
      const cur = best.get(n.id);
      if (!cur || d < cur.dist) best.set(n.id, { key: k, dist: d });
    }
    const attachments = new Map([...best].map(([id, v]) => [id, v.key]));
    if (attachments.size < 2) continue;

    // **親を決める。** 線を「出している」側 (下辺か右辺から出る) が親、
    // 「受けている」側 (上辺か左辺で受ける) が子。上下の木も左右の木も
    // これで揃う。
    const byId = new Map(nodes.map((n) => [n.id, n]));
    const outgoing = [...attachments.entries()].filter(([id, k]) =>
      ["bottom", "right"].includes(attachSide(byId.get(id), coord.get(k))),
    );
    const ordered = [...attachments.keys()].sort((a, b) => {
      const na = byId.get(a);
      const nb = byId.get(b);
      return na.y - nb.y || na.x - nb.x;
    });
    // 出している側がちょうど 1 つならそれが親。曖昧なら座標の順に倒す。
    const parent = outgoing.length === 1 ? outgoing[0][0] : ordered[0];
    const ids = [parent, ...ordered.filter((id) => id !== parent)];

    for (const child of ids.slice(1)) {
      const pts = shortestPath(adj, coord, attachments.get(parent), attachments.get(child));
      if (pts) edges.push({ from: parent, to: child, pts });
    }
  }

  return edges;
}

function shortestPath(adj, coord, fromKey, toKey) {
  const prev = new Map([[fromKey, null]]);
  const queue = [fromKey];
  while (queue.length) {
    const k = queue.shift();
    if (k === toKey) break;
    for (const nb of adj.get(k)) {
      if (!prev.has(nb)) {
        prev.set(nb, k);
        queue.push(nb);
      }
    }
  }
  if (!prev.has(toKey)) return null;
  const out = [];
  for (let k = toKey; k !== null; k = prev.get(k)) out.push(coord.get(k));
  return out.reverse();
}
