"""open.sh・open.ps1 の unittest。URL の組み立て (#load= の gzip + base64url・#file= の encodeURIComponent)、
上限で #file= に替わること、--print、画面の無いマシンの扱い、xdg-open とクリップボードへの渡し方、
--step (-Step) で付ける &step=N と、図の手順の外の N を止めること、図の JSON のトップに editor が無いときの注意を見る。

open.ps1 は pwsh が PATH にあるときだけ流す (CI の devShell には無い。手元では repo の root で
`nix shell nixpkgs#powershell --command python3 -m unittest discover -s skills/pjp-diagram-pjpd/scripts` で流せる)。
"""

from __future__ import annotations

import base64
import gzip
import json
import os
import re
import shutil
import subprocess
import tempfile
import time
import unittest
import urllib.parse
from pathlib import Path

HERE = Path(__file__).resolve().parent
OPEN_SH = HERE / "open.sh"
OPEN_PS1 = HERE / "open.ps1"
BASE = "https://pollenjp.github.io/pjpd/"

# 図の JSON の先頭に書く editor (references/json-format.md の「editor」)
EDITOR = {
    "name": "pJPD",
    "url": "https://github.com/pollenjp/pjpd",
    "license": "MIT",
}

DIAGRAM = {
    "editor": EDITOR,
    "id": "test-open",
    "title": "テストの図",
    "nodes": [{"id": f"n{i}", "label": f"箱 {i}", "kind": "service"} for i in range(20)],
    "edges": [{"from": f"n{i}", "to": f"n{i + 1}"} for i in range(19)],
}

# 手順 (steps) を 3 つ持つ図。手順のバーの番号は 0 (全体)・1・2・3
STEPS_DIAGRAM = {
    **DIAGRAM,
    "id": "test-open-steps",
    "edges": [{"id": f"e{i}", "from": f"n{i}", "to": f"n{i + 1}"} for i in range(19)],
    "steps": [
        {"id": "s1", "title": "最初", "text": "n0 から n1 へ", "edges": ["e0"]},
        {"id": "s2", "title": "次", "nodes": ["n5"]},
        {"id": "s3", "title": "まとめ", "text": "本文だけ"},
    ],
}

# 開き方を決める環境変数を外した env (テストが手元のブラウザを起こさないように)
CLEAN_ENV = {
    k: v
    for k, v in os.environ.items()
    if k not in ("DISPLAY", "WAYLAND_DISPLAY", "WSL_DISTRO_NAME", "PJPD_OPENER", "PJP_ARCH_EDITOR_OPENER")
}


def on_wsl() -> bool:
    try:
        return "microsoft" in Path("/proc/sys/kernel/osrelease").read_text().lower()
    except OSError:
        return False


def decode_payload(url: str) -> bytes:
    frag = urllib.parse.urlsplit(url).fragment
    assert frag.startswith("load="), url
    # base64url は & を含まないので、後ろの &step=N は切り離せる
    payload = frag[len("load=") :].split("&", 1)[0]
    assert "=" not in payload and "+" not in payload and "/" not in payload, payload
    payload += "=" * (-len(payload) % 4)
    return gzip.decompress(base64.urlsafe_b64decode(payload))


class Base(unittest.TestCase):
    def setUp(self) -> None:
        self.tmp = Path(tempfile.mkdtemp())
        self.addCleanup(shutil.rmtree, self.tmp)
        self.json_path = self.tmp / "日本 語" / "test-open.json"
        self.json_path.parent.mkdir()
        self.json_path.write_text(json.dumps(DIAGRAM, ensure_ascii=False, indent=2) + "\n", encoding="utf-8")

    def run_sh(self, *args: str, env: dict | None = None, cwd: Path | None = None) -> subprocess.CompletedProcess:
        return subprocess.run(
            ["bash", str(OPEN_SH), *args],
            env={**CLEAN_ENV, **(env or {})},
            cwd=cwd,
            capture_output=True,
            text=True,
            stdin=subprocess.DEVNULL,
            timeout=60,
        )


