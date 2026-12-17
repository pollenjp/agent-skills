// 純粋な計算部分だけを見る。図が「きれいか」は目視 (out/*/stills/*.png) の役目。
//
//   node --test tools/test.mjs
//
// 外部コマンド (dot / plantuml) を叩く層はここでは検査しない。実際に走らせる
// tools/animate.sh のほうが確実で、失敗すれば必ず止まるため。

import { test } from "node:test";
import assert from "node:assert/strict";

import { resample, parseSvgPath, sampleCubicChain, alignCanvas, bboxOf } from "./lib/geom.mjs";
import { buildModel, edgeId, widenTo } from "./lib/diff.mjs";
import { parseDrawio } from "./lib/extract-drawio.mjs";
import { buildFrameSVG, headerMinWidth } from "./lib/frame.mjs";
import { findDrawioExport } from "./lib/native.mjs";

test("resample: 指定した点数になり、両端は動かない", () => {
  const line = [
    [0, 0],
    [10, 0],
    [10, 10],
  ];
  const out = resample(line, 5);
  assert.equal(out.length, 5);
  assert.deepEqual(out[0], [0, 0]);
  assert.deepEqual(out[4], [10, 10]);
});

test("resample: 直線を等間隔に割る", () => {
  const out = resample(
    [
      [0, 0],
      [100, 0],
    ],
    3,
  );
  assert.deepEqual(out[1], [50, 0]);
});

test("resample: 長さ 0 の折れ線でも点数を満たす", () => {
  const out = resample(
    [
      [7, 7],
      [7, 7],
    ],
    4,
  );
  assert.equal(out.length, 4);
  assert.deepEqual(out[3], [7, 7]);
});

test("resample: 点数が違う 2 本を揃えると点ごとに混ぜられる", () => {
  const a = resample(
    [
      [0, 0],
      [10, 0],
    ],
    16,
  );
  const b = resample(
    [
      [0, 0],
      [5, 5],
      [10, 10],
      [10, 20],
    ],
    16,
  );
  assert.equal(a.length, b.length);
});

test("parseSvgPath: M と C を読んで端点を保つ", () => {
  const pts = parseSvgPath("M10,20 C10,30 10,40 10,50");
  assert.deepEqual(pts[0], [10, 20]);
  assert.deepEqual(pts[pts.length - 1], [10, 50]);
});

test("sampleCubicChain: 制御点が 4 未満ならそのまま返す", () => {
  const pts = [
    [0, 0],
    [1, 1],
  ];
  assert.deepEqual(sampleCubicChain(pts), pts);
});

test("edgeId: 形式によらず同じ形", () => {
  assert.equal(edgeId("api", "db"), "api->db");
});

// ---------------------------------------------------------------- drawio
const DRAWIO_BEFORE = `<mxfile><diagram><mxGraphModel><root>
<mxCell id="0"/><mxCell id="1" parent="0"/>
<mxCell id="api" value="API" vertex="1" parent="1" style="fillColor=#dae8fc;strokeColor=#6c8ebf;">
  <mxGeometry x="100" y="0" width="100" height="50" as="geometry"/></mxCell>
<mxCell id="db" value="DB" vertex="1" parent="1" style="fillColor=#d5e8d4;strokeColor=#82b366;">
  <mxGeometry x="100" y="200" width="100" height="50" as="geometry"/></mxCell>
<mxCell id="old" value="Old" vertex="1" parent="1" style="fillColor=#f5f5f5;strokeColor=#999999;">
  <mxGeometry x="400" y="100" width="100" height="50" as="geometry"/></mxCell>
<mxCell id="e1" edge="1" parent="1" source="api" target="db" style="strokeColor=#8a8a8a;">
  <mxGeometry relative="1" as="geometry"/></mxCell>
</root></mxGraphModel></diagram></mxfile>`;

const DRAWIO_AFTER = `<mxfile><diagram><mxGraphModel><root>
<mxCell id="0"/><mxCell id="1" parent="0"/>
<mxCell id="api" value="API" vertex="1" parent="1" style="fillColor=#dae8fc;strokeColor=#6c8ebf;">
  <mxGeometry x="100" y="0" width="100" height="50" as="geometry"/></mxCell>
<mxCell id="db" value="DB" vertex="1" parent="1" style="fillColor=#d5e8d4;strokeColor=#82b366;">
  <mxGeometry x="100" y="200" width="100" height="50" as="geometry"/></mxCell>
<mxCell id="cache" value="Cache" vertex="1" parent="1" style="fillColor=#ffe6cc;strokeColor=#d79b00;">
  <mxGeometry x="100" y="100" width="100" height="50" as="geometry"/></mxCell>
<mxCell id="e1" edge="1" parent="1" source="api" target="cache" style="strokeColor=#8a8a8a;">
  <mxGeometry relative="1" as="geometry"/></mxCell>
<mxCell id="e2" edge="1" parent="1" source="cache" target="db" style="strokeColor=#8a8a8a;">
  <mxGeometry relative="1" as="geometry"/></mxCell>
</root></mxGraphModel></diagram></mxfile>`;

test("parseDrawio: セルを読み、style から色を取る", () => {
  const g = parseDrawio(DRAWIO_BEFORE);
  assert.deepEqual(
    g.nodes.map((n) => n.id),
    ["api", "db", "old"],
  );
  assert.equal(g.nodes[0].fill, "#dae8fc");
  assert.equal(g.nodes[0].w, 100);
  // 図の骨組みである id=0 / id=1 は vertex ではないので拾わない
  assert.ok(!g.nodes.some((n) => n.id === "0" || n.id === "1"));
});

test("parseDrawio: 縦に並んだ 2 つは直線で結ぶ", () => {
  const g = parseDrawio(DRAWIO_BEFORE);
  const e = g.edges.find((x) => x.id === "api->db");
  assert.deepEqual(e.pts, [
    [150, 50],
    [150, 200],
  ]);
});

test("parseDrawio: 端点が欠けたエッジは捨てる", () => {
  const xml = DRAWIO_BEFORE.replace('target="db"', 'target="nowhere"');
  assert.equal(parseDrawio(xml).edges.length, 0);
});

// ------------------------------------------------------------------ diff
function model() {
  const raw = { before: parseDrawio(DRAWIO_BEFORE), after: parseDrawio(DRAWIO_AFTER) };
  const placed = alignCanvas(raw.before, raw.after, "shared");
  return buildModel({
    title: "テスト",
    before: placed.before,
    after: placed.after,
    width: placed.width,
    height: placed.height,
  });
}

test("buildModel: id で残存 / 追加 / 削除を分ける", () => {
  const m = model();
  const state = Object.fromEntries(m.nodes.map((n) => [n.id, n.state]));
  assert.deepEqual(state, { api: "kept", db: "kept", old: "removed", cache: "added" });
  assert.equal(m.stats.nodesAdded, 1);
  assert.equal(m.stats.nodesRemoved, 1);
  assert.equal(m.stats.nodesKept, 2);
});

test("buildModel: 張り替えられたエッジは追加 + 削除として出る", () => {
  const m = model();
  const state = Object.fromEntries(m.edges.map((e) => [e.id, e.state]));
  assert.deepEqual(state, { "api->db": "removed", "api->cache": "added", "cache->db": "added" });
});

test("buildModel: どのエッジも前後で同じ点数になる", () => {
  for (const e of model().edges) {
    assert.equal(e.pts0.length, e.pts1.length);
    assert.ok(e.pts0.length > 1);
  }
});

