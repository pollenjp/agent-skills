#!/usr/bin/env python3
"""Chrome の localStorage (leveldb の .log) から、構成図エディタが保存した図を取り出す (控えの手)。

ユーザーに「変更点を出す」「JSON を出す」を貼ってもらえないときだけ使う。Chrome が書いている最中のファイルを
直に読まないよう、leveldb のディレクトリを一時ディレクトリへ写してから読む。

    recover_from_chrome.py <leveldb のディレクトリ> [--key <id|pjpd:<id>|arch-diagram-editor:<id>|pjp-arch-editor:<id>>] [--list] [--state-only]

- <leveldb のディレクトリ>: Windows の Chrome なら
  %LOCALAPPDATA%\\Google\\Chrome\\User Data\\Default\\Local Storage\\leveldb
  (WSL からは /mnt/c/Users/<名前>/AppData/Local/Google/Chrome/User Data/Default/Local Storage/leveldb)
- 対象のキー: 新プレフィックス `pjpd:<id>` (GitHub Pages `https://pollenjp.github.io`・`file://` 共用) と
  旧プレフィックス `arch-diagram-editor:<id>`・`pjp-arch-editor:<id>` (`*:lang`・`*:theme`・`*:toolbar`・`*:view` の補助キーは除く)
- --list: 見つかった図のキーと、最後に書かれた日時を並べる
- --key: そのキーの最後に書かれた値 (JSON) を出す。プレフィックス無しで `<id>` だけを渡したときは
  `pjpd:<id>` → `arch-diagram-editor:<id>` → `pjp-arch-editor:<id>` の順に探す。省くと、キーが 1 つだけならそれ
- --state-only: 保存の包み ({v, base, saved, state}) を外し、state (groups・nodes・edges・layers・steps) だけを出す

読めるのは .log (書いたばかりの分) だけ。古い書き込みは圧縮されて .ldb に移るので、見つからなければユーザーに
「JSON を出す」を貼ってもらう。Chrome の保存の形は Chrome の版で変わりうる (2026-12 に Chromium 151 で確かめた)。
"""

from __future__ import annotations

import argparse
import json
import shutil
import struct
import sys
import tempfile
from pathlib import Path

BLOCK = 32768
PREFIXES = ("pjpd:", "arch-diagram-editor:", "pjp-arch-editor:")
IGNORED_KEYS = frozenset(p + k for p in PREFIXES for k in ("lang", "theme", "toolbar"))


def is_diagram_key(name: str) -> bool:
    """エディタの図の状態キー (`pjpd:<id>`・`arch-diagram-editor:<id>`・`pjp-arch-editor:<id>`) か判定する。"""
    if not name.startswith(PREFIXES):
        return False
    if name in IGNORED_KEYS or name.endswith(":view"):
        return False
    return True


def resolve_key(raw_key: str, found: dict[str, str]) -> str | None:
    """`--key` の指定から `found` 内のキー名を解決する。

    プレフィックス付きなら完全一致のみ。プレフィックス無し (`<id>` のみ) なら
    新プレフィックス `pjpd:` → 旧プレフィックス `arch-diagram-editor:` → `pjp-arch-editor:` の順に探す。
    """
    if raw_key.startswith(PREFIXES):
        return raw_key if raw_key in found else None
    for prefix in PREFIXES:
        candidate = prefix + raw_key
        if candidate in found:
            return candidate
    return None


def log_records(data: bytes):
    """leveldb の log の物理レコード (32KB の block・7 バイトの頭) をつなぎ、論理レコード (WriteBatch) を返す。"""
    buf = b""
    pos = 0
    while pos + 7 <= len(data):
        left = BLOCK - pos % BLOCK
        if left < 7:  # block の末尾の詰め物
            pos += left
            continue
        length = struct.unpack_from("<H", data, pos + 4)[0]
        kind = data[pos + 6]
        body = data[pos + 7 : pos + 7 + length]
        pos += 7 + length
        if kind == 0 and length == 0:  # 書きかけの領域 (0 埋め)
            continue
        if kind == 1:  # FULL
            yield body
            buf = b""
        elif kind == 2:  # FIRST
            buf = body
        elif kind == 3:  # MIDDLE
            buf += body
        elif kind == 4:  # LAST
            yield buf + body
            buf = b""


