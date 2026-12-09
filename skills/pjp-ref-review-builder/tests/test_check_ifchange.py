"""雛形の check_ifchange.py (<name>.LINT.IfChange / ThenChange の印の検査) を、一時的な git の repo で確かめる。

確かめること:

- 頭の名前は skill のディレクトリの名前から決まり、--name で替えられる。決まらなければ終了コード 2
- 行の頭のコメント (//・#・--・;・/* */・<!-- -->。開きの直後に空白が無くてもよい) の印を、md・html・CRLF・BOM・-diff の属性の
  ファイルも含めて読む。ほかの名前 (名前の一部が重なるもの err.LINT.・x-name.LINT. も)・頭の名前の無い LINT.IfChange・置き字の
  <name> は数えない。頭の名前が印の形でない所 (行の途中・文の中) にあれば落とす。color.ui=always の設定でも読む
- 塊の名前が無い・閉じていない・対の無い ThenChange・入れ子・名前の重なり・相手が無い・相手の塊が無い・自分を指す・相手の形の
  誤り・相手が指し返さない を落とす。追っていない新しいファイルも相手として数える
- --base: 塊の中だけを変えて相手を変えないと落ち、相手も変えると通る。印の行だけの変更 (印の行を動かして塊を広げる狭めるも)・
  塊をファイルの中で動かしただけ・相手の塊を消して印を直したもの・ファイルを動かして相手のパスを直したもの は通る。diff の設定 (interHunkContext) や改ページの字に
  左右されない。commit の message の行の頭の NO_IFTTT=<わけ> で飛ばし、行の途中のものでは飛ばさない。空の --base は終了コード 2
"""

from __future__ import annotations

import shutil
import unittest

from helpers import SKILL, RepoCase, text

N = SKILL  # 印の頭の名前 (skill のディレクトリの名前から決まる)


def block(comment: str, name: str, targets: str, body: str = "x = 1", end: str = "") -> str:
    tail = f" {end}" if end else ""
    return (
        f"{comment} {N}.LINT.IfChange({name}){tail}\n{body}\n{comment} {N}.LINT.ThenChange({targets}){tail}\n"
    )


class CheckerCase(RepoCase):
    def check(self, *args: str):
        return self.run_py(self.checker, *args)

    def assert_ok(self, proc) -> None:
        self.assertEqual(proc.returncode, 0, text(proc))
        self.assertIn("通る", text(proc))

    def assert_problem(self, proc, *needles: str) -> None:
        self.assertEqual(proc.returncode, 1, text(proc))
        for needle in needles:
            self.assertIn(needle, text(proc))


