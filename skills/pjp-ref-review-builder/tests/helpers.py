"""試験の土台: 雛形の script を写した、一時的な git の repo を作る。

雛形 (assets/review-skill) の場所は、環境変数 REF_REVIEW_SKELETON (tests/run.sh が渡す) か、この試験の隣の
../assets/review-skill。git の設定は、流す人の設定 (署名・既定の branch など) に左右されないように、一時的なものに替える。
"""

from __future__ import annotations

import os
import shutil
import subprocess
import sys
import tempfile
import unittest
from pathlib import Path

SKELETON = Path(
    os.environ.get("REF_REVIEW_SKELETON") or Path(__file__).resolve().parent.parent / "assets" / "review-skill"
).resolve()
PYTHON = sys.executable
SKILL = "demo-ref-review"


class RepoCase(unittest.TestCase):
    """setUp で、雛形の scripts/ を .claude/skills/demo-ref-review/scripts/ に写した repo を作り、1 つ commit する"""

    def setUp(self) -> None:
        self.tmp = Path(tempfile.mkdtemp(prefix="ref-review-test.")).resolve()
        self.addCleanup(shutil.rmtree, str(self.tmp), True)
        home = self.tmp / "home"
        home.mkdir()
        gitconfig = home / ".gitconfig"
        gitconfig.write_text(
            "[user]\n\tname = test\n\temail = test@example.com\n"
            "[init]\n\tdefaultBranch = main\n"
            "[commit]\n\tgpgsign = false\n",
            encoding="utf-8",
        )
        env = {k: v for k, v in os.environ.items() if not k.startswith("GIT_")}
        env.update(
            HOME=str(home),
            XDG_CONFIG_HOME=str(home / ".config"),
            GIT_CONFIG_NOSYSTEM="1",
            GIT_CONFIG_GLOBAL=str(gitconfig),
            PYTHONDONTWRITEBYTECODE="1",
        )
        self.env = env
        self.repo = self.tmp / "repo"
        self.repo.mkdir()
        self.git("init", "-q")
        self.skill_dir = self.repo / ".claude" / "skills" / SKILL
        shutil.copytree(str(SKELETON / "scripts"), str(self.skill_dir / "scripts"))
        (self.skill_dir / "SKILL.md").write_text(f"---\nname: {SKILL}\ndescription: test\n---\n", encoding="utf-8")
        self.gate = self.skill_dir / "scripts" / "pr_gate.py"
        self.checker = self.skill_dir / "scripts" / "check_ifchange.py"
        self.commit_all("init")

    def git(self, *args: str, cwd: Path | None = None) -> str:
        proc = subprocess.run(
            ["git", *args],
            cwd=str(cwd or self.repo),
            env=self.env,
            stdin=subprocess.DEVNULL,
            stdout=subprocess.PIPE,
            stderr=subprocess.PIPE,
        )
        if proc.returncode != 0:
            self.fail(f"git {' '.join(args)} が落ちた: {proc.stderr.decode('utf-8', 'replace')}")
        return proc.stdout.decode("utf-8", "replace")

    def write(self, path: str, text: str) -> None:
        full = self.repo / path
        full.parent.mkdir(parents=True, exist_ok=True)
        full.write_text(text, encoding="utf-8")

    def commit_all(self, message: str) -> None:
        self.git("add", "-A")
        self.git("commit", "-q", "-m", message)

    def run_py(
        self, script: Path, *args: str, stdin: bytes = b"", cwd: Path | None = None
    ) -> subprocess.CompletedProcess:
        return subprocess.run(
            [PYTHON, str(script), *args],
            cwd=str(cwd or self.repo),
            env=self.env,
            input=stdin,
            stdout=subprocess.PIPE,
            stderr=subprocess.PIPE,
        )


def text(proc: subprocess.CompletedProcess) -> str:
    """stdout と stderr をまとめた文字列 (落ちたときの表示用にも使う)"""
    return proc.stdout.decode("utf-8", "replace") + proc.stderr.decode("utf-8", "replace")
