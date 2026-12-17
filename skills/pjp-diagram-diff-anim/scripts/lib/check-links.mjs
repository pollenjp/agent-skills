// 生成した HTML の参照先が実在するかを確かめる。
//
// 相対パスの組み立てを間違えても、HTML は普通に書き出せてしまう。ブラウザで
// 開いて初めて画像が欠けているのに気づく (実際、他形式の GIF が
// catalog/dot/anim.gif のように図種のディレクトリ名を落として壊れていた)。
// ビルドの最後に必ず通して、壊れた参照を出す。

import { existsSync } from "node:fs";
import { dirname, join, resolve } from "node:path";

const REF_RE = /\b(?:src|href)="([^"]+)"/g;

function isLocal(ref) {
  if (!ref) return false;
  if (/^[a-z][a-z0-9+.-]*:/i.test(ref)) return false; // http: data: mailto: など
  if (ref.startsWith("#") || ref.startsWith("//")) return false;
  return true;
}

/**
 * htmlPath の中の相対参照を、そのファイルの位置から解決して確かめる。
 * 見つからなかった参照の一覧を返す (空なら健全)。
 */
export function brokenRefs(htmlPath, html) {
  const base = dirname(resolve(htmlPath));
  const bad = [];
  for (const m of html.matchAll(REF_RE)) {
    const ref = m[1].split("#")[0].split("?")[0];
    if (!isLocal(ref)) continue;
    if (!existsSync(join(base, ref))) bad.push(ref);
  }
  return [...new Set(bad)];
}

/** 壊れた参照があれば標準エラーへ出して true を返す */
export function reportBrokenRefs(entries) {
  let found = false;
  for (const [htmlPath, html] of entries) {
    const bad = brokenRefs(htmlPath, html);
    if (bad.length === 0) continue;
    found = true;
    process.stderr.write(`\n!! ${htmlPath} から辿れない参照が ${bad.length} 件:\n`);
    for (const b of bad) process.stderr.write(`     ${b}\n`);
  }
  return found;
}