test("buildModel: 位置が同じノードは前後で座標が一致する (drawio は動かない)", () => {
  const api = model().nodes.find((n) => n.id === "api");
  assert.equal(api.x0, api.x1);
  assert.equal(api.y0, api.y1);
});

test("alignCanvas shared: 両方を同じ量だけ動かす", () => {
  const b = parseDrawio(DRAWIO_BEFORE);
  const a = parseDrawio(DRAWIO_AFTER);
  const placed = alignCanvas(b, a, "shared");
  const dxBefore = placed.before.nodes[0].x - b.nodes[0].x;
  const dxAfter = placed.after.nodes[0].x - a.nodes[0].x;
  assert.equal(dxBefore, dxAfter);
});

test("bboxOf: エッジの通り道も枠に含める", () => {
  const g = {
    nodes: [{ id: "n", label: "n", x: 0, y: 0, w: 10, h: 10, fill: "#fff", stroke: "#000" }],
    edges: [{ id: "e", from: "n", to: "n", pts: [[-50, 0]], stroke: "#000" }],
  };
  assert.equal(bboxOf(g).x, -50);
});

// ----------------------------------------------------------------- frame
test("buildFrameSVG: t=0 は変更前、t=1 は変更後の顔ぶれになる", () => {
  const m = model();
  const at0 = buildFrameSVG(m, 0);
  const at1 = buildFrameSVG(m, 1);
  assert.ok(at0.includes(">Old<"), "t=0 では削除されるノードが見えている");
  assert.ok(!at0.includes(">Cache<"), "t=0 では追加されるノードはまだ見えない");
  assert.ok(!at1.includes(">Old<"), "t=1 では削除されたノードは消えている");
  assert.ok(at1.includes(">Cache<"), "t=1 では追加されたノードが見えている");
});

test("buildFrameSVG: 途中のコマでは両方が重なって見える", () => {
  const mid = buildFrameSVG(model(), 0.2);
  assert.ok(mid.includes(">Old<"));
  assert.ok(mid.includes(">API<"));
});

test("buildFrameSVG: ヘッダの分だけ縦に伸ばす", () => {
  const m = model();
  const svg = buildFrameSVG(m, 0);
  const h = Number(svg.match(/height="(\d+)"/)[1]);
  assert.ok(h > m.height, "ヘッダ帯のぶん高さが増えている");
});

test("buildModel: 誰も動かなければ static になる (drawio)", () => {
  assert.equal(model().static, true);
});

test("buildModel: 1 つでも動けば static ではない", () => {
  const moved = DRAWIO_AFTER.replace('x="100" y="0" width="100"', 'x="180" y="0" width="100"');
  const raw = { before: parseDrawio(DRAWIO_BEFORE), after: parseDrawio(moved) };
  const placed = alignCanvas(raw.before, raw.after, "shared");
  const m = buildModel({
    title: "テスト",
    before: placed.before,
    after: placed.after,
    width: placed.width,
    height: placed.height,
  });
  assert.equal(m.static, false);
});

test("static かどうかで時間割が変わる", () => {
  const m = model();
  const label = (t) => buildFrameSVG(m, t).match(/font-size="12"[^>]*>([^<]*)</)[1];
  // static は移動局面を持たないので、中盤にはもう追加が始まっている
  assert.notEqual(label(0.5), "残ったものが移動する");
  m.static = false;
  assert.equal(label(0.5), "残ったものが移動する");
});

test("widenTo: 中身を中央へ寄せて広げ、前後のずれは増やさない", () => {
  const m = model();
  const before = m.width;
  const api = m.nodes.find((n) => n.id === "api");
  const x0 = api.x0;
  widenTo(m, before + 100);
  assert.equal(m.width, before + 100);
  assert.equal(api.x0, x0 + 50);
  assert.equal(api.x0, api.x1, "前後を同じ量だけ動かす");
});

test("widenTo: 既に足りていれば何もしない", () => {
  const m = model();
  const w = m.width;
  widenTo(m, w - 10);
  assert.equal(m.width, w);
});

test("headerMinWidth: 全角を半角より広く見積もる", () => {
  const m = model();
  const short = headerMinWidth({ ...m, title: "drawio" });
  const long = headerMinWidth({ ...m, title: "drawioドローアイオー" });
  assert.ok(long > short + 40, "全角 6 文字ぶんは広がる");
});

test("buildFrameSVG: ラベルの < > をエスケープする", () => {
  const m = model();
  m.nodes[0].label = "<script>";
  const svg = buildFrameSVG(m, 0);
  assert.ok(svg.includes("&lt;script&gt;"));
  assert.ok(!svg.includes("<script>"));
});

// ================================================== 図種カタログ向けの追加分
import { groupsOf, shapeBBox, textsIn } from "./lib/svg-shapes.mjs";
import { lcsPairs } from "./lib/extract-puml-sequence.mjs";

test("groupsOf: 入れ子の g で切れない", () => {
  // PlantUML のクラス図はメンバ可視性アイコンを g で入れ子にする。
  // 非貪欲マッチだとここで切れて、中身が丸ごと落ちる。
  const svg = '<g class="entity"><rect/><g data-x="1"><ellipse/></g><text>後ろ</text></g>';
  const g = groupsOf(svg).find((x) => x.attrs.includes('class="entity"'));
  assert.ok(g.body.includes("後ろ"), "入れ子の g のあとの要素まで含む");
});

test("groupsOf: 入れ子の g 自身も列挙する", () => {
  const svg = '<g class="a"><g class="b"><rect/></g></g>';
  assert.equal(groupsOf(svg).length, 2);
});

test("shapeBBox: rect / ellipse / polygon / line", () => {
  assert.deepEqual(shapeBBox("rect", '<rect x="10" y="20" width="30" height="40"/>'), {
    x: 10, y: 20, w: 30, h: 40,
  });
  assert.deepEqual(shapeBBox("ellipse", '<ellipse cx="50" cy="60" rx="5" ry="10"/>'), {
    x: 45, y: 50, w: 10, h: 20,
  });
  // PlantUML の polygon は points="1,2,3,4" のようにカンマ区切りで並ぶ
  assert.deepEqual(shapeBBox("polygon", '<polygon points="0,0,10,0,10,5,0,5"/>'), {
    x: 0, y: 0, w: 10, h: 5,
  });
  assert.deepEqual(shapeBBox("line", '<line x1="1" y1="2" x2="4" y2="8"/>'), {
    x: 1, y: 2, w: 3, h: 6,
  });
});

test("shapeBBox: path の円弧は終点だけを見る", () => {
  const b = shapeBBox("path", '<path d="M0,0 A5,5 0 0 1 10,0"/>');
  assert.deepEqual(b, { x: 0, y: 0, w: 10, h: 0 });
});

test("shapeBBox: 知らないタグは null", () => {
  assert.equal(shapeBBox("foreignObject", "<foreignObject/>"), null);
});

test("textsIn: textLength から幅を取り、数値参照を戻す", () => {
  const t = textsIn('<text x="10" y="20" font-size="14" textLength="40">&#35373;&#35336;</text>')[0];
  assert.equal(t.label, "設計");
  assert.equal(t.bbox.w, 40);
  assert.ok(t.bbox.y < 20, "y はベースラインなので上へ伸ばす");
});

test("lcsPairs: 途中に 1 つ挿入されても前後が対応する", () => {
  const before = ["a", "b", "c"];
  const after = ["a", "x", "b", "c"];
  assert.deepEqual(lcsPairs(before, after), [[0, 0], [1, 2], [2, 3]]);
});