class OpenShPrintTest(Base):
    def test_load_url_round_trips(self):
        r = self.run_sh("--print", str(self.json_path))
        self.assertEqual(r.returncode, 0, r.stderr)
        url = r.stdout.strip()
        self.assertTrue(url.startswith(BASE + "?lang=ja#load="), url)
        self.assertEqual(decode_payload(url), self.json_path.read_bytes())
        self.assertIn("開き方: #load=", r.stderr)

    def test_lang_and_base_url(self):
        r = self.run_sh("--print", "--lang", "en", "--base-url", "http://127.0.0.1:8000/index.html", str(self.json_path))
        self.assertEqual(r.returncode, 0, r.stderr)
        self.assertTrue(r.stdout.startswith("http://127.0.0.1:8000/index.html?lang=en#load="), r.stdout)
        r = self.run_sh("--print", "--lang=en", "--base-url=http://x/?a=1", str(self.json_path))
        self.assertTrue(r.stdout.startswith("http://x/?a=1&lang=en#load="), r.stdout)

    @unittest.skipIf(on_wsl(), "WSL では #file= のパスを \\\\wsl.localhost\\… に替える")
    def test_switches_to_file_over_limit(self):
        r = self.run_sh("--print", str(self.json_path))
        load_len = len(r.stdout.strip())
        # ちょうど上限なら #load= のまま
        r = self.run_sh("--print", "--max-url", str(load_len), str(self.json_path))
        self.assertIn("#load=", r.stdout)
        r = self.run_sh("--print", "--max-url", str(load_len - 1), str(self.json_path))
        self.assertEqual(r.returncode, 0, r.stderr)
        expected = BASE + "?lang=ja#file=" + urllib.parse.quote(str(self.json_path.resolve()), safe="-_.~")
        self.assertEqual(r.stdout.strip(), expected)
        self.assertIn("上限", r.stderr)

    @unittest.skipIf(on_wsl(), "WSL では #file= のパスを \\\\wsl.localhost\\… に替える")
    def test_relative_path_becomes_absolute(self):
        r = self.run_sh("--print", "--max-url", "10", "日本 語/test-open.json", cwd=self.tmp)
        self.assertEqual(r.returncode, 0, r.stderr)
        path = urllib.parse.unquote(urllib.parse.urlsplit(r.stdout.strip()).fragment[len("file=") :])
        self.assertEqual(path, str(self.json_path.resolve()))

    def test_invalid_json_is_not_opened(self):
        for body in ("{bad", "", '{"a": 1,}'):
            with self.subTest(body=body):
                self.json_path.write_text(body, encoding="utf-8")
                r = self.run_sh("--print", str(self.json_path))
                self.assertEqual(r.returncode, 1)
                self.assertEqual(r.stdout, "")
                self.assertIn("JSON として読めない", r.stderr)

    def test_missing_file(self):
        r = self.run_sh("--print", str(self.tmp / "none.json"))
        self.assertEqual(r.returncode, 1)
        self.assertIn("ありません", r.stderr)

    def test_bad_arguments(self):
        for args in (["--lang", "fr"], ["--max-url", "0"], ["--max-url", "abc"], ["--nope"], []):
            with self.subTest(args=args):
                extra = [str(self.json_path)] if args else []
                r = self.run_sh("--print", *args, *extra)
                self.assertEqual(r.returncode, 2, r.stderr)
                self.assertEqual(r.stdout, "")