class TestLint(CheckerCase):
    def test_pairs_across_languages_pass(self) -> None:
        self.write("src/kind.rs", "enum Kind {}\n" + block("//", "kind", "scripts/read.py:kind, docs/kinds.md:kind"))
        self.write("scripts/read.py", block("#", "kind", "src/kind.rs:kind"))
        self.write("docs/kinds.md", "# Kinds\n\n" + block("<!--", "kind", "src/kind.rs:kind", "| a |", "-->"))
        self.write("web/index.html", block("<!--", "label", "web/app.css:label", "<p>a</p>", "-->"))
        self.write("web/app.css", block("/*", "label", "web/index.html:label", "p {}", "*/"))
        self.write("db/schema.sql", block("--", "cols", "conf/app.ini:cols", "CREATE TABLE t (a int);"))
        self.write("conf/app.ini", block(";", "cols", "db/schema.sql:cols", "a = 1"))
        self.commit_all("pairs")
        proc = self.check("--list")
        self.assert_ok(proc)
        self.assertIn("塊 7", text(proc))
        self.assertIn("src/kind.rs:2: IfChange(kind) -> scripts/read.py:kind, docs/kinds.md:kind", text(proc))

    def test_other_names_and_placeholders_are_ignored(self) -> None:
        self.write(
            "docs/rules.md",
            "印は `<name>.LINT.IfChange(<塊の名前>)` と書く。\n\n"
            "```\n// <name>.LINT.IfChange(kind)\n// <name>.LINT.ThenChange(src/a.rs:kind)\n```\n",
        )
        self.write("vendor/lib.cc", "// LINT.IfChange\nint a;\n// LINT.ThenChange(//other/file.cc)\n")
        self.write("src/b.py", "# other.LINT.IfChange(x)\n# other.LINT.ThenChange(nowhere.py:x)\n")
        self.commit_all("ignored")
        self.assert_ok(self.check())

    def test_name_outside_a_marker_line_fails(self) -> None:
        self.write("docs/rules.md", f"印は `{N}.LINT.IfChange(kind)` と書く。\n")
        self.write("src/a.rs", f"let a = 1; // {N}.LINT.IfChange(a)\n")
        self.write("src/b.css", f"/* {N}.LINT.IfChange(b)\n")
        self.commit_all("bad")
        self.assert_problem(
            self.check(),
            "docs/rules.md:1: ",
            "src/a.rs:1: ",
            "<name> の置き字",
            "src/b.css:1: コメント /* … */ は印と同じ行で閉じます",
        )

    def test_structure_problems(self) -> None:
        self.write("a.py", f"# {N}.LINT.IfChange()\nx\n# {N}.LINT.ThenChange(b.py:b)\n")
        self.write("b.py", f"# {N}.LINT.IfChange(b)\nx\n")
        self.write("c.py", f"# {N}.LINT.ThenChange(a.py:a)\n")
        self.write(
            "d.py",
            f"# {N}.LINT.IfChange(d)\n# {N}.LINT.IfChange(e)\nx\n# {N}.LINT.ThenChange(b.py:b)\n"
            f"# {N}.LINT.IfChange(f)\nx\n# {N}.LINT.ThenChange(b.py:b)\n"
            f"# {N}.LINT.IfChange(f)\nx\n# {N}.LINT.ThenChange(b.py:b)\n",
        )
        self.write(
            "e.py",
            block("#", "g", "missing.py:g")
            + block("#", "h", "b.py:nope")
            + block("#", "i", "e.py:i, b.py:b")
            + block("#", "j", "b.py, /abs.py:x, ../up.py:x, sub\\win.py:x")
            + block("#", "k", ""),
        )
        self.commit_all("problems")
        self.assert_problem(
            self.check(),
            "a.py:1: IfChange(<塊の名前>) には名前を付けます",
            "b.py:1: IfChange を ThenChange(…) で閉じていません",
            "c.py:1: ThenChange の前に、対になる IfChange(<塊の名前>) がありません",
            "d.py:2: 塊は入れ子にしません (1 行目の IfChange を ThenChange で閉じていない)",
            "d.py:8: 塊の名前 f は、同じファイルの 5 行目でも使っています",
            "e.py:3: ThenChange の相手 missing.py がありません",
            "e.py:6: ThenChange の相手 b.py に IfChange(nope) がありません",
            "e.py:9: ThenChange の相手に、自分の塊 (e.py:i) を書きません",
            "ThenChange の相手 'b.py' は <パス>:<塊の名前> の形で書きます",
            "ThenChange の相手のパス '/abs.py' は、repo の root からの相対パス",
            "ThenChange の相手のパス '../up.py'",
            "ThenChange の相手のパス 'sub\\win.py'",
            "e.py:15: ThenChange(<パス>:<塊の名前>, …) に相手を書きます",
        )

    def test_crlf_and_bom_files_are_read(self) -> None:
        self.write("win/setup.ps1", "﻿" + block("#", "port", "win/app.ini:port").replace("\n", "\r\n"))
        self.write("win/app.ini", block(";", "port", "win/setup.ps1:port").replace("\n", "\r\n"))
        self.assert_ok(self.check())

    def test_partners_must_point_back(self) -> None:
        self.write("a.py", block("#", "a", "b.py:b"))
        self.write("b.py", block("#", "b", "c.py:c"))
        self.write("c.py", block("#", "c", "b.py:b"))
        self.assert_problem(self.check(), "a.py:3: 相手 b.py:b の ThenChange に a.py:a がありません (組の塊は互いを指す)")

    def test_color_config_does_not_hide_markers(self) -> None:
        self.git("config", "color.ui", "always")
        self.git("config", "color.grep", "always")
        self.write("a.py", f"# {N}.LINT.IfChange()\n")
        self.assert_problem(self.check(), "a.py:1: IfChange(<塊の名前>) には名前を付けます")

    def test_binary_attribute_files_are_still_read(self) -> None:
        self.write(".gitattributes", "*.lock -diff\n")
        self.write("deps.lock", block("#", "deps", "a.py:deps"))
        self.write("a.py", block("#", "deps", "deps.lock:deps"))
        self.commit_all("lock")
        self.assert_ok(self.check())

    def test_a_name_inside_another_name_is_not_counted(self) -> None:
        loose = self.tmp / "loose" / "scripts"
        loose.mkdir(parents=True)
        shutil.copy(str(self.checker), str(loose / "check_ifchange.py"))
        self.write("a.py", "# err.LINT.IfChange(x)\n# api-rr.LINT.IfChange(y)\nmsg = 'err.LINT.ThenChange'\n")
        proc = self.run_py(loose / "check_ifchange.py", "--name", "rr")
        self.assert_ok(proc)
        self.assertIn("印のあるファイル 0", text(proc))

    def test_markers_right_after_the_comment_opener_are_counted(self) -> None:
        self.write("a.md", f"<!--{N}.LINT.IfChange(a)-->\nx\n<!--{N}.LINT.ThenChange(b.sql:b)-->\n")
        self.write("b.sql", f"--{N}.LINT.IfChange(b)\nx\n--{N}.LINT.ThenChange(a.md:a)\n")
        self.assert_ok(self.check())
        self.write("c.md", f"<!--{N}.LINT.IfChange(c)-->\nx\n<!--{N}.LINT.ThenChange(nowhere.md:c)-->\n")
        self.assert_problem(self.check(), "c.md:3: ThenChange の相手 nowhere.md がありません")

    def test_untracked_new_files_are_read(self) -> None:
        self.write("a.py", block("#", "a", "new/b.py:b"))
        self.write("new/b.py", block("#", "b", "a.py:a"))
        self.assert_ok(self.check())
        self.write(".gitignore", "ignored/\n")
        self.write("ignored/c.py", block("#", "c", "nowhere.py:c"))
        self.assert_ok(self.check())

    def test_name_comes_from_the_skill_directory_or_option(self) -> None:
        loose = self.tmp / "loose" / "scripts"
        loose.mkdir(parents=True)
        shutil.copy(str(self.checker), str(loose / "check_ifchange.py"))
        proc = self.run_py(loose / "check_ifchange.py")
        self.assertEqual(proc.returncode, 2, text(proc))
        self.assertIn("印の頭の名前が決まりません", text(proc))
        self.write("a.py", "# short.LINT.IfChange(a)\nx\n# short.LINT.ThenChange(a.py:b)\n")
        proc = self.run_py(loose / "check_ifchange.py", "--name", "short")
        self.assert_problem(proc, "a.py:3: ThenChange の相手 a.py に IfChange(b) がありません")
        proc = self.run_py(loose / "check_ifchange.py", "--name", "bad name")
        self.assertEqual(proc.returncode, 2, text(proc))

    def test_outside_a_repo_is_an_error(self) -> None:
        proc = self.run_py(self.checker, cwd=self.tmp)
        self.assertEqual(proc.returncode, 2, text(proc))