test("lcsPairs: 削除も扱える", () => {
  assert.deepEqual(lcsPairs(["a", "b", "c"], ["a", "c"]), [[0, 0], [2, 1]]);
});

test("lcsPairs: 共通が無ければ空", () => {
  assert.deepEqual(lcsPairs(["a"], ["b"]), []);
});

test("lcsPairs: キーの取り出し方を指定できる", () => {
  const a = [{ k: 1 }, { k: 2 }];
  const b = [{ k: 2 }];
  assert.deepEqual(lcsPairs(a, b, (x) => x.k), [[1, 0]]);
});

test("buildFrameSVG: エッジのラベルを描く", () => {
  const m = model();
  m.edges[0].label = "start";
  assert.ok(buildFrameSVG(m, 0).includes(">start<"));
});

test("buildFrameSVG: arrow:false の線には矢じりを描かない", () => {
  const m = model();
  const withArrow = (buildFrameSVG(m, 1).match(/<polygon/g) || []).length;
  m.edges.forEach((e) => {
    e.arrow = false;
  });
  const without = (buildFrameSVG(m, 1).match(/<polygon/g) || []).length;
  assert.ok(without < withArrow, "矢じりのぶん polygon が減る");
});

test("buildFrameSVG: 複数行ラベルを行ごとに描く", () => {
  const m = model();
  m.nodes[0].label = "Order\n+ id : int";
  const svg = buildFrameSVG(m, 0);
  assert.ok(svg.includes(">Order<"));
  assert.ok(svg.includes("&gt; id : int<") || svg.includes(">+ id : int<"));
});

