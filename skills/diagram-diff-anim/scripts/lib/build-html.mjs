// シークバー付きの自己完結 HTML を組み立てる。
//
// **frame.mjs の中身をそのまま埋め込む。** ブラウザで動かす絵と GIF のコマが
// 同じ関数から出るようにするため。CDN も node_modules も参照しないので、
// 出来上がった 1 ファイルをそのまま配れる。

import { readFileSync } from "node:fs";

const FRAME_SRC = new URL("./frame.mjs", import.meta.url);

function frameSource() {
  return readFileSync(FRAME_SRC, "utf8")
    .split("\n")
    .filter((line) => !line.startsWith("export "))
    .join("\n");
}

const CSS = `
:root { color-scheme: light; }
* { box-sizing: border-box; }
body {
  margin: 0; padding: 24px;
  background: #f6f7f9; color: #1f2328;
  font-family: "Helvetica Neue", Helvetica, Arial,
               "Hiragino Sans", "Noto Sans CJK JP", sans-serif;
}
main { max-width: 1040px; margin: 0 auto; }
h1 { font-size: 17px; margin: 0 0 4px; }
.sub { font-size: 13px; color: #6b7280; margin: 0 0 16px; }
.card {
  background: #fff; border: 1px solid #e5e7eb; border-radius: 10px;
  padding: 12px; box-shadow: 0 1px 2px rgba(0,0,0,.04);
}
/* 縦長の図を幅いっぱいに伸ばすと、シークバーが画面の外へ出てしまう。
   自然な大きさを上限つきで使い、はみ出す分だけ縮める。 */
#stage { text-align: center; }
#stage svg {
  display: block; margin: 0 auto;
  width: auto; height: auto;
  max-width: 100%; max-height: 72vh;
}
.controls { display: flex; align-items: center; gap: 10px; margin-top: 12px; }
button {
  font: inherit; font-size: 13px; padding: 6px 12px; cursor: pointer;
  border: 1px solid #d1d5db; border-radius: 6px; background: #fff; color: #1f2328;
}
button:hover { background: #f3f4f6; }
input[type=range] { flex: 1; accent-color: #3b82f6; }
.tval { font-variant-numeric: tabular-nums; font-size: 12px; color: #6b7280; min-width: 34px; }
.hint { font-size: 12px; color: #6b7280; margin: 12px 0 0; line-height: 1.7; }
.hint kbd {
  font: inherit; font-size: 11px; background: #f3f4f6; border: 1px solid #d1d5db;
  border-bottom-width: 2px; border-radius: 4px; padding: 1px 5px;
}
`;

const APP = `
const stage = document.getElementById('stage');
const scrub = document.getElementById('scrub');
const playBtn = document.getElementById('play');
const tval = document.getElementById('tval');

const DURATION = 2800;    // t: 0 -> 1 にかける時間 (ms)
const HOLD_START = 400;   // 変更前で止める時間
const HOLD_END = 900;     // 変更後で止める時間
const CYCLE = HOLD_START + DURATION + HOLD_END;

let t = 0;
let playing = false;
let raf = null;
let last = 0;
let clock = 0;

function tFromClock(c) {
  if (c < HOLD_START) return 0;
  if (c < HOLD_START + DURATION) return (c - HOLD_START) / DURATION;
  return 1;
}

function draw() {
  stage.innerHTML = buildFrameSVG(MODEL, t);
  tval.textContent = t.toFixed(2);
}

function setT(v, syncScrub) {
  t = Math.min(1, Math.max(0, v));
  if (syncScrub !== false) scrub.value = String(Math.round(t * 1000));
  draw();
}

function start() {
  playing = true;
  playBtn.textContent = '\\u23f8 停止';
  clock = t >= 1 ? 0 : HOLD_START + t * DURATION;
  last = performance.now();
  raf = requestAnimationFrame(step);
}

function stop() {
  playing = false;
  playBtn.textContent = '\\u25b6 再生';
  if (raf) cancelAnimationFrame(raf);
  raf = null;
}

function step(now) {
  clock = (clock + (now - last)) % CYCLE;
  last = now;
  setT(tFromClock(clock));
  raf = requestAnimationFrame(step);
}

scrub.addEventListener('input', () => { stop(); setT(Number(scrub.value) / 1000, false); });
playBtn.addEventListener('click', () => (playing ? stop() : start()));
document.getElementById('toStart').addEventListener('click', () => { stop(); setT(0); });
document.getElementById('toEnd').addEventListener('click', () => { stop(); setT(1); });

document.addEventListener('keydown', (ev) => {
  if (ev.key === ' ') { ev.preventDefault(); playing ? stop() : start(); }
  else if (ev.key === 'ArrowRight') { stop(); setT(t + 0.02); }
  else if (ev.key === 'ArrowLeft') { stop(); setT(t - 0.02); }
});

// #t=0.42 を付けると、そのコマの静止画として開ける
const hashT = location.hash.match(/t=([\\d.]+)/);
setT(hashT ? Number(hashT[1]) : 0);
`;

export function buildHtml(model, { subtitle = "" } = {}) {
  const esc = (s) =>
    String(s).replace(/&/g, "&amp;").replace(/</g, "&lt;").replace(/>/g, "&gt;");

  return `<!doctype html>
<html lang="ja">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>${esc(model.title)}</title>
<style>${CSS}</style>
</head>
<body>
<main>
  <h1>${esc(model.title)}</h1>
  <p class="sub">${esc(subtitle)}</p>
  <div class="card">
    <div id="stage"></div>
    <div class="controls">
      <button id="play">▶ 再生</button>
      <button id="toStart">変更前</button>
      <button id="toEnd">変更後</button>
      <input id="scrub" type="range" min="0" max="1000" value="0">
      <span class="tval" id="tval">0.00</span>
    </div>
  </div>
  <p class="hint">
    シークバーを動かすと途中の状態が見られます。<kbd>Space</kbd> で再生 / 停止、
    <kbd>←</kbd> <kbd>→</kbd> でコマ送り。<br>
    赤く沈んで消えるものが削除、緑から現れるものが追加、その間に残ったものが動きます。
  </p>
</main>
<script type="module">
${frameSource()}

const MODEL = ${JSON.stringify(model)};

${APP}
</script>
</body>
</html>
`;
}