class TestDiff(CheckerCase):
    def setUp(self) -> None:
        super().setUp()
        self.write("src/kind.rs", "fn a() {}\n" + block("//", "kind", "scripts/read.py:kind", "A,\nB,") + "fn z() {}\n")
        self.write("scripts/read.py", "import re\n" + block("#", "kind", "src/kind.rs:kind", "KINDS = ['A', 'B']"))
        self.commit_all("base")
        self.git("switch", "-q", "-c", "topic")

    def edit(self, path: str, old: str, new: str) -> None:
        full = self.repo / path
        full.write_text(full.read_text(encoding="utf-8").replace(old, new), encoding="utf-8")

    def test_one_side_only_fails(self) -> None:
        self.edit("src/kind.rs", "B,", "B,\nC,")
        self.commit_all("add C")
        self.assert_problem(
            self.check("--base", "main"),
            "src/kind.rs:2: IfChange(kind) の中を変えたのに、ThenChange の相手 scripts/read.py の IfChange(kind) を変えていません",
        )

    def test_both_sides_pass(self) -> None:
        self.edit("src/kind.rs", "B,", "B,\nC,")
        self.edit("scripts/read.py", "'B']", "'B', 'C']")
        self.commit_all("add C")
        self.assert_ok(self.check("--base", "main"))

    def test_lines_outside_blocks_do_not_count(self) -> None:
        self.edit("src/kind.rs", "fn z() {}", "fn z() { 1 }")
        self.edit("scripts/read.py", "import re", "import re, os")
        self.commit_all("outside")
        self.assert_ok(self.check("--base", "main"))

    def test_no_ifttt_at_the_head_of_a_line_skips(self) -> None:
        self.edit("src/kind.rs", "B,", "B,\nC,")
        self.git("add", "-A")
        self.git("commit", "-q", "-m", "add C\n\nNO_IFTTT=read.py は C を読まなくてよい")
        proc = self.check("--base", "main")
        self.assert_ok(proc)
        self.assertIn("NO_IFTTT で片方だけの変更の検査を飛ばす: read.py は C を読まなくてよい", text(proc))
        self.assertIn("(飛ばした) src/kind.rs:2", text(proc))

    def test_no_ifttt_in_the_middle_of_a_line_does_not_skip(self) -> None:
        self.edit("src/kind.rs", "B,", "B,\nC,")
        self.git("add", "-A")
        self.git("commit", "-q", "-m", "add C (逃がすなら NO_IFTTT=<わけ> と書く)")
        self.assert_problem(self.check("--base", "main"), "src/kind.rs:2: IfChange(kind) の中を変えたのに")

    def test_marker_only_changes_pass(self) -> None:
        self.write("docs/kinds.md", block("<!--", "kind", "src/kind.rs:kind", "| A | B |", "-->"))
        self.edit("src/kind.rs", "ThenChange(scripts/read.py:kind)", "ThenChange(scripts/read.py:kind, docs/kinds.md:kind)")
        self.commit_all("add docs to the pair")
        self.assert_ok(self.check("--base", "main"))

    def test_new_block_pointing_at_an_untouched_block_fails(self) -> None:
        self.write("web/app.js", block("//", "kind", "src/kind.rs:kind", "const KINDS = ['A', 'B'];"))
        self.commit_all("new reader")
        self.assert_problem(
            self.check("--base", "main"),
            "web/app.js:1: IfChange(kind) の中を変えたのに、ThenChange の相手 src/kind.rs の IfChange(kind) を変えていません",
        )

    def test_deleting_a_block_and_the_partner_markers_passes(self) -> None:
        self.write("scripts/read.py", "import re\n")
        self.write("src/kind.rs", "fn a() {}\nA,\nB,\nfn z() {}\n")
        self.commit_all("drop the python reader and the pair")
        self.assert_ok(self.check("--base", "main"))

    def test_deleting_a_block_alone_fails(self) -> None:
        self.write("scripts/read.py", "import re\n")
        self.commit_all("drop the python reader")
        self.assert_problem(
            self.check("--base", "main"),
            "src/kind.rs:5: ThenChange の相手 scripts/read.py に IfChange(kind) がありません",
            "scripts/read.py:2 (消した塊): IfChange(kind) の中を変えたのに、ThenChange の相手 src/kind.rs の IfChange(kind)",
        )

    def test_moving_a_block_inside_the_file_passes(self) -> None:
        self.write(
            "src/kind.rs", "fn a() {}\nfn z() {}\n" + block("//", "kind", "scripts/read.py:kind", "A,\nB,")
        )
        self.commit_all("move the block down")
        self.assert_ok(self.check("--base", "main"))

    def test_moving_a_marker_line_to_widen_or_narrow_passes(self) -> None:
        # ThenChange の行を 1 行下げて fn z() {} を塊に入れる (中の行は前から在る)
        self.write(
            "src/kind.rs",
            f"fn a() {{}}\n// {N}.LINT.IfChange(kind)\nA,\nB,\nfn z() {{}}\n// {N}.LINT.ThenChange(scripts/read.py:kind)\n",
        )
        self.commit_all("widen")
        self.assert_ok(self.check("--base", "main"))
        # IfChange の行を下げて A, を塊から出す
        self.write(
            "src/kind.rs",
            f"fn a() {{}}\nA,\n// {N}.LINT.IfChange(kind)\nB,\nfn z() {{}}\n// {N}.LINT.ThenChange(scripts/read.py:kind)\n",
        )
        self.commit_all("narrow")
        self.assert_ok(self.check("--base", "main"))
        # 広げた塊の中を書き換えると、片方だけの変更として落ちる
        self.edit("src/kind.rs", "fn z() {}", "fn z() { 1 }")
        self.commit_all("edit inside")
        self.assert_problem(self.check("--base", "main"), "src/kind.rs:3: IfChange(kind) の中を変えたのに")

    def test_diff_settings_do_not_matter(self) -> None:
        self.git("config", "diff.interHunkContext", "10")
        self.git("config", "diff.noprefix", "true")
        self.edit("src/kind.rs", "fn a() {}", "fn a() { 0 }")
        self.edit("src/kind.rs", "ThenChange(scripts/read.py:kind)", "ThenChange( scripts/read.py:kind )")
        self.commit_all("outside and marker only")
        self.assert_ok(self.check("--base", "main"))
        self.edit("src/kind.rs", "B,", "B,\nC,")
        self.commit_all("one side")
        self.assert_problem(self.check("--base", "main"), "src/kind.rs:2: IfChange(kind) の中を変えたのに")

    def test_form_feed_lines_keep_line_numbers(self) -> None:
        self.write("scripts/read.py", "import re\n\f\n" + block("#", "kind", "src/kind.rs:kind", "KINDS = ['A', 'B']"))
        self.commit_all("form feed")
        self.git("switch", "-q", "-c", "topic2")
        self.edit("scripts/read.py", "'B']", "'B', 'C']")
        self.commit_all("one side")
        self.assert_problem(self.check("--base", "topic"), "scripts/read.py:3: IfChange(kind) の中を変えたのに")

    def test_empty_base_is_an_error(self) -> None:
        proc = self.check("--base", "")
        self.assertEqual(proc.returncode, 2, text(proc))
        self.assertIn("--base が空です", text(proc))

    def test_moving_a_file_and_fixing_the_partner_passes(self) -> None:
        (self.repo / "tools").mkdir()
        self.git("mv", "scripts/read.py", "tools/read.py")
        self.edit("src/kind.rs", "ThenChange(scripts/read.py:kind)", "ThenChange(tools/read.py:kind)")
        self.commit_all("move")
        self.assert_ok(self.check("--base", "main"))

    def test_unknown_base_is_an_error(self) -> None:
        proc = self.check("--base", "no-such-branch")
        self.assertEqual(proc.returncode, 2, text(proc))
        self.assertIn("merge-base", text(proc))

    def test_base_that_moved_on_uses_the_merge_base(self) -> None:
        self.edit("scripts/read.py", "'B']", "'B', 'C']")
        self.edit("src/kind.rs", "B,", "B,\nC,")
        self.commit_all("add C on topic")
        self.git("switch", "-q", "main")
        self.write("other.txt", "main moved\n")
        self.commit_all("main moves on")
        self.git("switch", "-q", "topic")
        self.assert_ok(self.check("--base", "main"))


if __name__ == "__main__":
    unittest.main()