// ------------------------------------------------ 生成 HTML の参照チェック
import { brokenRefs } from "./lib/check-links.mjs";
import { mkdtempSync, mkdirSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";

test("brokenRefs: 実在する相対参照は通す", () => {
  const dir = mkdtempSync(join(tmpdir(), "reftest-"));
  mkdirSync(join(dir, "sub"), { recursive: true });
  writeFileSync(join(dir, "sub", "a.gif"), "x");
  const html = '<img src="sub/a.gif"><a href="sub/a.gif">x</a>';
  assert.deepEqual(brokenRefs(join(dir, "page.html"), html), []);
});

test("brokenRefs: 階層を落とした参照を見つける", () => {
  // 実際に踏んだ壊れ方: catalog/<図種>/dot/anim.gif が catalog/dot/anim.gif になっていた
  const dir = mkdtempSync(join(tmpdir(), "reftest-"));
  mkdirSync(join(dir, "catalog", "03_class", "dot"), { recursive: true });
  writeFileSync(join(dir, "catalog", "03_class", "dot", "anim.gif"), "x");
  const html = '<img src="catalog/dot/anim.gif">';
  assert.deepEqual(brokenRefs(join(dir, "catalog.html"), html), ["catalog/dot/anim.gif"]);
});

test("brokenRefs: 外部 URL とアンカーは見ない", () => {
  const dir = mkdtempSync(join(tmpdir(), "reftest-"));
  const html =
    '<a href="https://example.com/x.png">a</a><a href="#sec">b</a>' +
    '<img src="data:image/png;base64,AA">';
  assert.deepEqual(brokenRefs(join(dir, "p.html"), html), []);
});

test("brokenRefs: クエリやアンカー付きでも実体を見る", () => {
  const dir = mkdtempSync(join(tmpdir(), "reftest-"));
  writeFileSync(join(dir, "a.html"), "x");
  assert.deepEqual(brokenRefs(join(dir, "p.html"), '<a href="a.html#t=0.5">x</a>'), []);
  assert.deepEqual(brokenRefs(join(dir, "p.html"), '<a href="b.html#t=0.5">x</a>'), ["b.html"]);
});

import { normalizeDotLabel } from "./lib/extract-dot.mjs";

test("normalizeDotLabel: graphviz の改行エスケープを本物の改行に直す", () => {
  // -Tjson はラベルを "Order\\n+ id : int" のように 2 文字のまま返す。
  // 直さないと 1 行に潰れて箱からはみ出す。
  assert.equal(normalizeDotLabel("Order\\n+ id : int"), "Order\n+ id : int");
  assert.equal(normalizeDotLabel("a\\lb\\rc"), "a\nb\nc");
  assert.equal(normalizeDotLabel("改行なし"), "改行なし");
});

// ============================================ エージェントに渡すための層
import { applyMapping, unusedMappingKeys } from "./lib/mapping.mjs";
import { buildReport, similarity } from "./lib/report.mjs";
import { headerHeight } from "./lib/frame.mjs";

const GRAPH = {
  nodes: [
    { id: "api", label: "API", x: 0, y: 0, w: 10, h: 10, fill: "#fff", stroke: "#000" },
    { id: "batch", label: "Legacy Batch", x: 0, y: 40, w: 10, h: 10, fill: "#fff", stroke: "#000" },
    { id: "noise", label: "", x: 0, y: 80, w: 2, h: 2, fill: "#fff", stroke: "#000" },
  ],
  edges: [
    { id: "api->batch", from: "api", to: "batch", pts: [[0, 0], [0, 40]], stroke: "#000" },
    { id: "msg:0", from: "api", to: "batch", pts: [[1, 1], [1, 40]], stroke: "#000" },
  ],
};

test("applyMapping: ノードを繋ぐとエッジの id も追随する", () => {
  const g = applyMapping(GRAPH, { nodes: { batch: "worker" } });
  assert.deepEqual(g.nodes.map((n) => n.id), ["api", "worker", "noise"]);
  const e = g.edges.find((x) => x.from === "api" && x.to === "worker");
  assert.equal(e.id, "api->worker", "<from>-><to> 由来の id は付け替わる");
});

test("applyMapping: <from>-><to> 由来でない id は触らない", () => {
  const g = applyMapping(GRAPH, { nodes: { batch: "worker" } });
  const msg = g.edges.find((x) => x.id.startsWith("msg:"));
  assert.equal(msg.id, "msg:0", "シーケンス図の id 体系は壊さない");
  assert.equal(msg.to, "worker", "端点は付け替わる");
});

test("applyMapping: ignore したノードに繋がるエッジも落とす", () => {
  const g = applyMapping(GRAPH, { ignore: ["batch"] });
  assert.deepEqual(g.nodes.map((n) => n.id), ["api", "noise"]);
  assert.equal(g.edges.length, 0, "宙に浮くエッジは残さない");
});

test("applyMapping: 何も指定しなければそのまま", () => {
  const g = applyMapping(GRAPH, {});
  assert.deepEqual(g.nodes.map((n) => n.id), ["api", "batch", "noise"]);
  assert.equal(g.edges.length, 2);
});

test("unusedMappingKeys: 当たらないキーを挙げる", () => {
  const unused = unusedMappingKeys(GRAPH, {
    nodes: { batch: "worker", typo: "x" },
    ignore: ["noise", "nope"],
  });
  assert.deepEqual(unused.sort(), ["ignore.nope", "nodes.typo"]);
});

test("similarity: 同じなら 1、無関係なら 0 近く", () => {
  assert.equal(similarity("Cache", "Cache"), 1);
  assert.ok(similarity("Legacy Batch", "Batch Worker") > 0.3);
  assert.ok(similarity("Redis", "PostgreSQL") < 0.2);
  assert.equal(similarity("", ""), 0, "両方空は「同じ」と見なさない");
});

test("similarity: 日本語でも効く", () => {
  assert.ok(similarity("レガシーバッチ", "レガシーワーカー") > 0.3);
  assert.ok(similarity("受注", "在庫") < 0.2);
});

function reportOf(overrides = {}, meta = {}) {
  const m = model();
  Object.assign(m, overrides);
  return buildReport(m, meta);
}

test("buildReport: リネーム候補を挙げる", () => {
  const m = model();
  m.nodes.find((n) => n.id === "old").label = "Cache";
  m.nodes.find((n) => n.id === "cache").label = "Caches";
  const r = buildReport(m, { mode: "rough" });
  const sus = r.suspicions.find((x) => x.kind === "possible-rename");
  assert.ok(sus, "似たラベルの組を見つける");
  assert.equal(sus.candidates[0].removedId, "old");
  assert.equal(sus.candidates[0].addedId, "cache");
});

test("buildReport: 似ていなくても対で出れば知らせる", () => {
  const m = model();
  m.nodes.find((n) => n.id === "old").label = "ZZZ";
  m.nodes.find((n) => n.id === "cache").label = "QQQ";
  const r = buildReport(m, {});
  assert.ok(r.suspicions.some((x) => x.kind === "paired-add-remove"));
});

test("buildReport: rough モードを申告する", () => {
  assert.ok(reportOf({}, { mode: "rough" }).suspicions.some((x) => x.kind === "rough-mode"));
  assert.ok(!reportOf({}, { mode: "precise" }).suspicions.some((x) => x.kind === "rough-mode"));
});

test("buildReport: 全部動いていれば知らせる", () => {
  const m = model();
  for (const n of m.nodes) if (n.state === "kept") n.x1 = n.x0 + 50;
  const r = buildReport(m, {});
  const sus = r.suspicions.find((x) => x.kind === "everything-moved");
  assert.ok(sus);
  assert.equal(sus.movedRatio, 1);
});

test("buildReport: rough では空ラベルを知らせる", () => {
  const m = model();
  m.nodes[0].label = "";
  const sus = buildReport(m, { mode: "rough" }).suspicions.find((x) => x.kind === "empty-label");
  assert.equal(sus.count, 1);
});

test("buildReport: precise の空ラベルは知らせない", () => {
  // 状態遷移図の始点 ● / 終点 ◉ はラベルが無くて当たり前
  const m = model();
  m.nodes[0].label = "";
  const r = buildReport(m, { mode: "precise" });
  assert.ok(!r.suspicions.some((x) => x.kind === "empty-label"));
});

test("buildReport: 当たらない対応表のキーを知らせる", () => {
  const r = buildReport(model(), { unusedMappingKeys: ["nodes.typo"] });
  assert.ok(r.suspicions.some((x) => x.kind === "unused-mapping"));
});

test("buildReport: 差分ゼロを知らせるが、改称だけなら知らせない", () => {
  const m = model();
  m.stats = { ...m.stats, nodesAdded: 0, nodesRemoved: 0, edgesAdded: 0, edgesRemoved: 0 };
  assert.ok(buildReport(m, {}).suspicions.some((x) => x.kind === "no-diff"));
  m.stats.nodesRelabeled = 1;
  const r = buildReport(m, {});
  assert.ok(!r.suspicions.some((x) => x.kind === "no-diff"));
  assert.ok(r.suspicions.some((x) => x.kind === "relabeled"));
});

test("buildModel: 改称したノードを数える", () => {
  const m = model();
  assert.equal(m.stats.nodesRelabeled, 0);
  const api = m.nodes.find((n) => n.id === "api");
  assert.equal(api.label0, api.label1);
});

test("headerHeight: 要旨があるとヘッダが高くなる", () => {
  const m = model();
  const plain = headerHeight(m);
  m.caption = "Cache を足した";
  assert.ok(headerHeight(m) > plain);
  assert.ok(buildFrameSVG(m, 0).includes(">Cache を足した<"));
});

test("buildFrameSVG: 改称したノードは前後のラベルを両方描く", () => {
  const m = model();
  const api = m.nodes.find((n) => n.id === "api");
  api.label0 = "API";
  api.label1 = "API Gateway";
  const mid = buildFrameSVG(m, 0.5);
  assert.ok(mid.includes(">API<"));
  assert.ok(mid.includes(">API Gateway<"));
});

// ------------------------------------- ラベルの無い図形 / 枠に収まるラベル
import { parsePlantumlSvg } from "./lib/extract-puml.mjs";

// hook が無いので rough モードになる。丸はラベルを持たない「節」のつもり。
const ROUGH_SVG = `<svg viewBox="0 0 200 200">
<rect x="10" y="10" width="80" height="30" fill="#ffffff" style="stroke:#000000"/>
<text x="20" y="30" font-size="12" textLength="40">A</text>
<rect x="10" y="100" width="80" height="30" fill="#ffffff" style="stroke:#000000"/>
<text x="20" y="120" font-size="12" textLength="40">B</text>
<line x1="50" y1="40" x2="50" y2="100" style="stroke:#000000"/>
<text x="55" y="70" font-size="10" textLength="16">yes</text>
<ellipse cx="50" cy="170" rx="10" ry="10" fill="#000000" style="stroke:#000000"/>
<polygon points="46,92,54,92,50,100" fill="#000000"/>
</svg>`;

test("rough: ラベルの無い図形は既定では捨て、数だけ知らせる", () => {
  const g = parsePlantumlSvg(ROUGH_SVG);
  assert.equal(g.mode, "rough");
  assert.deepEqual(g.nodes.map((n) => n.id), ["A", "B"]);
  assert.equal(g.droppedUnlabeled, 1, "丸 1 つを捨てたと申告する");
});

test("rough: keepUnlabeled で節を拾う。矢じりは大きさで弾く", () => {
  const g = parsePlantumlSvg(ROUGH_SVG, { keepUnlabeled: true });
  assert.deepEqual(g.nodes.map((n) => n.id), ["A", "B", "«ellipse»#1"]);
  assert.ok(
    !g.nodes.some((n) => n.id.includes("polygon")),
    "8x8 の矢じりは拾わない",
  );
});

test("rough: 線の脇のテキストはエッジのラベルになる", () => {
  const g = parsePlantumlSvg(ROUGH_SVG);
  const e = g.edges.find((x) => x.id === "A->B");
  assert.equal(e.label, "yes");
});

test("precise: 図形の外にあるラベルも枠に含める (ユースケース図の actor)", () => {
  // 棒人間は丸と線でできていて、ラベルはその下に置かれる。
  // 図形だけで囲むとラベルが枠からはみ出す。
  const svg = `<svg viewBox="0 0 200 200">
    <g class="entity" data-qualified-name="u">
      <ellipse cx="50" cy="20" rx="8" ry="8" fill="#ffffff" style="stroke:#000000"/>
      <text x="30" y="50" font-size="14" textLength="40">利用者</text>
    </g></svg>`;
  const n = parsePlantumlSvg(svg).nodes[0];
  assert.ok(n.x <= 30, "ラベルの左端より左から始まる");
  assert.ok(n.x + n.w >= 70, "ラベルの右端より右まで伸びる");
  assert.ok(n.w > 40, "丸だけの幅 (16) では終わらない");
});

test("buildFrameSVG: 箱に入りきらないラベルは字を縮める", () => {
  const m = model();
  const n = m.nodes[0];
  n.label = "とても長いラベルがここに入っている";
  n.label0 = n.label;
  n.label1 = n.label;
  const svg = buildFrameSVG(m, 0);
  const sizes = [...svg.matchAll(/<text[^>]*font-size="([\d.]+)"[^>]*>とても/g)].map((x) =>
    Number(x[1]),
  );
  assert.ok(sizes.length > 0, "ラベルが描かれている");
  assert.ok(sizes[0] < 13, `既定の 13px より小さい (実際 ${sizes[0]})`);
  assert.ok(sizes[0] >= 9, "9px を下回らない");
});

// ------------------------------------------------ 線の網からエッジを復元する
import { resolveConnectors, attachSide } from "./lib/connectors.mjs";

// WBS の形。親から 1 本下りて、横棒が走り、そこから各子へ下りる。
const BUS_NODES = [
  { id: "root", x: 79, y: 20, w: 92, h: 34 },
  { id: "a", x: 20, y: 94, w: 44, h: 34 },
  { id: "b", x: 84, y: 94, w: 44, h: 34 },
  { id: "c", x: 180, y: 94, w: 56, h: 34 },
];
const BUS_LINES = [
  [[125, 54], [125, 74]], // 親から下りる
  [[42, 74], [208, 74]],  // 横棒
  [[42, 74], [42, 94]],   // 各子へ下りる
  [[106, 74], [106, 94]],
  [[208, 74], [208, 94]],
];

test("resolveConnectors: バスを辿って親から各子へ繋ぐ", () => {
  const edges = resolveConnectors(BUS_LINES, BUS_NODES);
  const ids = edges.map((e) => `${e.from}->${e.to}`).sort();
  assert.deepEqual(ids, ["root->a", "root->b", "root->c"]);
});

test("resolveConnectors: 横棒の両端を繋いだ嘘のエッジを作らない", () => {
  // 線分ごとに端点だけを見ると a->c ができてしまう。実際にできていた。
  const edges = resolveConnectors(BUS_LINES, BUS_NODES);
  assert.ok(!edges.some((e) => e.from === "a" && e.to === "c"));
  assert.ok(!edges.some((e) => e.from === "c" && e.to === "a"));
});

test("resolveConnectors: T 字で線分を割らないと繋がらない", () => {
  // 親から下りた線の先 (125,74) は横棒の「途中」であって端点ではない。
  // 割らずに端点だけで網を作ると root が孤立する。
  const edges = resolveConnectors(BUS_LINES, BUS_NODES);
  assert.ok(edges.every((e) => e.from === "root"), "すべて root から出る");
});

test("resolveConnectors: 左右に伸びる木でも向きを取り違えない", () => {
  // マインドマップの形。座標の大小で決めると向きが逆になる。
  const nodes = [
    { id: "root", x: 10, y: 60, w: 60, h: 30 },
    { id: "x", x: 140, y: 20, w: 60, h: 30 },
    { id: "y", x: 140, y: 100, w: 60, h: 30 },
  ];
  const lines = [
    [[70, 75], [105, 75]],
    [[105, 35], [105, 115]],
    [[105, 35], [140, 35]],
    [[105, 115], [140, 115]],
  ];
  const ids = resolveConnectors(lines, nodes).map((e) => `${e.from}->${e.to}`).sort();
  assert.deepEqual(ids, ["root->x", "root->y"]);
});

test("resolveConnectors: どのノードにも触れない線は無視する", () => {
  const nodes = [{ id: "a", x: 0, y: 0, w: 20, h: 20 }];
  assert.deepEqual(resolveConnectors([[[200, 200], [300, 300]]], nodes), []);
});

test("attachSide: 触れている辺を返す", () => {
  const box = { x: 10, y: 10, w: 100, h: 40 };
  assert.equal(attachSide(box, [60, 10]), "top");
  assert.equal(attachSide(box, [60, 50]), "bottom");
  assert.equal(attachSide(box, [10, 30]), "left");
  assert.equal(attachSide(box, [110, 30]), "right");
});

test("rough: 矢じりが無い図では矢印を描かない", () => {
  // WBS の木にはひとつも polygon が無い。矢印を足すと嘘になる。
  const svg = `<svg viewBox="0 0 300 300">
    <rect x="79" y="20" width="92" height="34" fill="#ffffff" style="stroke:#000000"/>
    <text x="90" y="40" font-size="12" textLength="60">root</text>
    <rect x="20" y="94" width="44" height="34" fill="#ffffff" style="stroke:#000000"/>
    <text x="26" y="114" font-size="12" textLength="30">a</text>
    <line x1="125" y1="54" x2="125" y2="74" style="stroke:#000000"/>
    <line x1="42" y1="74" x2="125" y2="74" style="stroke:#000000"/>
    <line x1="42" y1="74" x2="42" y2="94" style="stroke:#000000"/>
  </svg>`;
  const g = parsePlantumlSvg(svg);
  assert.equal(g.edges.length, 1);
  assert.equal(g.edges[0].id, "root->a");
  assert.equal(g.edges[0].arrow, false, "矢じりが無いので矢印も描かない");
});

test("resolveConnectors: 幹が箱の脇を通っても、箱へ入る枝まで辿る", () => {
  // WBS の 実装 -> API の形。幹 (x=106) は API の箱 (x=116..) から 10px しか
  // 離れていないので、幹の上の点を代表に選ぶと経路が箱の手前で止まる。
  const nodes = [
    { id: "parent", x: 84, y: 94, w: 44, h: 34 },
    { id: "child", x: 116, y: 143, w: 39, h: 34 },
  ];
  const lines = [
    [[106, 128], [106, 160]], // 幹
    [[106, 160], [116, 160]], // 箱へ入る短い枝
  ];
  const e = resolveConnectors(lines, nodes)[0];
  assert.equal(`${e.from}->${e.to}`, "parent->child");
  const last = e.pts[e.pts.length - 1];
  assert.deepEqual(last, [116, 160], "経路は箱の縁まで届く");
});

// -------------------------------------------- エッジの端を箱の境界へ寄せる
import { clipEdgesToNodes } from "./lib/geom.mjs";

const CLIP_NODES = [
  { id: "a", label: "a", x: 0, y: 0, w: 40, h: 40, fill: "#fff", stroke: "#000" },
  { id: "b", label: "b", x: 100, y: 0, w: 40, h: 40, fill: "#fff", stroke: "#000" },
];

test("clipEdgesToNodes: 箱の内側に潜った終点を境界まで戻す", () => {
  // 元の図が楕円で終わっていると、それを囲む矩形の内側に矢じりが隠れる。
  const g = clipEdgesToNodes({
    nodes: CLIP_NODES,
    edges: [{ id: "a->b", from: "a", to: "b", pts: [[20, 20], [120, 20]], stroke: "#000" }],
  });
  const last = g.edges[0].pts.at(-1);
  assert.deepEqual(last, [100, 20], "b の左辺で止まる");
});

test("clipEdgesToNodes: 始点が箱の中なら外へ出す", () => {
  const g = clipEdgesToNodes({
    nodes: CLIP_NODES,
    edges: [{ id: "a->b", from: "a", to: "b", pts: [[20, 20], [120, 20]], stroke: "#000" }],
  });
  assert.deepEqual(g.edges[0].pts[0], [40, 20], "a の右辺から始まる");
});

test("clipEdgesToNodes: 届いていない線は境界まで伸ばす", () => {
  const g = clipEdgesToNodes({
    nodes: CLIP_NODES,
    edges: [{ id: "a->b", from: "a", to: "b", pts: [[40, 20], [80, 20]], stroke: "#000" }],
  });
  assert.deepEqual(g.edges[0].pts.at(-1), [100, 20], "b の左辺まで伸びる");
});

test("clipEdgesToNodes: 離れすぎている線は触らない", () => {
  const far = [
    CLIP_NODES[0],
    { ...CLIP_NODES[1], x: 500 },
  ];
  const pts = [[40, 20], [80, 20]];
  const g = clipEdgesToNodes({ nodes: far, edges: [{ id: "a->b", from: "a", to: "b", pts, stroke: "#000" }] });
  assert.deepEqual(g.edges[0].pts.at(-1), [80, 20]);
});

test("clipEdgesToNodes: 折れ線でも最後の区間だけを切る", () => {
  const g = clipEdgesToNodes({
    nodes: CLIP_NODES,
    edges: [
      { id: "a->b", from: "a", to: "b", pts: [[20, 20], [70, 20], [70, 10], [130, 10]], stroke: "#000" },
    ],
  });
  const pts = g.edges[0].pts;
  assert.deepEqual(pts.at(-1), [100, 10], "b の左辺で止まる");
  assert.ok(pts.some((p) => p[0] === 70 && p[1] === 10), "途中の折れは残る");
});

// ============================================== 図種ごとに分ける処理 (A〜D)
import { applySequenceIds, applyTreePaths, diagramType } from "./lib/per-type.mjs";
import { diffMembers } from "./lib/diff.mjs";
import { translateGraph } from "./lib/geom.mjs";

test("diagramType: SVG のルートから図種を取る", () => {
  assert.equal(diagramType('<svg data-diagram-type="WBS" viewBox="0 0 1 1">'), "WBS");
  assert.equal(diagramType('<svg viewBox="0 0 1 1">'), null);
});

// ---- A. 木はルートからのパスをキーにする
const TREE = {
  nodes: [
    { id: "a", label: "root", x: 0, y: 0, w: 10, h: 10 },
    { id: "b", label: "設計", x: 0, y: 40, w: 10, h: 10 },
    { id: "c", label: "API", x: 0, y: 80, w: 10, h: 10 },
    { id: "d", label: "実装", x: 40, y: 40, w: 10, h: 10 },
    { id: "e", label: "API", x: 40, y: 80, w: 10, h: 10 },
  ],
  edges: [
    { id: "a->b", from: "a", to: "b", pts: [[0, 0], [0, 40]] },
    { id: "b->c", from: "b", to: "c", pts: [[0, 40], [0, 80]] },
    { id: "a->d", from: "a", to: "d", pts: [[0, 0], [40, 40]] },
    { id: "d->e", from: "d", to: "e", pts: [[40, 40], [40, 80]] },
  ],
};

test("applyTreePaths: 同名の兄弟をパスで区別する", () => {
  const g = applyTreePaths(TREE);
  assert.deepEqual(g.nodes.map((n) => n.id), [
    "root",
    "root/設計",
    "root/設計/API",
    "root/実装",
    "root/実装/API",
  ]);
});

test("applyTreePaths: エッジの id もパスへ追随する", () => {
  const g = applyTreePaths(TREE);
  assert.ok(g.edges.some((e) => e.id === "root/実装->root/実装/API"));
});

test("applyTreePaths: 親が 2 つある (木でない) なら触らない", () => {
  const notTree = {
    ...TREE,
    edges: [...TREE.edges, { id: "b->e", from: "b", to: "e", pts: [[0, 40], [40, 80]] }],
  };
  assert.deepEqual(applyTreePaths(notTree).nodes.map((n) => n.id), ["a", "b", "c", "d", "e"]);
});

test("applyTreePaths: 循環があれば触らない", () => {
  const cyclic = {
    nodes: [
      { id: "x", label: "X", x: 0, y: 0, w: 10, h: 10 },
      { id: "y", label: "Y", x: 0, y: 40, w: 10, h: 10 },
    ],
    edges: [
      { id: "x->y", from: "x", to: "y", pts: [[0, 0], [0, 40]] },
      { id: "y->x", from: "y", to: "x", pts: [[0, 40], [0, 0]] },
    ],
  };
  assert.deepEqual(applyTreePaths(cyclic).nodes.map((n) => n.id), ["x", "y"]);
});

// ---- B. 流れは順序列として突合する
function flow(labels) {
  return {
    nodes: labels.map((l, i) => ({ id: `n${i}`, label: l, x: 0, y: i * 40, w: 10, h: 10 })),
    edges: labels.slice(1).map((_, i) => ({
      id: `n${i}->n${i + 1}`,
      from: `n${i}`,
      to: `n${i + 1}`,
      pts: [[0, i * 40], [0, (i + 1) * 40]],
    })),
  };
}

test("applySequenceIds: 同じラベルが複数あっても並び順で対応づける", () => {
  const { before, after } = applySequenceIds(
    flow(["検証", "保存", "検証"]),
    flow(["検証", "整形", "保存", "検証"]),
  );
  const b = before.nodes.map((n) => n.id);
  const a = after.nodes.map((n) => n.id);
  assert.deepEqual(b, ["step:0", "step:1", "step:2"]);
  assert.deepEqual(a, ["step:0", "step:after-only:1", "step:1", "step:2"]);
  // 1 つ挿入されただけで以降がずれない
  assert.equal(b[2], a[3]);
});

test("applySequenceIds: エッジの id も付け替わる", () => {
  const { after } = applySequenceIds(flow(["A", "B"]), flow(["A", "B"]));
  assert.ok(after.edges.every((e) => e.id.startsWith("step:")));
});

// ---- C. 箱の中身を行単位で見る
test("diffMembers: 増えた行だけを added にする", () => {
  const lines = diffMembers(["Order", "id"], ["Order", "id", "cancel()"]);
  assert.deepEqual(lines.map((l) => l.state), ["kept", "kept", "added"]);
});

test("diffMembers: 消えた行だけを removed にする", () => {
  const lines = diffMembers(["Order", "id", "old()"], ["Order", "id"]);
  assert.deepEqual(lines.map((l) => l.state), ["kept", "kept", "removed"]);
});

test("diffMembers: 途中への挿入も並びを保つ", () => {
  const lines = diffMembers(["A", "C"], ["A", "B", "C"]);
  assert.deepEqual(lines.map((l) => `${l.text}:${l.state}`), ["A:kept", "B:added", "C:kept"]);
});

test("diffMembers: 中身が同じなら null (従来どおりに描く)", () => {
  assert.equal(diffMembers(["A", "B"], ["A", "B"]), null);
});

test("diffMembers: 1 行しかないノードでは使わない", () => {
  assert.equal(diffMembers(["A"], ["B"]), null);
});

// ---- D. 背景 (ガントの日付軸)
test("translateGraph: 背景も一緒に動かす", () => {
  const g = translateGraph(
    { nodes: [], edges: [], background: [{ x: 10, y: 20, text: "1", size: 10 }] },
    5,
    7,
  );
  assert.deepEqual(g.background[0], { x: 15, y: 27, text: "1", size: 10 });
});

test("bboxOf: 背景も枠に含める (軸が画面の外へ出ない)", () => {
  const g = {
    nodes: [{ id: "n", label: "n", x: 100, y: 100, w: 10, h: 10 }],
    edges: [],
    background: [{ x: 0, y: 30, text: "1", size: 10 }],
  };
  assert.ok(bboxOf(g).x <= 0);
});

test("buildFrameSVG: 背景は薄く描き、差分の色は付けない", () => {
  const m = model();
  m.background = [{ x: 5, y: 15, text: "1", size: 10 }];
  const svg = buildFrameSVG(m, 0.5);
  assert.ok(svg.includes('opacity="0.55">1<'), "薄い文字として出る");
});

// ============================ 始点・終点 / 左寄せ / 端の装飾
// 状態遷移図の始点は class="start_entity"、終点は "end_entity"。
// エッジの id は "*start*-to-idle" なのに data-qualified-name は ".start." で
// 綴りが違うため、端点は data-entity-1/2 から引く必要がある。
const STATE_SVG = `<svg data-diagram-type="STATE" viewBox="0 0 200 200">
<g class="entity" data-qualified-name="idle" id="ent0001">
  <rect x="60" y="60" width="60" height="30" fill="#ffffff" style="stroke:#000000"/>
  <text x="70" y="80" font-size="12" textLength="40">待機</text></g>
<g class="start_entity" data-qualified-name=".start." id="ent0002">
  <ellipse cx="90" cy="20" rx="10" ry="10" fill="#000000" style="stroke:#000000"/></g>
<g class="link" data-entity-1="ent0002" data-entity-2="ent0001" id="lnk3">
  <path d="M90,30 C90,40 90,50 90,58" fill="none" id="*start*-to-idle" style="stroke:#000000"/></g>
</svg>`;

test("precise: 状態遷移図の始点 (start_entity) を拾う", () => {
  const g = parsePlantumlSvg(STATE_SVG);
  assert.ok(g.nodes.some((n) => n.id === ".start."), "始点がノードになる");
  assert.equal(g.nodes.find((n) => n.id === ".start.").label, "", "擬似名はラベルに出さない");
});

test("precise: 端点は data-entity-1/2 から引く (path の id と綴りが違う)", () => {
  const g = parsePlantumlSvg(STATE_SVG);
  assert.deepEqual(g.edges.map((e) => e.id), [".start.->idle"]);
});

test("precise: 普通の entity も従来どおり拾う", () => {
  const g = parsePlantumlSvg(STATE_SVG);
  assert.ok(g.nodes.some((n) => n.id === "idle" && n.label === "待機"));
});

test("buildFrameSVG: 1 行のラベルは中央、複数行は左寄せ", () => {
  const m = model();
  m.nodes[0].label = "API";
  assert.ok(buildFrameSVG(m, 0).includes('text-anchor="middle" fill="#1f2328"'));
  m.nodes[0].label = "Order\n+ id : int";
  const svg = buildFrameSVG(m, 0);
  assert.ok(svg.includes('text-anchor="start"'), "複数行は左寄せ");
});

// ---- 端の装飾 (継承の三角、ER の鳥の足)
const REL_SVG = `<svg data-diagram-type="CLASS" viewBox="0 0 200 200">
<g class="entity" data-qualified-name="A" id="ent1">
  <rect x="60" y="10" width="40" height="30" fill="#ffffff" style="stroke:#000000"/>
  <text x="70" y="30" font-size="12" textLength="20">A</text></g>
<g class="entity" data-qualified-name="B" id="ent2">
  <rect x="60" y="120" width="40" height="30" fill="#ffffff" style="stroke:#000000"/>
  <text x="70" y="140" font-size="12" textLength="20">B</text></g>
<g class="link" data-entity-1="ent1" data-entity-2="ent2" data-link-type="extension" id="lnk3">
  <path d="M80,55 C80,80 80,100 80,118" fill="none" id="A-to-B" style="stroke:#000000"/>
  <polygon points="80,40 74,52 86,52" fill="none" style="stroke:#000000"/></g>
</svg>`;

test("装飾: 線の端の図形を取り込む", () => {
  const e = parsePlantumlSvg(REL_SVG).edges[0];
  assert.equal(e.decor.length, 1);
  assert.equal(e.decor[0].at, "start", "三角は A の側に付く");
  assert.equal(e.decor[0].closed, true);
  assert.equal(e.decor[0].filled, false, "白抜き (fill=none)");
});

test("装飾: 装飾がある線には自前の矢じりを足さない", () => {
  assert.equal(parsePlantumlSvg(REL_SVG).edges[0].arrow, false);
  // 装飾が無ければ従来どおり矢じりを描く
  const plain = REL_SVG.replace(/<polygon[^>]*\/>/, "");
  assert.equal(parsePlantumlSvg(plain).edges[0].arrow, true);
});

test("clipEdgesToNodes: 装飾がある端は動かさない", () => {
  // 端点を箱の縁まで伸ばすと、端点より先に描かれる装飾が箱の下に潜る
  const nodes = [
    { id: "a", label: "a", x: 0, y: 0, w: 40, h: 40, fill: "#fff", stroke: "#000" },
    { id: "b", label: "b", x: 100, y: 0, w: 40, h: 40, fill: "#fff", stroke: "#000" },
  ];
  const pts = [[40, 20], [80, 20]];
  const withDecor = clipEdgesToNodes({
    nodes,
    edges: [{ id: "a->b", from: "a", to: "b", pts, stroke: "#000", decor: [{ at: "end", pts: [], closed: true }] }],
  });
  assert.deepEqual(withDecor.edges[0].pts.at(-1), [80, 20], "伸ばさない");
  const without = clipEdgesToNodes({
    nodes,
    edges: [{ id: "a->b", from: "a", to: "b", pts: [[40, 20], [80, 20]], stroke: "#000" }],
  });
  assert.deepEqual(without.edges[0].pts.at(-1), [100, 20], "装飾が無ければ伸ばす");
});

test("buildFrameSVG: 装飾を線の端に置く", () => {
  const m = model();
  m.edges[0].decor1 = [{ at: "end", closed: true, filled: true, pts: [[0, 0], [-8, -4], [-8, 4]] }];
  const svg = buildFrameSVG(m, 1);
  assert.ok(svg.includes("<polygon"), "閉じた装飾は polygon で描く");
});

// ------------------------------------------------------- ノードの輪郭
import { normalizeShapes } from "./lib/svg-shapes.mjs";

test("normalizeShapes: 箱に対する 0..1 の座標にする", () => {
  const sh = normalizeShapes(
    [{ tag: "polygon", text: '<polygon points="10,10,30,10,30,30" fill="#ffffff"/>' }],
    { x: 10, y: 10, w: 20, h: 20 },
  )[0];
  assert.deepEqual(sh.pts, [[0, 0], [1, 0], [1, 1]]);
  assert.equal(sh.closed, true);
});

test("normalizeShapes: 角丸の半径を覚える (点にすると角が立つ)", () => {
  const sh = normalizeShapes(
    [{ tag: "rect", text: '<rect x="0" y="0" width="10" height="10" rx="3" fill="#ffffff"/>' }],
    { x: 0, y: 0, w: 10, h: 10 },
  )[0];
  assert.equal(sh.rx, 3);
});

test("rough: 入れ子の図形は 1 つの節にまとめる", () => {
  // 終了 ◉ は外側の丸と内側の丸でできている。別々のノードにすると
  // 内側にまで「+」バッジが付く。
  const svg = `<svg data-diagram-type="ACTIVITY" viewBox="0 0 200 200">
    <rect x="10" y="10" width="80" height="30" fill="#ffffff" style="stroke:#000000"/>
    <text x="20" y="30" font-size="12" textLength="40">A</text>
    <ellipse cx="50" cy="120" rx="11" ry="11" fill="none" style="stroke:#000000"/>
    <ellipse cx="50" cy="120" rx="6" ry="6" fill="#000000" style="stroke:#000000"/>
  </svg>`;
  const g = parsePlantumlSvg(svg, { keepUnlabeled: true });
  const marker = g.nodes.find((n) => n.label === "");
  assert.ok(marker, "節が 1 つある");
  assert.equal(marker.shapes.length, 2, "外側と内側をまとめて持つ");
  assert.equal(g.nodes.filter((n) => n.label === "").length, 1, "節は 1 つだけ");
});

test("buildFrameSVG: 輪郭があれば矩形ではなくその形で描く", () => {
  const m = model();
  m.nodes[0].shapes1 = [
    { pts: [[0.5, 0], [1, 1], [0, 1]], closed: true, fill: "#ffffff", stroke: "#000000" },
  ];
  const svg = buildFrameSVG(m, 1);
  assert.ok(svg.includes("<polygon"), "三角形として描かれる");
});

test("buildFrameSVG: 輪郭が無ければ従来どおり角丸矩形", () => {
  const m = model();
  m.nodes.forEach((n) => {
    n.shapes0 = [];
    n.shapes1 = [];
  });
  assert.ok(buildFrameSVG(m, 1).includes('rx="6"'));
});

// ------------------------------------------------------------ 区画 (compartment)
test("precise: 仕切り線から区画を割り出す", () => {
  // クラス図の箱は「名前 / 属性 / メソッド」に分かれている。
  const svg = `<svg data-diagram-type="CLASS" viewBox="0 0 200 200">
    <g class="entity" data-qualified-name="ord" id="ent1">
      <rect x="10" y="10" width="100" height="90" fill="#ffffff" style="stroke:#000000"/>
      <text x="40" y="28" font-size="12" textLength="40">Order</text>
      <line x1="10" x2="110" y1="40" y2="40" style="stroke:#000000"/>
      <text x="20" y="58" font-size="12" textLength="40">id : int</text>
      <line x1="10" x2="110" y1="70" y2="70" style="stroke:#000000"/>
      <text x="20" y="88" font-size="12" textLength="50">total()</text>
    </g></svg>`;
  const n = parsePlantumlSvg(svg).nodes[0];
  assert.equal(n.compartments.length, 3, "仕切り 2 本で 3 区画");
  assert.deepEqual(n.memberComps, [0, 1, 2], "各行が自分の区画に入る");
  assert.ok(Math.abs(n.compartments[0].bottom - 1 / 3) < 0.02);
});

test("precise: 仕切り線が無ければ区画は作らない", () => {
  const svg = `<svg data-diagram-type="DESCRIPTION" viewBox="0 0 200 200">
    <g class="entity" data-qualified-name="a" id="ent1">
      <rect x="10" y="10" width="100" height="40" fill="#ffffff" style="stroke:#000000"/>
      <text x="20" y="35" font-size="12" textLength="40">API</text>
    </g></svg>`;
  assert.equal(parsePlantumlSvg(svg).nodes[0].compartments, null);
});

test("diffMembers: 行の所属する区画も引き継ぐ", () => {
  const lines = diffMembers(["Order", "id"], ["Order", "id", "cancel()"], [0, 1], [0, 1, 2]);
  assert.deepEqual(lines.map((l) => l.comp), [0, 1, 2]);
});

test("buildFrameSVG: 区画があれば区画ごとに文字を置く", () => {
  const m = model();
  const n = m.nodes[0];
  n.compartments1 = [
    { top: 0, bottom: 0.5, inset: 0 },
    { top: 0.5, bottom: 1, inset: 0 },
  ];
  n.lines1 = [
    { text: "見出し", comp: 0 },
    { text: "中身", comp: 1 },
  ];
  n.memberLines = null;
  const svg = buildFrameSVG(m, 1);
  const ys = [...svg.matchAll(/<text[^>]*\by="([\d.]+)"[^>]*>(見出し|中身)</g)].map((x) => [
    x[2],
    Number(x[1]),
  ]);
  assert.equal(ys.length, 2);
  assert.ok(ys[0][1] < ys[1][1], "見出しが上の区画、中身が下の区画に入る");
});

test("findDrawioExport: 同一クローン内の隣スキル → agent-skills-dir → ghq の agent-skills → レガシー ~/.claude/skills の順に解決する", () => {
  const here = "/repo/skills/pjp-diagram-diff-anim/scripts/lib";
  const sibling = "/repo/skills/pjp-drawio/scripts/drawio-export.sh";
  const fromState = "/clone/skills/pjp-drawio/scripts/drawio-export.sh";
  const fromGhq = "/h/ghq/github.com/pollenjp/agent-skills/skills/pjp-drawio/scripts/drawio-export.sh";
  const fromDotfiles = "/h/ghq/github.com/pollenjp/dotfiles/nix/files/claude/skills/pjp-drawio/scripts/drawio-export.sh";
  const legacy = "/h/.claude/skills/pjp-drawio/scripts/drawio-export.sh";
  const state = "/h/.local/state/dotfiles/agent-skills-dir";
  const otherState = "/h/.local/state/dotfiles/other-skills-dir";

  assert.equal(
    findDrawioExport({ here, home: "/h", exists: (p) => p === sibling || p === legacy }),
    sibling,
  );
  assert.equal(
    findDrawioExport({
      here,
      home: "/h",
      exists: (p) => [state, fromState, fromGhq, legacy].includes(p),
      readFile: (p) => (p === state ? "/clone\n" : ""),
    }),
    fromState,
  );
  // state ファイルが空なら ghq の既定の場所へ進む
  assert.equal(
    findDrawioExport({
      here,
      home: "/h",
      exists: (p) => [state, fromGhq, legacy].includes(p),
      readFile: () => "\n",
    }),
    fromGhq,
  );
  // agent-skills-dir のほかの state ファイルは見ない (pjp-drawio は agent-skills にだけある)
  assert.equal(
    findDrawioExport({
      here,
      home: "/h",
      exists: (p) => [otherState, fromState, legacy].includes(p),
      readFile: (p) => (p === otherState ? "/clone\n" : ""),
    }),
    legacy,
  );
  // 移す前の dotfiles の中の置き場所は見ない
  assert.equal(
    findDrawioExport({ here, home: "/h", exists: (p) => p === fromDotfiles }),
    null,
  );
  assert.equal(findDrawioExport({ here, home: "/h", exists: (p) => p === legacy }), legacy);
  assert.equal(findDrawioExport({ here, home: "/h", exists: () => false }), null);
});

test("findDrawioExport: plugin の配置 (pjp- を外した skills/diagram-diff-anim/) では隣の skills/drawio/ を見つける", () => {
  const here = "/plugin/skills/diagram-diff-anim/scripts/lib";
  const sibling = "/plugin/skills/drawio/scripts/drawio-export.sh";
  const fromGhq = "/h/ghq/github.com/pollenjp/agent-skills/skills/pjp-drawio/scripts/drawio-export.sh";

  assert.equal(
    findDrawioExport({ here, home: "/h", exists: (p) => p === sibling || p === fromGhq }),
    sibling,
  );
  // 正本の名前の隣 (pjp-drawio/) があれば、そちらを先に見る
  const both = "/repo/skills/pjp-drawio/scripts/drawio-export.sh";
  const stripped = "/repo/skills/drawio/scripts/drawio-export.sh";
  assert.equal(
    findDrawioExport({
      here: "/repo/skills/pjp-diagram-diff-anim/scripts/lib",
      home: "/h",
      exists: (p) => p === both || p === stripped,
    }),
    both,
  );
});
