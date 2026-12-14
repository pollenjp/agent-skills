"""雛形の pr_gate.py (PR の前の hook と、確かめ終えた印) を、一時的な git の repo で確かめる。

確かめること:

- gh pr create・gh pr new・gh pr ready を、印の無い commit では止める (Claude Code・Codex・agy の入力と出力の形)
- 引用符の中の字・コメント・heredoc の本文 (終わりの印を囲んだもの)・gh pr view などは止めない。bash -c・$(…)・&& の後ろ・
  包むコマンド (env -u・sudo -u・op run --・nix develop -c など。オプションの値は読み飛ばし、起こされるコマンドが gh でなければ
  見ない)・gh -R・展開される heredoc の中の $(…) は止める
- gh pr ready --undo・--help・-h・--dry-run と、REF_REVIEW_SKIP='<わけ>' (PowerShell では $env:REF_REVIEW_SKIP='<わけ>') の
  あるコマンドは止めない (わけが空なら止める)。Claude Code の PowerShell tool の入力も見る
- cd の先の repo で見る ($(…) はそこで効いている cwd、サブシェルの中の cd は外に漏らさない)。--head・gh pr ready <branch> は
  その branch の commit で見る。gh pr ready <番号> は見ない
- mark で印を付けると通り、commit を足すと HEAD が変わるので、また止める。commit していない変更があれば印を付けない
- 印は worktree どうしで共有する。ほかの repo の中で打つ gh は止めない
- 入力・引数が壊れている・skill の SKILL.md が無いときは、止めずに通す (Claude Code には終了コード 1、Codex には 0、agy には
  allow)。終了コード 2 (Claude Code では「止める」) はどの道でも返さない
- hook-config が出す登録の command は、script が無い (古い commit)・repo の外・python が落ちたときも止めない。python3 が
  動かない (無い・Windows の WindowsApps の stub のように何もしない呼び出しが 0 でない値で終わる) ときは、script を起こさずに
  黙って通す (Claude Code・Codex は終了コード 0 で何も出さない、agy は allow だけ)。--write は
  ほかの設定 (同じ entry の利用者の hook・ほかの skill の pr_gate.py も) を残してまとめ、2 回書いても重ねない。パスは書く
  ファイルの置き場所から数える (repo の中の別の project)
- check-hook は登録した command をそのまま流して確かめ、パスが違えば落ちる。印のある HEAD でも止める側を確かめる。matcher が
  コマンドを流すツール (Claude Code は Bash など) に当たらなければ、command が正しくても落ちる (空と * は全部に当たる)。
  python3 が動かないホストの形でも流し、前の版の登録 (python3 が動くかを確かめない形) は落ちる
"""

from __future__ import annotations

import json
import os
import shutil
import subprocess
import unittest
from pathlib import Path

from helpers import SKILL, RepoCase, text


class GateCase(RepoCase):
    def hook(self, command, agent: str = "claude", cwd=None, payload=None):
        where = str(cwd or self.repo)
        if payload is None:
            if agent == "agy":
                payload = {"toolCall": {"name": "run_command", "args": {"CommandLine": command}}, "cwd": where}
            else:
                payload = {"tool_name": "Bash", "tool_input": {"command": command}, "cwd": where}
        raw = payload if isinstance(payload, bytes) else json.dumps(payload).encode()
        # hook の cwd は repo の外にして、入力の cwd を読むことを確かめる
        return self.run_py(self.gate, "hook", "--agent", agent, stdin=raw, cwd=self.tmp)

    def assert_denied(self, proc, agent: str = "claude") -> str:
        self.assertEqual(proc.returncode, 0, text(proc))
        out = json.loads(proc.stdout.decode())
        if agent == "agy":
            self.assertEqual(out["decision"], "deny", out)
            reason = out["reason"]
        else:
            spec = out["hookSpecificOutput"]
            self.assertEqual(spec["hookEventName"], "PreToolUse")
            self.assertEqual(spec["permissionDecision"], "deny", out)
            reason = spec["permissionDecisionReason"]
        self.assertIn(SKILL, reason)
        self.assertIn(f".claude/skills/{SKILL}/SKILL.md", reason)
        self.assertIn("REF_REVIEW_SKIP", reason)
        return reason

    def assert_allowed(self, proc, agent: str = "claude") -> None:
        self.assertEqual(proc.returncode, 0, text(proc))
        if agent == "agy":
            self.assertEqual(json.loads(proc.stdout.decode()), {"decision": "allow"})
        else:
            self.assertEqual(proc.stdout, b"", text(proc))

    def mark(self):
        proc = self.run_py(self.gate, "mark", "--note", "test")
        self.assertEqual(proc.returncode, 0, text(proc))
        return proc


