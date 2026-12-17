// 差分の結果を機械可読で吐く。
//
// **決定論的な部分に、自分の怪しさを申告させる**のがこのファイルの役目。
// 抽出器は id が一致するかどうかしか見ないので、「リネームされただけなのに
// 削除 + 追加になった」といった取りこぼしを自分では直せない。代わりに
// 「怪しい」と言っておき、判断はエージェント (や人) に渡す。
//
// 判断した結果は mapping.json として戻ってきて、次の実行で効く。

function norm(s) {
  return String(s || "")
    .toLowerCase()
    .replace(/\s+/g, "");
}

function bigrams(s) {
  if (s.length === 0) return new Set();
  if (s.length === 1) return new Set([s]);
  const out = new Set();
  for (let i = 0; i + 1 < s.length; i++) out.add(s.slice(i, i + 2));
  return out;
}

/**
 * 2 つのラベルの近さ (0〜1)。文字 2-gram の Dice 係数。
 * 日本語でもそのまま効くので、形態素解析のような重い道具は要らない。
 */
export function similarity(a, b) {
  const x = norm(a);
  const y = norm(b);
  if (x === y) return x === "" ? 0 : 1;
  const A = bigrams(x);
  const B = bigrams(y);
  if (A.size === 0 || B.size === 0) return 0;
  let hit = 0;
  for (const g of A) if (B.has(g)) hit += 1;
  return (2 * hit) / (A.size + B.size);
}

const RENAME_MIN = 0.3; // これ未満は無関係と見なす
const RENAME_MAX_PAIRS = 8;
const MOVED_RATIO_WARN = 0.7;
const MANY_NODES = 40;

function movedRatio(model) {
  const kept = model.nodes.filter((n) => n.state === "kept");
  if (kept.length === 0) return 0;
  const moved = kept.filter(
    (n) => Math.abs(n.x0 - n.x1) > 0.5 || Math.abs(n.y0 - n.y1) > 0.5,
  ).length;
  return moved / kept.length;
}

function renameCandidates(model) {
  const removed = model.nodes.filter((n) => n.state === "removed");
  const added = model.nodes.filter((n) => n.state === "added");
  const pairs = [];
  for (const r of removed) {
    for (const a of added) {
      const s = similarity(r.label, a.label);
      if (s >= RENAME_MIN) {
        pairs.push({
          removedId: r.id,
          removedLabel: r.label,
          addedId: a.id,
          addedLabel: a.label,
          similarity: Math.round(s * 100) / 100,
        });
      }
    }
  }
  return pairs.sort((x, y) => y.similarity - x.similarity).slice(0, RENAME_MAX_PAIRS);
}

/**
 * @param model  buildModel() の結果
 * @param meta   { mode, before, after, mappingApplied, unusedMappingKeys }
 */
export function buildReport(model, meta = {}) {
  const s = model.stats;
  const suspicions = [];

  if (
    s.nodesAdded === 0 &&
    s.nodesRemoved === 0 &&
    s.edgesAdded === 0 &&
    s.edgesRemoved === 0 &&
    !s.nodesRelabeled
  ) {
    suspicions.push({
      kind: "no-diff",
      message:
        "追加も削除も 0 件。本当に変わっていないのか、リビジョンやパスの指定を間違えているのかを確かめること。",
    });
  }

  if (meta.mode === "rough") {
    suspicions.push({
      kind: "rough-mode",
      message:
        "SVG に突合の手がかりが無く、テキストの中身をキーにした。ラベルを書き換えていると別物として出る。",
    });
  }

  if (s.nodesRelabeled) {
    suspicions.push({
      kind: "relabeled",
      count: s.nodesRelabeled,
      message:
        "同じものとして繋がれたが名前が変わったノードがある。アニメーションではラベルが混ざって切り替わる。対応表が正しいか確かめること。",
    });
  }

  if (meta.droppedUnlabeled) {
    suspicions.push({
      kind: "dropped-unlabeled",
      count: meta.droppedUnlabeled,
      message:
        "ラベルの無い図形を捨てている。アクティビティ図の開始/終了の丸や合流の菱形のように、構造上意味があるものかもしれない。絵を見て欠けていたら --keep-unlabeled を付けて作り直すこと。",
    });
  }

  const renames = renameCandidates(model);
  if (renames.length > 0) {
    suspicions.push({
      kind: "possible-rename",
      message:
        "削除されたものと追加されたものにラベルの近い組がある。同じものをリネームしただけなら mapping.nodes で繋ぐこと。",
      candidates: renames,
    });
  } else if (s.nodesRemoved > 0 && s.nodesRemoved === s.nodesAdded) {
    suspicions.push({
      kind: "paired-add-remove",
      message:
        "削除と追加が同数。ラベルは似ていないが、作り直しで id が変わっただけの可能性がある。両方のソースを読んで確かめること。",
    });
  }

  const ratio = movedRatio(model);
  if (ratio > MOVED_RATIO_WARN) {
    suspicions.push({
      kind: "everything-moved",
      movedRatio: Math.round(ratio * 100) / 100,
      message:
        "残ったノードのほとんどが動いている。レイアウトが組み直されているので、差分ではなく引っ越しの絵になりやすい。align を変えるか、座標を固定できる形式を検討すること。",
    });
  }

  // 空ラベルは rough モードでだけ疑う。precise では状態遷移図の始点 ● / 終点 ◉ の
  // ように、ラベルが無くて当たり前の要素がある。
  const empty = meta.mode === "rough" ? model.nodes.filter((n) => !String(n.label || "").trim()) : [];
  if (empty.length > 0) {
    suspicions.push({
      kind: "empty-label",
      count: empty.length,
      ids: empty.map((n) => n.id).slice(0, 10),
      message: "ラベルの無いノードがある。装飾の図形を拾っている可能性が高い。mapping.ignore で外せる。",
    });
  }

  if (model.nodes.length > MANY_NODES) {
    suspicions.push({
      kind: "many-nodes",
      count: model.nodes.length,
      message: "ノードが多すぎる。軸の目盛などを拾っている可能性がある。",
    });
  }

  if (meta.unusedMappingKeys?.length) {
    suspicions.push({
      kind: "unused-mapping",
      keys: meta.unusedMappingKeys,
      message: "対応表に、どの要素にも当たらないキーがある。id の書き間違いを疑うこと。",
    });
  }

  return {
    title: model.title,
    mode: meta.mode || "unknown",
    before: meta.before,
    after: meta.after,
    mappingApplied: Boolean(meta.mappingApplied),
    canvas: { width: model.width, height: model.height },
    static: model.static,
    movedRatio: Math.round(ratio * 100) / 100,
    stats: s,
    suspicions,
    nodes: model.nodes.map((n) => ({ id: n.id, label: n.label, state: n.state })),
    edges: model.edges.map((e) => ({
      id: e.id,
      from: e.from,
      to: e.to,
      state: e.state,
      label: e.label || "",
    })),
  };
}