class StepTest(Base):
    """--step N (-Step N) は #load= と #file= の後ろに &step=N を付け、図の手順の外の N は開かずに止める。"""

    def setUp(self) -> None:
        super().setUp()
        self.steps_path = self.tmp / "steps.json"
        self.steps_path.write_text(json.dumps(STEPS_DIAGRAM, ensure_ascii=False, indent=2) + "\n", encoding="utf-8")

    def test_load_url_gets_step(self):
        for args in (["--step", "2"], ["--step=2"]):
            with self.subTest(args=args):
                r = self.run_sh("--print", *args, str(self.steps_path))
                self.assertEqual(r.returncode, 0, r.stderr)
                url = r.stdout.strip()
                self.assertTrue(url.startswith(BASE + "?lang=ja#load="), url)
                self.assertTrue(url.endswith("&step=2"), url)
                self.assertEqual(decode_payload(url), self.steps_path.read_bytes())

    def test_without_step_has_no_step_part(self):
        r = self.run_sh("--print", str(self.steps_path))
        self.assertEqual(r.returncode, 0, r.stderr)
        self.assertNotIn("step=", r.stdout)

    def test_bounds(self):
        # 0 (全体) と手順の数 (3) は通る。手順の無い図でも 0 は通る (エディタも 0..M を受ける)
        for path, n in ((self.steps_path, "0"), (self.steps_path, "3"), (self.json_path, "0")):
            with self.subTest(path=path.name, n=n):
                r = self.run_sh("--print", "--step", n, str(path))
                self.assertEqual(r.returncode, 0, r.stderr)
                self.assertTrue(r.stdout.strip().endswith(f"&step={n}"), r.stdout)

    def test_out_of_range_is_not_opened(self):
        for path, n, msg in (
            (self.steps_path, "4", "0 (全体) から 3 (手順の数) まで"),
            (self.json_path, "1", "手順 (steps) がありません"),
        ):
            with self.subTest(path=path.name, n=n):
                r = self.run_sh("--print", "--step", n, str(path))
                self.assertEqual(r.returncode, 2, r.stderr)
                self.assertEqual(r.stdout, "")
                self.assertIn(msg, r.stderr)

    def test_bad_values(self):
        for n in ("-1", "abc", "01", "1.5", "", "99999999999999999999"):
            with self.subTest(n=n):
                r = self.run_sh("--print", "--step", n, str(self.steps_path))
                self.assertEqual(r.returncode, 2, r.stderr)
                self.assertEqual(r.stdout, "")
        r = self.run_sh("--print", str(self.steps_path), "--step")
        self.assertEqual(r.returncode, 2, r.stderr)

    @unittest.skipIf(on_wsl(), "WSL では #file= のパスを \\\\wsl.localhost\\… に替える")
    def test_file_url_gets_step_and_limit_counts_it(self):
        r = self.run_sh("--print", "--step", "1", str(self.steps_path))
        load_len = len(r.stdout.strip())
        # 上限は &step=1 を含めた長さで比べる
        r = self.run_sh("--print", "--step", "1", "--max-url", str(load_len), str(self.steps_path))
        self.assertIn("#load=", r.stdout)
        r = self.run_sh("--print", "--step", "1", "--max-url", str(load_len - 1), str(self.steps_path))
        self.assertEqual(r.returncode, 0, r.stderr)
        expected = (
            BASE
            + "?lang=ja#file="
            + urllib.parse.quote(str(self.steps_path.resolve()), safe="-_.~")
            + "&step=1"
        )
        self.assertEqual(r.stdout.strip(), expected)

    def test_headless_prints_step_url(self):
        r = self.run_sh("--step", "3", str(self.steps_path), env={"PJPD_OPENER": "none"})
        self.assertEqual(r.returncode, 0, r.stderr)
        url = r.stdout.strip().splitlines()[1]
        self.assertTrue(url.endswith("&step=3"), url)

    def test_wsl_passes_step_to_open_ps1(self):
        # WSL は open.ps1 に任せるので、-Step を渡すこと (と -MaxUrl を渡さないこと) を偽の powershell.exe で見る
        bindir = self.tmp / "bin"
        bindir.mkdir()
        log = self.tmp / "ps-args"
        (bindir / "powershell.exe").write_text(f'#!/bin/sh\nprintf "%s\\n" "$@" > "{log}"\n')
        (bindir / "wslpath").write_text('#!/bin/sh\nprintf "W:%s\\n" "$2"\n')
        for f in bindir.iterdir():
            f.chmod(0o755)
        env = {"PATH": f"{bindir}:{os.environ['PATH']}", "PJPD_OPENER": "wsl"}
        r = self.run_sh("--step", "2", str(self.steps_path), env=env)
        self.assertEqual(r.returncode, 0, r.stderr)
        args = log.read_text().splitlines()
        self.assertEqual(args[args.index("-Step") + 1], "2")
        self.assertNotIn("-MaxUrl", args)
        self.assertEqual(args[-1], f"W:{self.steps_path.resolve()}")

    @unittest.skipUnless(shutil.which("pwsh"), "pwsh が無い")
    def test_ps1_matches_open_sh(self):
        cmd = ["pwsh", "-NoProfile", "-NonInteractive", "-File", str(OPEN_PS1), "-Print"]
        common = dict(env=CLEAN_ENV, capture_output=True, text=True, encoding="utf-8", stdin=subprocess.DEVNULL, timeout=120)
        for extra in (["-Step", "2"], ["-Step", "0"], ["-Step", "3", "-MaxUrl", "10"]):
            with self.subTest(extra=extra):
                ps = subprocess.run([*cmd, *extra, str(self.steps_path)], **common)
                self.assertEqual(ps.returncode, 0, ps.stderr)
                sh_args = ["--step", extra[1]] + (["--max-url", "10"] if "-MaxUrl" in extra else [])
                sh = self.run_sh("--print", *sh_args, str(self.steps_path))
                if "-MaxUrl" in extra:
                    self.assertEqual(ps.stdout.strip(), sh.stdout.strip())
                else:
                    # gzip のバイト列は .NET と gzip で違うので、#load= は戻した中身と後ろの &step=N で比べる
                    self.assertEqual(decode_payload(ps.stdout.strip()), self.steps_path.read_bytes())
                    self.assertTrue(ps.stdout.strip().endswith(f"&step={extra[1]}"), ps.stdout)
        # 1 つだけの手順も配列として数える (ConvertFrom-Json の 1 要素の配列)
        one = self.tmp / "one-step.json"
        one.write_text(json.dumps({**STEPS_DIAGRAM, "steps": STEPS_DIAGRAM["steps"][:1]}), encoding="utf-8")
        ps = subprocess.run([*cmd, "-Step", "1", str(one)], **common)
        self.assertEqual(ps.returncode, 0, ps.stderr)
        self.assertTrue(ps.stdout.strip().endswith("&step=1"), ps.stdout)
        for path, n, msg in (
            (self.steps_path, "4", "0 (全体) から 3 (手順の数) まで"),
            (self.json_path, "1", "手順 (steps) がありません"),
            (self.steps_path, "abc", "0 以上の整数"),
            (self.steps_path, "-1", "0 以上の整数"),
        ):
            with self.subTest(path=path.name, n=n):
                ps = subprocess.run([*cmd, "-Step", n, str(path)], **common)
                self.assertEqual(ps.returncode, 2, ps.stderr)
                self.assertEqual(ps.stdout, "")
                self.assertIn(msg, ps.stderr)