class TestDeny(GateCase):
    def test_gated_commands_are_denied_without_mark(self) -> None:
        for command in (
            "gh pr create --fill",
            "gh pr new",
            "gh pr ready",
            "git push -u origin HEAD && gh pr create --draft",
            "bash -lc 'gh pr create --fill'",
            'url="$(gh pr create --fill)"',
            "GH_TOKEN=x /usr/bin/gh pr create",
            "git commit -m fix#12 && gh pr create",
            "gh -R owner/repo pr create",
            "gh pr --repo=owner/repo create",
            "op run -- gh pr create",
            "op run --env-file=.env -- gh pr create",
            "mise exec -- gh pr create",
            "nix develop -c gh pr create",
            "nix-shell --run 'gh pr create'",
            "direnv exec . gh pr create",
            "env -u GH_HOST gh pr create",
            "sudo -u someone gh pr create",
            "timeout -s KILL 60 gh pr create",
            "nohup env X=1 nice -n 5 gh pr create",
            "xargs -I {} gh pr create",
            'git commit -m "<<EOF を書く"\ngh pr create',
            "echo $((1 << 2))\ngh pr create",
            "cat <<EOF\n$(gh pr create --fill)\nEOF",
        ):
            with self.subTest(command=command):
                self.assert_denied(self.hook(command))

    def test_each_agent_format(self) -> None:
        for agent in ("claude", "codex", "agy"):
            with self.subTest(agent=agent):
                self.assert_denied(self.hook("gh pr create", agent=agent), agent=agent)
                self.assert_allowed(self.hook("ls", agent=agent), agent=agent)

    def test_codex_argv_and_workdir(self) -> None:
        payload = {
            "tool_name": "shell",
            "tool_input": {"command": ["bash", "-lc", "gh pr create"], "workdir": "sub"},
            "cwd": str(self.repo),
        }
        (self.repo / "sub").mkdir()
        self.assert_denied(self.hook(None, agent="codex", payload=payload))
        payload["tool_input"] = {"cmd": "gh pr view", "workdir": str(self.repo)}
        payload["tool_name"] = "exec_command"
        self.assert_allowed(self.hook(None, agent="codex", payload=payload))