def varint(b: bytes, i: int) -> tuple[int, int]:
    shift = val = 0
    while True:
        c = b[i]
        i += 1
        val |= (c & 0x7F) << shift
        if not c & 0x80:
            return val, i
        shift += 7


def batch_puts(rec: bytes):
    """WriteBatch (seq 8・count 4・[tag key value]…) の put を (key, value) で返す。"""
    if len(rec) < 12:
        return
    count = struct.unpack_from("<I", rec, 8)[0]
    i = 12
    for _ in range(count):
        if i >= len(rec):
            return
        tag = rec[i]
        i += 1
        klen, i = varint(rec, i)
        key = rec[i : i + klen]
        i += klen
        if tag == 1:
            vlen, i = varint(rec, i)
            yield key, rec[i : i + vlen]
            i += vlen
        elif tag != 0:
            return


def decode(b: bytes) -> str | None:
    """Chrome の localStorage の文字列: 頭の 1 バイトが 0 なら UTF-16LE、1 なら Latin-1。"""
    if not b:
        return None
    if b[0] == 0:
        return b[1:].decode("utf-16-le", errors="replace")
    if b[0] == 1:
        return b[1:].decode("latin-1")
    return None


def scan(leveldb: Path) -> dict[str, str]:
    """`pjpd:` / `arch-diagram-editor:` / `pjp-arch-editor:` の図キーごとに最後に書かれた値を返す (ファイル番号順、中は書いた順)。"""
    found: dict[str, str] = {}
    with tempfile.TemporaryDirectory() as tmp:
        for src in sorted(leveldb.glob("*.log")):
            dst = Path(tmp) / src.name
            shutil.copyfile(src, dst)
            for rec in log_records(dst.read_bytes()):
                for key, val in batch_puts(rec):
                    sep = key.find(b"\x00")  # _<origin>\x00<キー>
                    if not key.startswith(b"_") or sep < 0:
                        continue
                    name = decode(key[sep + 1 :])
                    if name and is_diagram_key(name):
                        text = decode(val)
                        if text is not None:
                            found[name] = text
    return found


def main(argv: list[str] | None = None) -> int:
    ap = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    ap.add_argument("leveldb", type=Path)
    ap.add_argument("--key")
    ap.add_argument("--list", action="store_true")
    ap.add_argument("--state-only", action="store_true")
    args = ap.parse_args(argv)
    if not args.leveldb.is_dir():
        print(f"leveldb のディレクトリがありません: {args.leveldb}", file=sys.stderr)
        return 2
    found = scan(args.leveldb)
    if args.list:
        for name, text in found.items():
            try:
                saved = json.loads(text).get("saved", "?")
            except (ValueError, AttributeError):
                saved = "?"
            print(f"{name}\t{saved}")
        return 0
    if args.key:
        key = resolve_key(args.key, found)
        if key is None:
            hint = args.key if args.key.startswith(PREFIXES) else " / ".join(p + args.key for p in PREFIXES)
            print(
                f"{hint} は .log にありません (.ldb に移ったか、まだ書かれていない)。ユーザーに「JSON を出す」を貼ってもらう",
                file=sys.stderr,
            )
            return 1
    elif len(found) == 1:
        key = next(iter(found))
    else:
        print("キーを --key で選んでください: " + (", ".join(found) or "(見つかりません)"), file=sys.stderr)
        return 1
    data = json.loads(found[key])
    if args.state_only and isinstance(data, dict) and "state" in data:
        data = data["state"]
    print(json.dumps(data, ensure_ascii=False, indent=1))
    return 0


if __name__ == "__main__":
    sys.exit(main())