class SaveRootWarningTest(Base):
    """元の JSON を保存先の外 (scratchpad など) に置いたときは注意を出す。止めはしない。"""

    def saved_copy(self) -> tuple[Path, Path]:
        home = self.tmp / "home"
        saved = home / ".cache" / "pjp-diagram-pjpd" / "test-open" / "test-open.json"
        saved.parent.mkdir(parents=True)
        saved.write_bytes(self.json_path.read_bytes())
        return home, saved

    def test_sh_warns_outside_save_root(self):
        home, _ = self.saved_copy()
        r = self.run_sh("--print", str(self.json_path), env={"HOME": str(home)})
        self.assertEqual(r.returncode, 0, r.stderr)
        self.assertIn("保存先", r.stderr)
        self.assertIn("の外にあります", r.stderr)
        self.assertEqual(decode_payload(r.stdout.strip()), self.json_path.read_bytes())

    def test_sh_quiet_inside_save_root(self):
        home, saved = self.saved_copy()
        r = self.run_sh("--print", str(saved), env={"HOME": str(home)})
        self.assertEqual(r.returncode, 0, r.stderr)
        self.assertNotIn("の外にあります", r.stderr)

    @unittest.skipUnless(shutil.which("pwsh"), "pwsh が無い")
    def test_ps1_warns_only_outside_save_root(self):
        home, saved = self.saved_copy()
        cmd = ["pwsh", "-NoProfile", "-NonInteractive", "-File", str(OPEN_PS1), "-Print"]
        env = {**CLEAN_ENV, "LOCALAPPDATA": str(self.tmp / "localappdata")}
        common = dict(env=env, capture_output=True, text=True, encoding="utf-8", stdin=subprocess.DEVNULL, timeout=120)
        out = subprocess.run([*cmd, str(self.json_path)], **common)
        self.assertEqual(out.returncode, 0, out.stderr)
        self.assertIn("の外にあります", out.stderr)
        # WSL から渡る ~/.cache/pjp-diagram-pjpd/… の形と、%LOCALAPPDATA% の下は保存先と見る
        lad = self.tmp / "localappdata" / "pjp-diagram-pjpd" / "test-open" / "test-open.json"
        lad.parent.mkdir(parents=True)
        lad.write_bytes(self.json_path.read_bytes())
        for p in (saved, lad):
            with self.subTest(p=p):
                r = subprocess.run([*cmd, str(p)], **common)
                self.assertEqual(r.returncode, 0, r.stderr)
                self.assertNotIn("の外にあります", r.stderr)


