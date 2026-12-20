"""recover_from_chrome.py の unittest。leveldb の log を手で組み、Chrome の localStorage の形で読めるかを見る。

新プレフィックス `pjpd:` (GitHub Pages origin・file://) と旧プレフィックス `arch-diagram-editor:`・`pjp-arch-editor:` のすべてを検証する。
"""

from __future__ import annotations

import contextlib
import io
import json
import struct
import tempfile
import unittest
from pathlib import Path

import recover_from_chrome as rc


def varint(n: int) -> bytes:
    out = b""
    while True:
        b = n & 0x7F
        n >>= 7
        if n:
            out += bytes([b | 0x80])
        else:
            return out + bytes([b])


def ls_key(name: str, origin: str = "file://") -> bytes:
    return b"_" + origin.encode("latin-1") + b"\x00\x01" + name.encode("latin-1")


def ls_val(text: str, utf16: bool) -> bytes:
    return b"\x00" + text.encode("utf-16-le") if utf16 else b"\x01" + text.encode("latin-1")


def batch(seq: int, puts: list[tuple[bytes, bytes]]) -> bytes:
    body = struct.pack("<QI", seq, len(puts))
    for k, v in puts:
        body += b"\x01" + varint(len(k)) + k + varint(len(v)) + v
    return body


def log_file(records: list[bytes]) -> bytes:
    """論理レコードを、32KB の block をまたぐときは FIRST / MIDDLE / LAST に割って並べる (checksum は読まないので 0)。"""
    out = b""
    for rec in records:
        first = True
        while True:
            left = rc.BLOCK - len(out) % rc.BLOCK
            if left < 7:
                out += b"\x00" * left
                continue
            room = left - 7
            part, rec = rec[:room], rec[room:]
            kind = (1 if not rec else 2) if first else (4 if not rec else 3)
            out += struct.pack("<IHB", 0, len(part), kind) + part
            first = False
            if not rec:
                break
    return out