class TestAllow(GateCase):
    def test_other_commands_pass(self) -> None:
        for command in (
            "ls -la",
            "gh pr view 3",
            "gh pr list",
            "gh pr ready --undo",
            "gh pr create --help",
            "gh pr create --dry-run --fill",
            "git commit -m 'gh pr create の前に止める'",
            'git commit -m "docs: \\`gh pr create\\` を書く"',
            "echo hi # gh pr create",
            "cat > note.md <<'EOF'\ngh pr create\nEOF",
            "cat > note.md <<'END-NOTES'\ngh pr create\nEND-NOTES",
            "git commit -m \"$(cat <<'EOF'\nfeat: x\n\n`gh pr create` it's\nEOF\n)\"",
            "gh pr ready 42",
            "gh pr ready https://github.com/owner/repo/pull/42",
            'cd "$OTHER" && gh pr create',
            "xargs -n1 echo gh pr create",
            "nix run nixpkgs#ripgrep -- gh pr create",
            "time git log --grep gh pr create",
            "command -v gh",
        ):
            with self.subTest(command=command):
                self.assert_allowed(self.hook(command))

    def test_skip_variable_needs_a_reason(self) -> None:
        self.assert_allowed(self.hook("REF_REVIEW_SKIP='文書だけ' gh pr create --fill"))
        self.assert_allowed(self.hook("export REF_REVIEW_SKIP=docs; gh pr create"))
        self.assert_denied(self.hook("REF_REVIEW_SKIP= gh pr create"))
        self.assert_denied(self.hook("REF_REVIEW_SKIP='' gh pr create"))

    def test_powershell_tool(self) -> None:
        """Claude Code の PowerShell tool の入力 (tool_input.command) も見て、PowerShell の形の逃げ道を通す"""

        def ps(command: str):
            payload = {"tool_name": "PowerShell", "tool_input": {"command": command}, "cwd": str(self.repo)}
            return self.hook(None, payload=payload)

        self.assert_denied(ps("gh pr create --fill"))
        self.assert_denied(ps("& gh pr create --title x"))
        self.assert_allowed(ps("gh pr view"))
        self.assert_allowed(ps("$env:REF_REVIEW_SKIP='文書だけ'; gh pr create --fill"))
        self.assert_allowed(ps("$Env:ref_review_skip='x'; gh pr create"))  # PowerShell は $env: も名前も大文字小文字を問わない
        self.assert_denied(ps("$env:REF_REVIEW_SKIP=''; gh pr create"))
        # = の前後に空白を置く形は数えない (PowerShell では `$env:X = gh …` が gh を流して代入するので、次の語をわけと読まない)
        self.assert_denied(ps("$env:REF_REVIEW_SKIP = 'x'; gh pr create"))
        self.assert_denied(self.hook("$env:REF_REVIEW_SKIPX='x'; gh pr create"))
        reason = self.assert_denied(self.hook("gh pr create"))
        self.assertIn("$env:REF_REVIEW_SKIP", reason)

    def make_other_repo(self):
        other = self.tmp / "other"
        other.mkdir()
        self.git("init", "-q", cwd=other)
        (other / "a.txt").write_text("a\n", encoding="utf-8")
        self.git("add", "-A", cwd=other)
        self.git("commit", "-q", "-m", "a", cwd=other)
        return other

    def test_other_repo_is_not_gated(self) -> None:
        other = self.make_other_repo()
        self.assert_allowed(self.hook("gh pr create", cwd=other))
        self.assert_allowed(self.hook("gh pr create", cwd=self.tmp))  # git の repo の外

    def test_cd_in_the_command_decides_the_repo(self) -> None:
        other = self.make_other_repo()
        (self.repo / "sub").mkdir()
        self.assert_allowed(self.hook(f"cd {other} && gh pr create"))
        self.assert_allowed(self.hook(f"(cd {other} && gh pr create)"))
        self.assert_denied(self.hook(f"cd {self.repo} && gh pr create", cwd=other))
        self.assert_denied(self.hook("cd sub && gh pr create"))
        self.assert_denied(self.hook(f"cd {other} && cd {self.repo}/sub && gh pr create", cwd=other))

    def test_cd_reaches_substitutions_and_stays_in_subshells(self) -> None:
        other = self.make_other_repo()
        # $(…)・`…`・展開される heredoc の中は、そこで効いている cwd で見る
        self.assert_allowed(self.hook(f"cd {other} && PR_URL=$(gh pr create --fill) && echo $PR_URL"))
        self.assert_allowed(self.hook(f'cd {other} && echo "$(gh pr create --fill)"'))
        self.assert_allowed(self.hook(f"cd {other} && echo `gh pr create`"))
        self.assert_allowed(self.hook(f"cd {other} && cat <<EOF\n$(gh pr create)\nEOF"))
        self.assert_denied(self.hook(f"cd {self.repo} && PR_URL=$(gh pr create --fill)", cwd=other))
        # サブシェルの中の cd は外に漏れない
        self.assert_allowed(self.hook(f"(cd {self.repo} && git status); gh pr create", cwd=other))
        self.assert_denied(self.hook(f"(cd {other} && git pull) && gh pr create"))

    def test_head_branch_and_ready_target(self) -> None:
        self.git("switch", "-q", "-c", "topic")
        self.write("a.txt", "a\n")
        self.commit_all("topic")
        self.mark()
        self.git("switch", "-q", "main")
        self.assert_denied(self.hook("gh pr create"))  # main の HEAD には印が無い
        self.assert_allowed(self.hook("gh pr create --head topic"))
        self.assert_allowed(self.hook("gh pr create -H someone:topic"))
        self.assert_allowed(self.hook("gh pr ready topic"))
        self.assert_denied(self.hook("gh pr ready main"))
        self.assert_allowed(self.hook("gh pr create --head no-such-branch"))  # 手元に無い branch は結べない