class EditorWarningTest(Base):
    """図の JSON のトップに editor が無ければ注意を 1 行出す。止めない・終了コードを変えない・ファイルを書き換えない。"""

    def write_without_editor(self) -> bytes:
        doc = {k: v for k, v in DIAGRAM.items() if k != "editor"}
        self.json_path.write_text(json.dumps(doc, ensure_ascii=False, indent=2) + "\n", encoding="utf-8")
        return self.json_path.read_bytes()

    def assert_warned(self, r: subprocess.CompletedProcess, before: bytes) -> None:
        self.assertEqual(r.returncode, 0, r.stderr)
        lines = [line for line in r.stderr.splitlines() if "editor がありません" in line]
        self.assertEqual(len(lines), 1, r.stderr)
        # 何を足せばよいか (editor の中身と、形の書いてある json-format.md) が分かる
        self.assertIn('"editor": ' + json.dumps(EDITOR), lines[0])
        self.assertIn("json-format.md の「editor」", lines[0])
        self.assertTrue((HERE.parent / "references" / "json-format.md").is_file())
        self.assertIn(str((HERE.parent / "references" / "json-format.md").resolve()), lines[0])
        # 開くのは止めない (URL は今までどおり)・ファイルは書き換えない
        self.assertEqual(decode_payload(r.stdout.strip().splitlines()[-1]), before)
        self.assertEqual(self.json_path.read_bytes(), before)

    def test_sh_warns_without_editor(self):
        before = self.write_without_editor()
        self.assert_warned(self.run_sh("--print", str(self.json_path)), before)

    def test_sh_warns_without_editor_when_opening(self):
        # --print でない開き方 (画面の無いマシン) でも出す
        before = self.write_without_editor()
        self.assert_warned(self.run_sh(str(self.json_path), env={"PJPD_OPENER": "none"}), before)

    def test_sh_quiet_with_editor(self):
        r = self.run_sh("--print", str(self.json_path))
        self.assertEqual(r.returncode, 0, r.stderr)
        self.assertNotIn("editor がありません", r.stderr)

    def test_sh_warns_for_non_object_top(self):
        # トップが配列の JSON にも editor は無い (エディタは誤りにするが、開くかどうかは今までどおり)
        self.json_path.write_text("[]\n", encoding="utf-8")
        r = self.run_sh("--print", str(self.json_path))
        self.assertEqual(r.returncode, 0, r.stderr)
        self.assertIn("editor がありません", r.stderr)

    @unittest.skipUnless(shutil.which("pwsh"), "pwsh が無い")
    def test_ps1_warns_only_without_editor(self):
        cmd = ["pwsh", "-NoProfile", "-NonInteractive", "-File", str(OPEN_PS1), "-Print", str(self.json_path)]
        common = dict(env=CLEAN_ENV, capture_output=True, text=True, encoding="utf-8", stdin=subprocess.DEVNULL, timeout=120)
        quiet = subprocess.run(cmd, **common)
        self.assertEqual(quiet.returncode, 0, quiet.stderr)
        self.assertNotIn("editor がありません", quiet.stderr)
        before = self.write_without_editor()
        self.assert_warned(subprocess.run(cmd, **common), before)