class RecoverTest(unittest.TestCase):
    def scan(self, data: bytes) -> dict[str, str]:
        with tempfile.TemporaryDirectory() as tmp:
            Path(tmp, "000003.log").write_bytes(data)
            return rc.scan(Path(tmp))

    def run_cli(self, data: bytes, extra_args: list[str]) -> tuple[int, str, str]:
        with tempfile.TemporaryDirectory() as tmp:
            Path(tmp, "000003.log").write_bytes(data)
            stdout = io.StringIO()
            stderr = io.StringIO()
            with contextlib.redirect_stdout(stdout), contextlib.redirect_stderr(stderr):
                code = rc.main([tmp, *extra_args])
            return code, stdout.getvalue(), stderr.getvalue()

    def test_last_write_wins_and_utf16(self):
        old = json.dumps({"v": 2, "state": {"nodes": []}})
        new = json.dumps({"v": 2, "state": {"nodes": [{"id": "箱"}]}}, ensure_ascii=False)
        data = log_file([
            batch(1, [(ls_key("pjp-arch-editor:a"), ls_val(old, False))]),
            batch(2, [(ls_key("other-key"), ls_val("x", False)), (ls_key("pjp-arch-editor:a"), ls_val(new, True))]),
        ])
        self.assertEqual(self.scan(data), {"pjp-arch-editor:a": new})

    def test_record_split_across_blocks(self):
        big = json.dumps({"v": 2, "state": {"nodes": [{"id": "n%d" % i, "label": "名前" * 20} for i in range(800)]}}, ensure_ascii=False)
        self.assertGreater(len(big) * 2, 2 * rc.BLOCK)  # MIDDLE も出る大きさ
        data = log_file([batch(1, [(ls_key("pjp-arch-editor:big"), ls_val(big, True))])])
        self.assertEqual(self.scan(data)["pjp-arch-editor:big"], big)

    def test_two_diagrams(self):
        data = log_file([batch(1, [(ls_key("pjp-arch-editor:a"), ls_val("{}", False)), (ls_key("pjp-arch-editor:b"), ls_val("[]", False))])])
        self.assertEqual(sorted(self.scan(data)), ["pjp-arch-editor:a", "pjp-arch-editor:b"])

    def test_new_prefix_github_pages_and_legacy_coexist(self):
        pages_origin = "https://pollenjp.github.io"
        v_pjpd = json.dumps({"v": 2, "saved": "2026-12-20T10:00:00Z", "state": {"nodes": [{"id": "gw"}]}}, ensure_ascii=False)
        v_mid = json.dumps({"v": 2, "saved": "2026-12-08T10:00:00Z", "state": {"nodes": [{"id": "api"}]}}, ensure_ascii=False)
        v_old = json.dumps({"v": 2, "saved": "2026-12-07T09:00:00Z", "state": {"nodes": [{"id": "db"}]}}, ensure_ascii=False)
        data = log_file([
            batch(
                1,
                [
                    (ls_key("pjpd:lang", origin=pages_origin), ls_val("ja", False)),
                    (ls_key("pjpd:theme", origin=pages_origin), ls_val("dark", False)),
                    (ls_key("pjpd:toolbar", origin=pages_origin), ls_val("compact", False)),
                    (ls_key("pjpd:system:view", origin=pages_origin), ls_val('{"all":true}', False)),
                    (ls_key("arch-diagram-editor:lang", origin=pages_origin), ls_val("ja", False)),
                    (ls_key("arch-diagram-editor:theme", origin=pages_origin), ls_val("light", False)),
                    (ls_key("arch-diagram-editor:toolbar", origin=pages_origin), ls_val("full", False)),
                    (ls_key("arch-diagram-editor:webapp:view", origin=pages_origin), ls_val('{"all":true}', False)),
                    (ls_key("pjp-arch-editor:legacy:view", origin="file://"), ls_val('{"all":false}', False)),
                    (ls_key("pjpd:system", origin=pages_origin), ls_val(v_pjpd, False)),
                    (ls_key("arch-diagram-editor:webapp", origin=pages_origin), ls_val(v_mid, False)),
                    (ls_key("pjp-arch-editor:legacy", origin="file://"), ls_val(v_old, False)),
                ],
            )
        ])
        self.assertEqual(
            self.scan(data),
            {
                "pjpd:system": v_pjpd,
                "arch-diagram-editor:webapp": v_mid,
                "pjp-arch-editor:legacy": v_old,
            },
        )

    def test_cli_list_and_single_auto_select_ignores_auxiliary_keys(self):
        pages_origin = "https://pollenjp.github.io"
        payload = {"v": 2, "saved": "2026-12-20T11:22:33Z", "state": {"nodes": [{"id": "web"}]}}
        data = log_file([
            batch(
                1,
                [
                    (ls_key("pjpd:lang", origin=pages_origin), ls_val("ja", False)),
                    (ls_key("pjpd:theme", origin=pages_origin), ls_val("dark", False)),
                    (ls_key("pjpd:toolbar", origin=pages_origin), ls_val("1", False)),
                    (ls_key("pjpd:only:view", origin=pages_origin), ls_val('{"all":true}', False)),
                    (ls_key("arch-diagram-editor:lang", origin=pages_origin), ls_val("ja", False)),
                    (ls_key("pjpd:only", origin=pages_origin), ls_val(json.dumps(payload), False)),
                ],
            )
        ])
        code, out, err = self.run_cli(data, ["--list"])
        self.assertEqual(code, 0, err)
        self.assertEqual(out.strip(), "pjpd:only\t2026-12-20T11:22:33Z")

        # 補助キー (:lang / :theme / :toolbar / :view) があっても図が 1 件だけなら --key 省略で自動選択される
        code, out, err = self.run_cli(data, ["--state-only"])
        self.assertEqual(code, 0, err)
        self.assertEqual(json.loads(out), {"nodes": [{"id": "web"}]})

    def test_cli_key_resolution_new_and_legacy(self):
        pages_origin = "https://pollenjp.github.io"
        pjpd_same = {"v": 2, "saved": "2026-12-20T12:00:00Z", "state": {"nodes": [{"id": "from-pjpd"}]}}
        mid_same = {"v": 2, "saved": "2026-12-08T12:00:00Z", "state": {"nodes": [{"id": "from-arch-diagram"}]}}
        old_same = {"v": 2, "saved": "2026-12-06T12:00:00Z", "state": {"nodes": [{"id": "from-old"}]}}
        mid_only = {"v": 2, "saved": "2026-12-08T13:00:00Z", "state": {"nodes": [{"id": "mid-only"}]}}
        old_only = {"v": 2, "saved": "2026-12-05T12:00:00Z", "state": {"nodes": [{"id": "legacy-only"}]}}
        data = log_file([
            batch(
                1,
                [
                    (ls_key("pjp-arch-editor:same", origin="file://"), ls_val(json.dumps(old_same), False)),
                    (ls_key("arch-diagram-editor:same", origin=pages_origin), ls_val(json.dumps(mid_same), False)),
                    (ls_key("pjpd:same", origin=pages_origin), ls_val(json.dumps(pjpd_same), False)),
                    (ls_key("arch-diagram-editor:mid-only", origin=pages_origin), ls_val(json.dumps(mid_only), False)),
                    (ls_key("pjp-arch-editor:old-only", origin="file://"), ls_val(json.dumps(old_only), False)),
                ],
            )
        ])

        # プレフィックス無しで複数に同名 id があるときは新プレフィックス (pjpd:) 優先
        code, out, err = self.run_cli(data, ["--key", "same", "--state-only"])
        self.assertEqual(code, 0, err)
        self.assertEqual(json.loads(out), {"nodes": [{"id": "from-pjpd"}]})

        # 旧プレフィックスにしか無い id もプレフィックス無しで取れる
        code, out, err = self.run_cli(data, ["--key", "mid-only", "--state-only"])
        self.assertEqual(code, 0, err)
        self.assertEqual(json.loads(out), {"nodes": [{"id": "mid-only"}]})

        code, out, err = self.run_cli(data, ["--key", "old-only", "--state-only"])
        self.assertEqual(code, 0, err)
        self.assertEqual(json.loads(out), {"nodes": [{"id": "legacy-only"}]})

        # プレフィックス明示なら指定側を厳密に取り出す
        code, out, err = self.run_cli(data, ["--key", "pjpd:same", "--state-only"])
        self.assertEqual(code, 0, err)
        self.assertEqual(json.loads(out), {"nodes": [{"id": "from-pjpd"}]})

        code, out, err = self.run_cli(data, ["--key", "arch-diagram-editor:same", "--state-only"])
        self.assertEqual(code, 0, err)
        self.assertEqual(json.loads(out), {"nodes": [{"id": "from-arch-diagram"}]})

        code, out, err = self.run_cli(data, ["--key", "pjp-arch-editor:same", "--state-only"])
        self.assertEqual(code, 0, err)
        self.assertEqual(json.loads(out), {"nodes": [{"id": "from-old"}]})

        # 存在しないキーは終了コード 1 で全プレフィックス候補を案内
        code, _, err = self.run_cli(data, ["--key", "missing"])
        self.assertEqual(code, 1)
        self.assertIn("pjpd:missing", err)
        self.assertIn("arch-diagram-editor:missing", err)
        self.assertIn("pjp-arch-editor:missing", err)


if __name__ == "__main__":
    unittest.main()
