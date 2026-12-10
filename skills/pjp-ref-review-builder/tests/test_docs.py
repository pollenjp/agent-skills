"""skill の文書 (SKILL.md・references/) が、雛形 (assets/review-skill/) と字で合っているかを確かめる。

雛形の script と SKILL.md.tmpl は、文書に書き写した字 (置き字の表・手順の段・hook の登録の command・包むコマンド・読むコメントの形)
と、名前で探しても出ない形で結ばれている。片方だけを直すと、手順どおりに作った repo の skill が文書と食い違う。文書は plugin と
dotfiles で配るので印を置かず、ここ (どちらにも写らない tests/) で両方を読んで比べる。

確かめること:

- SKILL.md.tmpl の置き字 {{…}} と、SKILL.md の置き字の表に並ぶ置き字が同じ
- SKILL.md の「手順の N つの段 (… → …)」の N と段の数が、SKILL.md.tmpl の手順 (1. から) の数と同じ
- SKILL.md.tmpl に書いた印の置き場所 (ref-review/{{SKILL}}/) が、pr_gate.py の MARK_DIR と同じ
- references/hook.md に書いた登録の command・matcher・timeout が、pr_gate.py hook-config の出すものと同じ
- references/hook.md の包むコマンドと、止めない引数の並びが、pr_gate.py の WRAPPER_OPTIONS・NOT_GATED_FLAGS と同じ
- references/ifchange.md と SKILL.md の読むコメントの形の並びが、check_ifchange.py の COMMENT_STYLES と同じ

ここで比べていない文 (終了コード・落ちたときの扱い・止めるもの通すものの説明の残り) は、目で揃える。雛形でないディレクトリ
(SKILL.md.tmpl の無い、repo に写した skill。NAME・COMMENT_STYLES を直してよい) を tests/run.sh に渡したときは、どの試験も飛ばす。
"""

from __future__ import annotations

import ast
import json
import re
import unittest
from pathlib import Path

from helpers import SKELETON, SKILL, RepoCase, text

SKILL_DIR = Path(__file__).resolve().parent.parent
TEMPLATE = SKELETON / "SKILL.md.tmpl"
IS_TEMPLATE = TEMPLATE.is_file()
only_template = unittest.skipUnless(IS_TEMPLATE, "雛形でないディレクトリ (SKILL.md.tmpl が無い)")


def read(path: Path) -> str:
    return path.read_text(encoding="utf-8")


def literal(script: Path, name: str):
    """script の一番上の段の `name = <字の値>` を、script を流さずに読む"""
    tree = ast.parse(read(script))
    for node in tree.body:
        if isinstance(node, ast.Assign) and any(isinstance(t, ast.Name) and t.id == name for t in node.targets):
            return ast.literal_eval(node.value)
    raise AssertionError(f"{script} に {name} がありません")


def backquoted_list(doc: str, must_have: str) -> list:
    """文書の中の、`…`・`…` と ・ で並べた列 (・ の後ろで行を折ってもよい) のうち、`must_have` を含む最初のもの
    (backquote の中の字の並び)"""
    for m in re.finditer(r"`[^`\n]+`(?:・\s*`[^`\n]+`)+", doc):
        items = re.findall(r"`([^`\n]+)`", m.group(0))
        if must_have in items:
            return items
    raise AssertionError(f"`{must_have}` を含む `…`・`…` の並びがありません")


@only_template
class TestSkillMdAndTemplate(unittest.TestCase):
    def test_placeholders_match_the_table(self) -> None:
        in_template = set(re.findall(r"\{\{([A-Z_]+)\}\}", read(TEMPLATE)))
        in_table = set(re.findall(r"^\| `\{\{([A-Z_]+)\}\}` \|", read(SKILL_DIR / "SKILL.md"), re.MULTILINE))
        self.assertTrue(in_template)
        self.assertEqual(in_template, in_table, "SKILL.md.tmpl の置き字と、SKILL.md の置き字の表")

    def test_steps_match_the_template(self) -> None:
        m = re.search(r"手順の (\d+) つの段 \(([^)]*)\)", read(SKILL_DIR / "SKILL.md"))
        self.assertIsNotNone(m, "SKILL.md に「手順の N つの段 (… → …)」がありません")
        assert m is not None
        named = [s.strip() for s in m.group(2).split("→")]
        steps = [int(n) for n in re.findall(r"^(\d+)\. \*\*", read(TEMPLATE), re.MULTILINE)]
        self.assertEqual(steps, list(range(1, len(steps) + 1)), "SKILL.md.tmpl の手順は 1. から続けて数える")
        self.assertEqual((int(m.group(1)), len(named)), (len(steps), len(steps)), f"SKILL.md の段: {named}")

    def test_mark_dir_matches_the_gate(self) -> None:
        mark_dir = literal(SKELETON / "scripts" / "pr_gate.py", "MARK_DIR")
        self.assertIn(f"`{mark_dir}/{{{{SKILL}}}}/`", read(TEMPLATE))


@only_template
class TestScriptsAndReferences(unittest.TestCase):
    def test_wrappers_match_the_gate(self) -> None:
        documented = backquoted_list(read(SKILL_DIR / "references" / "hook.md"), "sudo")
        self.assertEqual(sorted(documented), sorted(literal(SKELETON / "scripts" / "pr_gate.py", "WRAPPER_OPTIONS")))

    def test_not_gated_flags_match_the_gate(self) -> None:
        documented = backquoted_list(read(SKILL_DIR / "references" / "hook.md"), "--dry-run")
        self.assertEqual(sorted(documented), sorted(literal(SKELETON / "scripts" / "pr_gate.py", "NOT_GATED_FLAGS")))

    def test_comment_styles_match_the_checker(self) -> None:
        styles = literal(SKELETON / "scripts" / "check_ifchange.py", "COMMENT_STYLES")
        want = sorted(f"{start} … {end}" if end else start for start, end in styles)
        for doc in (SKILL_DIR / "references" / "ifchange.md", SKILL_DIR / "SKILL.md"):
            with self.subTest(doc=doc.name):
                self.assertEqual(sorted(backquoted_list(read(doc), "//")), want)


@only_template
class TestHookDoc(RepoCase):
    """references/hook.md の「出す command の形」は、hook-config が出す command の、pr_gate.py のパスを <path> にしたもの"""

    def entry(self, agent: str) -> dict:
        proc = self.run_py(self.gate, "hook-config", "--agent", agent)
        self.assertEqual(proc.returncode, 0, text(proc))
        data = json.loads(proc.stdout.decode())
        entries = data[SKILL]["PreToolUse"] if agent == "agy" else data["hooks"]["PreToolUse"]
        self.assertEqual(len(entries), 1)
        return entries[0]

    def test_registered_commands_are_documented(self) -> None:
        doc = read(SKILL_DIR / "references" / "hook.md")
        path = f".claude/skills/{SKILL}/scripts/pr_gate.py"
        for agent, shown_path in (("claude", path), ("codex", path), ("agy", f"../{path}")):
            with self.subTest(agent=agent):
                entry = self.entry(agent)
                hook = entry["hooks"][0]
                command = hook["command"]
                self.assertIn(shown_path, command)
                self.assertIn(command.replace(shown_path, "<path>"), doc, "hook.md の command の形")
                self.assertIn(f"matcher `{entry['matcher']}`", doc)
                self.assertIn(f"timeout は {hook['timeout']} 秒", doc)


if __name__ == "__main__":
    unittest.main()