class NoJsonToolTest(Base):
    """python3 も jq も無いとき: repo の配置 (3 つ上に nix/flake.nix) でなければ、nix の案内を出さずに入れるよう出す"""

    def make_path(self) -> str:
        # PATH の道具を python・jq・nix を除いて 1 つのディレクトリへ張る
        bin_dir = self.tmp / "bin"
        bin_dir.mkdir()
        skip = re.compile(r"^(python[0-9.]*|jq|nix)$")
        for d in os.environ.get("PATH", "").split(os.pathsep):
            if not d or not os.path.isdir(d):
                continue
            for name in os.listdir(d):
                src = os.path.join(d, name)
                dst = bin_dir / name
                if skip.match(name) or dst.exists() or not (os.path.isfile(src) and os.access(src, os.X_OK)):
                    continue
                dst.symlink_to(src)
        return str(bin_dir)

    def run_copy(self, with_flake: bool) -> subprocess.CompletedProcess:
        root = self.tmp / "repo"
        scripts = root / "skills" / "pjp-diagram-pjpd" / "scripts"
        scripts.mkdir(parents=True)
        shutil.copy(OPEN_SH, scripts / "open.sh")
        if with_flake:
            (root / "nix").mkdir()
            (root / "nix" / "flake.nix").write_text("{}\n", encoding="utf-8")
        return subprocess.run(
            ["bash", str(scripts / "open.sh"), "--print", str(self.json_path)],
            env={**CLEAN_ENV, "PATH": self.make_path()},
            capture_output=True,
            text=True,
            stdin=subprocess.DEVNULL,
            timeout=60,
        )

    def test_without_repo_flake(self):
        r = self.run_copy(with_flake=False)
        self.assertEqual(r.returncode, 1, r.stderr)
        self.assertIn("python3 か jq を入れてください", r.stderr)
        self.assertNotIn("nix", r.stderr)
        self.assertNotIn("flake のディレクトリがありません", r.stderr)

    def test_repo_flake_without_nix(self):
        r = self.run_copy(with_flake=True)
        self.assertEqual(r.returncode, 1, r.stderr)
        self.assertIn("python3 か jq を入れてください", r.stderr)
        self.assertIn("devShell へ入り直します", r.stderr)


class EditorDocsTest(unittest.TestCase):
    """editor の値は SKILL.md・json-format.md・open.sh・open.ps1 に同じものを書く。文書の側をこの試験の EDITOR と照らす。"""

    def test_json_format_examples_start_with_editor(self):
        text = (HERE.parent / "references" / "json-format.md").read_text(encoding="utf-8")
        blocks = re.findall(r"```json\n(.*?)```", text, flags=re.S)
        # 形の例 (図の JSON の全体) は先頭のキーが editor
        whole = [json.loads(b) for b in blocks if b.lstrip().startswith("{") and '"nodes": [' in b]
        self.assertTrue(whole)
        for doc in whole:
            self.assertEqual(next(iter(doc)), "editor")
            self.assertEqual(doc["editor"], EDITOR)
        # 「editor」の節の写す形
        snippet = [b for b in blocks if b.lstrip().startswith('"editor"')]
        self.assertEqual(len(snippet), 1)
        self.assertEqual(json.loads("{" + snippet[0] + "}")["editor"], EDITOR)

    def test_skill_md_has_editor(self):
        text = (HERE.parent / "SKILL.md").read_text(encoding="utf-8")
        self.assertIn(json.dumps(EDITOR), text)