class TestMark(GateCase):
    def test_mark_lets_the_head_through_until_a_new_commit(self) -> None:
        self.assertEqual(self.run_py(self.gate, "status").returncode, 1)
        self.mark()
        self.assertEqual(self.run_py(self.gate, "status").returncode, 0)
        self.assert_allowed(self.hook("gh pr create --fill"))
        self.assert_allowed(self.hook("gh pr ready"))
        self.write("a.txt", "a\n")
        self.commit_all("a")
        self.assert_denied(self.hook("gh pr create --fill"))

    def test_mark_is_written_under_the_git_common_dir(self) -> None:
        self.mark()
        head = self.git("rev-parse", "HEAD").strip()
        mark = self.repo / ".git" / "ref-review" / SKILL / f"{head}.json"
        data = json.loads(mark.read_text(encoding="utf-8"))
        self.assertEqual(data["head"], head)
        self.assertEqual(data["skill"], SKILL)
        self.assertEqual(data["note"], "test")
        self.assertEqual(self.git("status", "--porcelain"), "")

    def test_mark_refuses_uncommitted_changes(self) -> None:
        self.write(f".claude/skills/{SKILL}/SKILL.md", "---\nname: x\ndescription: y\n---\nchanged\n")
        proc = self.run_py(self.gate, "mark")
        self.assertEqual(proc.returncode, 1, text(proc))
        self.assertIn("commit", text(proc))
        self.assert_denied(self.hook("gh pr create"))

    def test_mark_is_shared_between_worktrees(self) -> None:
        wt = self.tmp / "wt"
        self.git("worktree", "add", "-q", "-b", "topic", str(wt))
        gate_in_wt = wt / ".claude" / "skills" / SKILL / "scripts" / "pr_gate.py"
        proc = self.run_py(gate_in_wt, "mark", cwd=wt)
        self.assertEqual(proc.returncode, 0, text(proc))
        # 同じ commit なので、元の worktree からも印が見える
        self.assert_allowed(self.hook("gh pr create", cwd=self.repo))
        self.assert_allowed(self.hook("gh pr create", cwd=wt))

    def test_mark_outside_the_repo_is_an_error(self) -> None:
        proc = self.run_py(self.gate, "mark", cwd=self.tmp)
        self.assertEqual(proc.returncode, 2, text(proc))

    def test_mark_warns_about_untracked_files(self) -> None:
        self.write("forgotten.py", "x = 1\n")
        proc = self.mark()
        self.assertIn("forgotten.py", text(proc))
        self.assert_allowed(self.hook("gh pr create"))