class OpenShOpenerTest(Base):
    def fake_bin(self) -> tuple[Path, Path]:
        """引数を記録する xdg-open・open と、stdin を記録する xclip・pbcopy を置いた bin と記録の置き場を返す。"""
        bindir = self.tmp / "bin"
        bindir.mkdir()
        log = self.tmp / "log"
        log.mkdir()
        (bindir / "xdg-open").write_text(f'#!/bin/sh\nprintf "%s" "$1" > "{log}/xdg-open.tmp"\nmv "{log}/xdg-open.tmp" "{log}/xdg-open"\n')
        (bindir / "xclip").write_text(f'#!/bin/sh\ncat > "{log}/xclip"\n')
        (bindir / "open").write_text(f'#!/bin/sh\nprintf "%s" "$1" > "{log}/open"\n')
        (bindir / "pbcopy").write_text(f'#!/bin/sh\ncat > "{log}/pbcopy"\n')
        for f in bindir.iterdir():
            f.chmod(0o755)
        return bindir, log

    def wait_for(self, path: Path) -> str:
        for _ in range(100):
            if path.exists():
                return path.read_text()
            time.sleep(0.05)
        self.fail(f"{path} ができなかった")

    def test_headless_prints_load_url(self):
        r = self.run_sh(str(self.json_path), env={"PJPD_OPENER": "none"})
        self.assertEqual(r.returncode, 0, r.stderr)
        lines = r.stdout.strip().splitlines()
        self.assertIn("画面の無いマシン", lines[0])
        self.assertEqual(decode_payload(lines[1]), self.json_path.read_bytes())

    def test_legacy_opener_env_fallback(self):
        r = self.run_sh(str(self.json_path), env={"PJP_ARCH_EDITOR_OPENER": "none"})
        self.assertEqual(r.returncode, 0, r.stderr)
        lines = r.stdout.strip().splitlines()
        self.assertIn("画面の無いマシン", lines[0])
        self.assertEqual(decode_payload(lines[1]), self.json_path.read_bytes())

    def test_headless_file_mode_asks_to_copy(self):
        r = self.run_sh("--max-url", "10", str(self.json_path), env={"PJPD_OPENER": "none"})
        self.assertEqual(r.returncode, 3, r.stderr)
        self.assertNotIn("https://", r.stdout)
        self.assertIn("ファイルを写し", r.stdout)

    def test_auto_detects_headless(self):
        r = self.run_sh(str(self.json_path), env={"PATH": os.environ["PATH"]})
        if on_wsl():
            self.skipTest("WSL では open.ps1 に任せる")
        self.assertEqual(r.returncode, 0, r.stderr)
        self.assertIn("画面の無いマシン", r.stdout)

    def test_xdg_open_gets_full_url(self):
        bindir, log = self.fake_bin()
        env = {"PATH": f"{bindir}:{os.environ['PATH']}", "DISPLAY": ":99"}
        r = self.run_sh(str(self.json_path), env=env)
        self.assertEqual(r.returncode, 0, r.stderr)
        self.assertIn("開き方: #load=", r.stdout)
        url = self.wait_for(log / "xdg-open")
        self.assertEqual(decode_payload(url), self.json_path.read_bytes())
        self.assertFalse((log / "xclip").exists())

    def test_xdg_open_file_mode_copies_path(self):
        bindir, log = self.fake_bin()
        env = {"PATH": f"{bindir}:{os.environ['PATH']}", "DISPLAY": ":99"}
        r = self.run_sh("--max-url", "10", str(self.json_path), env=env)
        self.assertEqual(r.returncode, 0, r.stderr)
        url = self.wait_for(log / "xdg-open")
        self.assertIn("#file=", url)
        self.assertEqual((log / "xclip").read_text(), str(self.json_path.resolve()))
        self.assertIn("クリップボードにも入れた", r.stdout)
        # ファイル選択は開いた直後に一覧へ focus があるので、場所の欄へ移る手を添える
        self.assertIn("Ctrl+L (場所の欄に移る) → Ctrl+V → Enter", r.stdout)

    def test_mac_file_mode_steps(self):
        bindir, log = self.fake_bin()
        env = {"PATH": f"{bindir}:{os.environ['PATH']}", "PJPD_OPENER": "mac"}
        r = self.run_sh("--max-url", "10", str(self.json_path), env=env)
        self.assertEqual(r.returncode, 0, r.stderr)
        self.assertIn("#file=", (log / "open").read_text())
        self.assertEqual((log / "pbcopy").read_text(), str(self.json_path.resolve()))
        self.assertIn("Cmd+Shift+G (場所の欄に移る) → Cmd+V → Enter", r.stdout)


class OpenPs1EncodingTest(unittest.TestCase):
    def test_ps1_has_utf8_bom(self):
        data = OPEN_PS1.read_bytes()
        self.assertTrue(data.startswith(b"\xef\xbb\xbf"), "open.ps1 は BOM つきの UTF-8 で置く (Windows PowerShell 5.1 のため)")
        data[3:].decode("utf-8")

    def test_ps1_file_steps_use_alt_n(self):
        # Windows のファイル選択は開いた直後に一覧へ focus があり、Alt+N で「ファイル名」の欄に移らないと貼れない
        # (Windows で確かめた)。その分岐は Windows でしか通らないので、文を直に見る
        text = OPEN_PS1.read_text(encoding="utf-8-sig")
        self.assertIn("Alt+N (「ファイル名」の欄に移る) → Ctrl+V → Enter", text)


@unittest.skipUnless(shutil.which("pwsh"), "pwsh が無い")
class OpenPs1Test(Base):
    def run_ps1(self, *args: str, env: dict | None = None) -> subprocess.CompletedProcess:
        return subprocess.run(
            ["pwsh", "-NoProfile", "-NonInteractive", "-File", str(OPEN_PS1), *args],
            env={**CLEAN_ENV, **(env or {})},
            capture_output=True,
            text=True,
            encoding="utf-8",
            stdin=subprocess.DEVNULL,
            timeout=120,
        )

    def test_print_matches_open_sh(self):
        r = self.run_ps1("-Print", "-Lang", "en", str(self.json_path))
        self.assertEqual(r.returncode, 0, r.stderr)
        url = r.stdout.strip()
        self.assertTrue(url.startswith(BASE + "?lang=en#load="), url)
        self.assertEqual(decode_payload(url), self.json_path.read_bytes())

    def test_file_mode_matches_open_sh(self):
        r = self.run_ps1("-Print", "-MaxUrl", "10", str(self.json_path))
        self.assertEqual(r.returncode, 0, r.stderr)
        sh = self.run_sh("--print", "--max-url", "10", str(self.json_path))
        self.assertEqual(r.stdout.strip(), sh.stdout.strip())

    def test_invalid_json_is_not_opened(self):
        self.json_path.write_text("{bad", encoding="utf-8")
        r = self.run_ps1("-Print", str(self.json_path))
        self.assertEqual(r.returncode, 1)
        self.assertEqual(r.stdout, "")

    def test_bad_lang(self):
        r = self.run_ps1("-Print", "-Lang", "fr", str(self.json_path))
        self.assertEqual(r.returncode, 2)

    def test_none_opener_prints_url(self):
        for var in ("PJPD_OPENER", "PJP_ARCH_EDITOR_OPENER"):
            with self.subTest(var=var):
                r = self.run_ps1(str(self.json_path), env={var: "none"})
                self.assertEqual(r.returncode, 0, r.stderr)
                lines = r.stdout.strip().splitlines()
                self.assertEqual(decode_payload(lines[1]), self.json_path.read_bytes())


if __name__ == "__main__":
    unittest.main()