class TestFailOpen(GateCase):
    def test_broken_input_does_not_block(self) -> None:
        proc = self.hook(None, payload=b"{not json")
        self.assertEqual(proc.returncode, 1, text(proc))
        self.assertEqual(proc.stdout, b"")
        self.assertIn("止めずに通します", text(proc))
        self.assert_allowed(self.hook(None, agent="agy", payload=b"{not json"), agent="agy")
        proc = self.hook(None, agent="codex", payload=b"{not json")
        self.assertEqual((proc.returncode, proc.stdout), (0, b""), text(proc))

    def test_missing_skill_md_does_not_block(self) -> None:
        (self.skill_dir / "SKILL.md").unlink()
        proc = self.hook("gh pr create")
        self.assertEqual(proc.returncode, 1, text(proc))
        self.assertEqual(proc.stdout, b"")
        self.assertIn("SKILL.md", text(proc))
        # gh pr でないコマンドは、SKILL.md を見る前に通す
        self.assert_allowed(self.hook("ls"))

    def test_gate_copied_outside_a_skill_does_not_block(self) -> None:
        loose = self.repo / "loose.py"
        shutil.copy(str(self.gate), str(loose))
        payload = {"tool_name": "Bash", "tool_input": {"command": "gh pr create"}, "cwd": str(self.repo)}
        proc = self.run_py(loose, "hook", stdin=json.dumps(payload).encode(), cwd=self.tmp)
        self.assertEqual(proc.returncode, 1, text(proc))
        self.assertEqual(proc.stdout, b"")

    def test_bad_hook_arguments_never_exit_2(self) -> None:
        payload = json.dumps({"tool_name": "Bash", "tool_input": {"command": "gh pr create"}}).encode()
        for args, expected_rc, expected_out in (
            (("hook", "--agent", "gemini"), 1, b""),
            (("hook", "--bogus"), 1, b""),
            (("hook", "--agent"), 1, b""),
            (("hook", "--agent", "agy", "--bogus"), 0, b'{"decision": "allow"}\n'),
        ):
            with self.subTest(args=args):
                proc = self.run_py(self.gate, *args, stdin=payload, cwd=self.tmp)
                self.assertEqual((proc.returncode, proc.stdout), (expected_rc, expected_out), text(proc))


class TestHookConfig(GateCase):
    def config(self, agent: str) -> dict:
        proc = self.run_py(self.gate, "hook-config", "--agent", agent)
        self.assertEqual(proc.returncode, 0, text(proc))
        return json.loads(proc.stdout.decode())

    def command_of(self, agent: str) -> str:
        data = self.config(agent)
        entries = data[SKILL]["PreToolUse"] if agent == "agy" else data["hooks"]["PreToolUse"]
        self.assertEqual(len(entries), 1)
        return entries[0]["hooks"][0]["command"]

    def run_registered(
        self, agent: str, cwd, command: str = "gh pr create", env: dict | None = None, registered: str | None = None
    ):
        """登録の command を sh -c で流す (agent が hook を起こすのと同じく、stdin に入力の JSON を渡す)"""
        payload = (
            {"toolCall": {"name": "run_command", "args": {"CommandLine": command}}, "cwd": str(cwd)}
            if agent == "agy"
            else {"tool_name": "Bash", "tool_input": {"command": command}, "cwd": str(cwd)}
        )
        return subprocess.run(
            [shutil.which("sh") or "/bin/sh", "-c", registered or self.command_of(agent)],
            cwd=str(cwd),
            env=dict(self.env, **(env or {})),
            input=json.dumps(payload).encode(),
            stdout=subprocess.PIPE,
            stderr=subprocess.PIPE,
        )

    def test_claude_command(self) -> None:
        registered = self.command_of("claude")
        self.assertIn(f".claude/skills/{SKILL}/scripts/pr_gate.py", registered)
        project = {"CLAUDE_PROJECT_DIR": str(self.repo)}
        self.assert_denied(self.run_registered("claude", self.repo, env=project, registered=registered))
        empty = self.tmp / "empty"
        empty.mkdir()
        # script の無い所 (skill を足す前の commit に戻った) では、何もせずに通す
        proc = self.run_registered("claude", self.repo, env={"CLAUDE_PROJECT_DIR": str(empty)}, registered=registered)
        self.assertEqual((proc.returncode, proc.stdout), (0, b""), text(proc))
        # python が落ちても 2 にしない
        (self.skill_dir / "SKILL.md").unlink()
        proc = self.run_registered("claude", self.repo, env=project, registered=registered)
        self.assertEqual((proc.returncode, proc.stdout), (1, b""), text(proc))

    def test_codex_command(self) -> None:
        self.assert_denied(self.run_registered("codex", self.repo), agent="codex")
        proc = self.run_registered("codex", self.tmp)  # repo の外
        self.assertEqual((proc.returncode, proc.stdout), (0, b""), text(proc))

    def test_agy_command(self) -> None:
        agents_dir = self.repo / ".agents"
        agents_dir.mkdir()
        self.assert_denied(self.run_registered("agy", agents_dir), agent="agy")
        self.assert_allowed(self.run_registered("agy", agents_dir, command="ls"), agent="agy")
        elsewhere = self.tmp / "x" / "y"
        elsewhere.mkdir(parents=True)
        self.assert_allowed(self.run_registered("agy", elsewhere), agent="agy")

    def without_python(self, kind: str) -> dict:
        """python3 が動かないホストの PATH。stub: WindowsApps の stub の形 (何もしない呼び出しも、文を出して 0 でない値で
        終わる) の python3 を頭に置く。missing: python3 の無い PATH (git だけを置く)"""
        bin_dir = self.tmp / f"bin-{kind}"
        bin_dir.mkdir(exist_ok=True)
        if kind == "stub":
            stub = bin_dir / "python3"
            stub.write_text("#!/bin/sh\necho 'python3 stub' >&2\nexit 49\n", encoding="utf-8")
            stub.chmod(0o755)
            return {"PATH": str(bin_dir) + os.pathsep + self.env.get("PATH", os.defpath)}
        git = shutil.which("git", path=self.env.get("PATH"))
        assert git is not None
        (bin_dir / "git").symlink_to(git)
        return {"PATH": str(bin_dir)}

    def test_commands_pass_silently_without_python(self) -> None:
        agents_dir = self.repo / ".agents"
        agents_dir.mkdir()
        project = {"CLAUDE_PROJECT_DIR": str(self.repo)}
        for kind in ("stub", "missing"):
            path = self.without_python(kind)
            for agent, cwd, want in (
                ("claude", self.repo, b""),
                ("codex", self.repo, b""),
                ("agy", agents_dir, b'{"decision":"allow"}\n'),
            ):
                with self.subTest(kind=kind, agent=agent):
                    proc = self.run_registered(agent, cwd, env=dict(project, **path))
                    self.assertEqual((proc.returncode, proc.stdout, proc.stderr), (0, want, b""), text(proc))

    def test_write_merges_and_replaces(self) -> None:
        settings = self.repo / ".claude" / "settings.json"
        other_hook = {"matcher": "Edit", "hooks": [{"type": "command", "command": "echo edit"}]}
        own_guard = {"type": "command", "command": "./scripts/block-rm-rf.sh"}
        old_form = {"type": "command", "command": f'python3 "$CLAUDE_PROJECT_DIR/.claude/skills/{SKILL}/scripts/pr_gate.py" hook --agent claude'}
        mixed = {"matcher": "Bash", "hooks": [own_guard, old_form]}
        other_skill = {
            "matcher": "Bash",
            "hooks": [{"type": "command", "command": 'python3 "$CLAUDE_PROJECT_DIR/.claude/skills/api-ref-review/scripts/pr_gate.py" hook --agent claude'}],
        }
        settings.write_text(
            json.dumps({"permissions": {"allow": ["Bash(ls)"]}, "hooks": {"PreToolUse": [other_hook, mixed, other_skill]}}),
            encoding="utf-8",
        )
        for _ in range(2):
            proc = self.run_py(self.gate, "hook-config", "--agent", "claude", "--write", str(settings))
            self.assertEqual(proc.returncode, 0, text(proc))
        data = json.loads(settings.read_text(encoding="utf-8"))
        self.assertEqual(data["permissions"], {"allow": ["Bash(ls)"]})
        entries = data["hooks"]["PreToolUse"]
        # ほかの hook (同じ entry の利用者の hook・ほかの skill の pr_gate.py) は残し、この skill の前の登録だけを差し替える
        self.assertEqual(entries[:3], [other_hook, {"matcher": "Bash", "hooks": [own_guard]}, other_skill])
        self.assertEqual(len(entries), 4)
        self.assertEqual(entries[3]["hooks"][0]["command"], self.command_of("claude"))
        agy = self.repo / ".agents" / "hooks.json"
        agy.parent.mkdir()
        agy.write_text(json.dumps({"other": {"PreToolUse": []}}), encoding="utf-8")
        proc = self.run_py(self.gate, "hook-config", "--agent", "agy", "--write", str(agy))
        self.assertEqual(proc.returncode, 0, text(proc))
        self.assertEqual(sorted(json.loads(agy.read_text(encoding="utf-8"))), sorted(["other", SKILL]))

    def test_write_refuses_broken_json(self) -> None:
        settings = self.repo / ".claude" / "settings.json"
        settings.write_text("{broken", encoding="utf-8")
        proc = self.run_py(self.gate, "hook-config", "--agent", "claude", "--write", str(settings))
        self.assertEqual(proc.returncode, 2, text(proc))
        self.assertEqual(settings.read_text(encoding="utf-8"), "{broken")

    def check_hook(self, agent: str, settings) -> subprocess.CompletedProcess:
        return self.run_py(self.gate, "check-hook", "--agent", agent, "--settings", str(settings))

    def test_check_hook_runs_the_registered_command(self) -> None:
        settings = self.repo / ".claude" / "settings.json"
        proc = self.check_hook("claude", settings)
        self.assertEqual(proc.returncode, 1, text(proc))
        self.assertIn("見つかりません", text(proc))
        for agent, path in (
            ("claude", settings),
            ("agy", self.repo / ".agents" / "hooks.json"),
            ("codex", self.repo / ".codex" / "hooks.json"),
        ):
            with self.subTest(agent=agent):
                self.assertEqual(self.run_py(self.gate, "hook-config", "--agent", agent, "--write", str(path)).returncode, 0)
                proc = self.check_hook(agent, path)
                self.assertEqual(proc.returncode, 0, text(proc))
                self.assertIn("ok  gh pr create -> deny", text(proc))
        self.mark()  # 印のある HEAD でも、止める側を確かめる
        self.assertEqual(self.check_hook("claude", settings).returncode, 0)
        broken = settings.read_text(encoding="utf-8").replace(f".claude/skills/{SKILL}", f"wrong/skills/{SKILL}")
        settings.write_text(broken, encoding="utf-8")
        proc = self.check_hook("claude", settings)
        self.assertEqual(proc.returncode, 1, text(proc))
        self.assertIn("NG  gh pr create -> allow", text(proc))

    def test_check_hook_runs_without_python(self) -> None:
        """python3 が動かないホストの形でも流し、前の版の登録 (python3 が動くかを確かめない形) は落とす"""
        for agent, path in (
            ("claude", self.repo / ".claude" / "settings.json"),
            ("agy", self.repo / ".agents" / "hooks.json"),
            ("codex", self.repo / ".codex" / "hooks.json"),
        ):
            with self.subTest(agent=agent):
                self.assertEqual(self.run_py(self.gate, "hook-config", "--agent", agent, "--write", str(path)).returncode, 0)
                proc = self.check_hook(agent, path)
                self.assertEqual(proc.returncode, 0, text(proc))
                self.assertIn("ok  python3 が動かないホストで gh pr create -> 黙って通す", text(proc))
                old = path.read_text(encoding="utf-8").replace(" python3 -c '' </dev/null >/dev/null 2>&1 || exit 0;", "")
                old = old.replace(""" python3 -c '' </dev/null >/dev/null 2>&1 || { echo '{\\"decision\\":\\"allow\\"}'; exit 0; };""", "")
                self.assertNotIn("python3 -c", old)
                path.write_text(old, encoding="utf-8")
                proc = self.check_hook(agent, path)
                # Codex の前の形は python が落ちても 0 なので、stub の文 (stderr) で見分ける
                self.assertEqual(proc.returncode, 1, text(proc))
                self.assertIn("NG  python3 が動かないホストで gh pr create", text(proc))

    def test_check_hook_sees_the_matcher(self) -> None:
        """matcher がコマンドを流すツールに当たらないと hook は起きないので、command が正しくても落とす"""
        cases = (
            # (agent, 設定のファイル, hook を置くキー, 落とす matcher, 通す matcher)。Claude Code の決まり: 空と * は全部、
            # 英数字・_・-・空白・,・| だけなら名前の並びと完全一致、ほかは JavaScript の正規表現で名前のどこかに当てる
            (
                "claude",
                self.repo / ".claude" / "settings.json",
                "hooks",
                ("Write", "NotBash", "Bash", "^Bash$", "Bash|Edit(", "(?i)bash|powershell", "\\ABash\\Z|PowerShell"),
                ("*", "", "Bash|PowerShell", "Bash, PowerShell", " PowerShell | Bash ", "Edit,Bash,PowerShell", "^(Bash|PowerShell)$", "B.|Power"),
            ),
            # Codex は shell のコマンドも exec_command も Bash として当てる
            ("codex", self.repo / ".codex" / "hooks.json", "hooks", ("shell", "exec_command"), ("Bash", "^Bash$", "Bash|shell|exec_command|shell_command", "*")),
            ("agy", self.repo / ".agents" / "hooks.json", SKILL, ("write_file",), ("run_command", "")),
        )
        for agent, path, top, bad, good in cases:
            self.assertEqual(self.run_py(self.gate, "hook-config", "--agent", agent, "--write", str(path)).returncode, 0)
            data = json.loads(path.read_text(encoding="utf-8"))
            for matcher in bad + good:
                with self.subTest(agent=agent, matcher=matcher):
                    data[top]["PreToolUse"][0]["matcher"] = matcher
                    path.write_text(json.dumps(data), encoding="utf-8")
                    proc = self.check_hook(agent, path)
                    if matcher in good:
                        self.assertEqual(proc.returncode, 0, text(proc))
                    else:
                        self.assertEqual(proc.returncode, 1, text(proc))
                        self.assertIn(f"NG  matcher {matcher!r}", text(proc))
            with self.subTest(agent=agent, matcher="(書いていない)"):
                del data[top]["PreToolUse"][0]["matcher"]
                path.write_text(json.dumps(data), encoding="utf-8")
                self.assertEqual(self.check_hook(agent, path).returncode, 0)

    def test_paths_follow_the_settings_file(self) -> None:
        """repo の中の別の project (Claude Code を packages/app で起こす) の設定なら、そこからのパスで登録する"""
        app = self.repo / "packages" / "app"
        skill_dir = app / ".claude" / "skills" / "app-ref-review"
        shutil.copytree(str(self.skill_dir / "scripts"), str(skill_dir / "scripts"))
        (skill_dir / "SKILL.md").write_text("---\nname: app-ref-review\ndescription: test\n---\n", encoding="utf-8")
        self.commit_all("app")
        gate = skill_dir / "scripts" / "pr_gate.py"
        settings = app / ".claude" / "settings.json"
        proc = self.run_py(gate, "hook-config", "--agent", "claude", "--write", str(settings))
        self.assertEqual(proc.returncode, 0, text(proc))
        command = json.loads(settings.read_text(encoding="utf-8"))["hooks"]["PreToolUse"][0]["hooks"][0]["command"]
        self.assertIn('"$CLAUDE_PROJECT_DIR"/.claude/skills/app-ref-review/scripts/pr_gate.py', command)
        proc = self.run_py(gate, "check-hook", "--agent", "claude", "--settings", str(settings))
        self.assertEqual(proc.returncode, 0, text(proc))


if __name__ == "__main__":
    unittest.main()
