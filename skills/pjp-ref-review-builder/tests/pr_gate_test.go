// 雛形の cmd/pr_gate (PR の前の hook と、確かめ終えた印) を、一時的な git の repo で確かめる。
package refreview_test

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"sort"
	"strings"
	"testing"
)

func (rc *repoCase) hookCall(command, agent, cwd string, rawPayload []byte) procResult {
	rc.t.Helper()
	if agent == "" {
		agent = "claude"
	}
	where := cwd
	if where == "" {
		where = rc.repo
	}
	payload := rawPayload
	if payload == nil {
		var m map[string]any
		if agent == "agy" {
			m = map[string]any{
				"toolCall": map[string]any{"name": "run_command", "args": map[string]any{"CommandLine": command}},
				"cwd":      where,
			}
		} else {
			m = map[string]any{
				"tool_name":  "Bash",
				"tool_input": map[string]any{"command": command},
				"cwd":        where,
			}
		}
		var err error
		payload, err = json.Marshal(m)
		if err != nil {
			rc.t.Fatal(err)
		}
	}
	// hook の呼び出し元 cwd は repo の外にして、入力の cwd を読むことを確かめる
	return rc.runToolIn(rc.scriptsDir, "pr_gate", rc.tmp, payload, "hook", "--agent", agent)
}

func (rc *repoCase) assertDenied(proc procResult, agent string) string {
	rc.t.Helper()
	if agent == "" {
		agent = "claude"
	}
	if proc.code != 0 {
		rc.t.Fatalf("expected exit 0, got %d:\n%s", proc.code, proc.combined())
	}
	var out map[string]any
	if err := json.Unmarshal([]byte(proc.stdout), &out); err != nil {
		rc.t.Fatalf("invalid JSON stdout %q: %v (stderr=%s)", proc.stdout, err, proc.stderr)
	}
	var reason string
	if agent == "agy" {
		if out["decision"] != "deny" {
			rc.t.Fatalf("expected agy decision deny, got %v", out)
		}
		reason, _ = out["reason"].(string)
	} else {
		spec, _ := out["hookSpecificOutput"].(map[string]any)
		if spec == nil || spec["hookEventName"] != "PreToolUse" || spec["permissionDecision"] != "deny" {
			rc.t.Fatalf("expected PreToolUse deny, got %v", out)
		}
		reason, _ = spec["permissionDecisionReason"].(string)
	}
	for _, needle := range []string{demoSkill, ".claude/skills/" + demoSkill + "/SKILL.md", "REF_REVIEW_SKIP"} {
		if !strings.Contains(reason, needle) {
			rc.t.Fatalf("missing %q in deny reason %q", needle, reason)
		}
	}
	return reason
}

func (rc *repoCase) assertAllowed(proc procResult, agent string) {
	rc.t.Helper()
	if agent == "" {
		agent = "claude"
	}
	if proc.code != 0 {
		rc.t.Fatalf("expected exit 0, got %d:\n%s", proc.code, proc.combined())
	}
	if agent == "agy" {
		var out map[string]any
		if err := json.Unmarshal([]byte(proc.stdout), &out); err != nil {
			rc.t.Fatalf("invalid JSON stdout %q: %v", proc.stdout, err)
		}
		if !reflect.DeepEqual(out, map[string]any{"decision": "allow"}) {
			rc.t.Fatalf("expected allow object, got %v", out)
		}
	} else if proc.stdout != "" {
		rc.t.Fatalf("expected empty stdout, got %q (stderr=%s)", proc.stdout, proc.stderr)
	}
}

func (rc *repoCase) markHead() procResult {
	rc.t.Helper()
	proc := rc.runGate("mark", "--note", "test")
	if proc.code != 0 {
		rc.t.Fatalf("mark failed: %s", proc.combined())
	}
	return proc
}

func (rc *repoCase) makeOtherRepo() string {
	rc.t.Helper()
	other := filepath.Join(rc.tmp, "other")
	if err := os.MkdirAll(other, 0o755); err != nil {
		rc.t.Fatal(err)
	}
	rc.gitIn(other, "init", "-q")
	if err := os.WriteFile(filepath.Join(other, "a.txt"), []byte("a\n"), 0o644); err != nil {
		rc.t.Fatal(err)
	}
	rc.gitIn(other, "add", "-A")
	rc.gitIn(other, "commit", "-q", "-m", "a")
	return other
}

func TestPrGateDeny(t *testing.T) {
	t.Parallel()

	t.Run("gated_commands_are_denied_without_mark", func(t *testing.T) {
		t.Parallel()
		rc := newRepoCase(t)
		commands := []string{
			"gh pr create --fill",
			"GH pr create",
			"Gh.exe pr create",
			"gh pr new",
			"gh pr ready",
			"git push -u origin HEAD && gh pr create --draft",
			"bash -lc 'gh pr create --fill'",
			`url="$(gh pr create --fill)"`,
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
			"git commit -m \"<<EOF を書く\"\ngh pr create",
			"echo $((1 << 2))\ngh pr create",
			"cat <<EOF\n$(gh pr create --fill)\nEOF",
		}
		for _, c := range commands {
			rc.assertDenied(rc.hookCall(c, "claude", "", nil), "claude")
		}
	})

	t.Run("each_agent_format", func(t *testing.T) {
		t.Parallel()
		rc := newRepoCase(t)
		for _, agent := range []string{"claude", "codex", "agy"} {
			rc.assertDenied(rc.hookCall("gh pr create", agent, "", nil), agent)
			rc.assertAllowed(rc.hookCall("ls", agent, "", nil), agent)
		}
	})

	t.Run("codex_argv_and_workdir", func(t *testing.T) {
		t.Parallel()
		rc := newRepoCase(t)
		if err := os.MkdirAll(filepath.Join(rc.repo, "sub"), 0o755); err != nil {
			t.Fatal(err)
		}
		p1, _ := json.Marshal(map[string]any{
			"tool_name":  "shell",
			"tool_input": map[string]any{"command": []string{"bash", "-lc", "gh pr create"}, "workdir": "sub"},
			"cwd":        rc.repo,
		})
		rc.assertDenied(rc.hookCall("", "codex", "", p1), "codex")

		p2, _ := json.Marshal(map[string]any{
			"tool_name":  "exec_command",
			"tool_input": map[string]any{"cmd": "gh pr view", "workdir": rc.repo},
			"cwd":        rc.repo,
		})
		rc.assertAllowed(rc.hookCall("", "codex", "", p2), "codex")
	})
}

func TestPrGateAllow(t *testing.T) {
	t.Parallel()

	t.Run("other_commands_pass", func(t *testing.T) {
		t.Parallel()
		rc := newRepoCase(t)
		commands := []string{
			"ls -la",
			"gh pr view 3",
			"gh pr list",
			"gh pr ready --undo",
			"gh pr create --help",
			"gh pr create --dry-run --fill",
			"git commit -m 'gh pr create の前に止める'",
			"git commit -m \"docs: \\`gh pr create\\` を書く\"",
			"echo hi # gh pr create",
			"cat > note.md <<'EOF'\ngh pr create\nEOF",
			"cat > note.md <<'END-NOTES'\ngh pr create\nEND-NOTES",
			"git commit -m \"$(cat <<'EOF'\nfeat: x\n\n`gh pr create` it's\nEOF\n)\"",
			"gh pr ready 42",
			"gh pr ready https://github.com/owner/repo/pull/42",
			`cd "$OTHER" && gh pr create`,
			"xargs -n1 echo gh pr create",
			"nix run nixpkgs#ripgrep -- gh pr create",
			"time git log --grep gh pr create",
			"command -v gh",
		}
		for _, c := range commands {
			rc.assertAllowed(rc.hookCall(c, "claude", "", nil), "claude")
		}
	})

	t.Run("skip_variable_needs_a_reason", func(t *testing.T) {
		t.Parallel()
		rc := newRepoCase(t)
		rc.assertAllowed(rc.hookCall("REF_REVIEW_SKIP='文書だけ' gh pr create --fill", "claude", "", nil), "claude")
		rc.assertAllowed(rc.hookCall("export REF_REVIEW_SKIP=docs; gh pr create", "claude", "", nil), "claude")
		rc.assertDenied(rc.hookCall("REF_REVIEW_SKIP= gh pr create", "claude", "", nil), "claude")
		rc.assertDenied(rc.hookCall("REF_REVIEW_SKIP='' gh pr create", "claude", "", nil), "claude")
	})

	t.Run("powershell_tool", func(t *testing.T) {
		t.Parallel()
		rc := newRepoCase(t)
		ps := func(c string) procResult {
			raw, _ := json.Marshal(map[string]any{
				"tool_name":  "PowerShell",
				"tool_input": map[string]any{"command": c},
				"cwd":        rc.repo,
			})
			return rc.hookCall("", "claude", "", raw)
		}
		rc.assertDenied(ps("gh pr create --fill"), "claude")
		rc.assertDenied(ps("& gh pr create --title x"), "claude")
		rc.assertAllowed(ps("gh pr view"), "claude")
		rc.assertAllowed(ps("$env:REF_REVIEW_SKIP='文書だけ'; gh pr create --fill"), "claude")
		rc.assertAllowed(ps("$Env:ref_review_skip='x'; gh pr create"), "claude")
		rc.assertDenied(ps("$env:REF_REVIEW_SKIP=''; gh pr create"), "claude")
		rc.assertDenied(ps("$env:REF_REVIEW_SKIP = 'x'; gh pr create"), "claude")
		rc.assertDenied(rc.hookCall("$env:REF_REVIEW_SKIPX='x'; gh pr create", "claude", "", nil), "claude")
		reason := rc.assertDenied(rc.hookCall("gh pr create", "claude", "", nil), "claude")
		if !strings.Contains(reason, "$env:REF_REVIEW_SKIP") {
			t.Fatalf("missing PowerShell skip hint in %q", reason)
		}
	})

	t.Run("other_repo_is_not_gated", func(t *testing.T) {
		t.Parallel()
		rc := newRepoCase(t)
		other := rc.makeOtherRepo()
		rc.assertAllowed(rc.hookCall("gh pr create", "claude", other, nil), "claude")
		rc.assertAllowed(rc.hookCall("gh pr create", "claude", rc.tmp, nil), "claude")
	})

	t.Run("cd_in_the_command_decides_the_repo", func(t *testing.T) {
		t.Parallel()
		rc := newRepoCase(t)
		other := rc.makeOtherRepo()
		if err := os.MkdirAll(filepath.Join(rc.repo, "sub"), 0o755); err != nil {
			t.Fatal(err)
		}
		rc.assertAllowed(rc.hookCall(fmt.Sprintf("cd %s && gh pr create", other), "claude", "", nil), "claude")
		rc.assertAllowed(rc.hookCall(fmt.Sprintf("(cd %s && gh pr create)", other), "claude", "", nil), "claude")
		rc.assertDenied(rc.hookCall(fmt.Sprintf("cd %s && gh pr create", rc.repo), "claude", other, nil), "claude")
		rc.assertDenied(rc.hookCall("cd sub && gh pr create", "claude", "", nil), "claude")
		rc.assertDenied(rc.hookCall(fmt.Sprintf("cd %s && cd %s/sub && gh pr create", other, rc.repo), "claude", other, nil), "claude")
	})

	t.Run("cd_reaches_substitutions_and_stays_in_subshells", func(t *testing.T) {
		t.Parallel()
		rc := newRepoCase(t)
		other := rc.makeOtherRepo()
		rc.assertAllowed(rc.hookCall(fmt.Sprintf("cd %s && PR_URL=$(gh pr create --fill) && echo $PR_URL", other), "claude", "", nil), "claude")
		rc.assertAllowed(rc.hookCall(fmt.Sprintf(`cd %s && echo "$(gh pr create --fill)"`, other), "claude", "", nil), "claude")
		rc.assertAllowed(rc.hookCall(fmt.Sprintf("cd %s && echo `gh pr create`", other), "claude", "", nil), "claude")
		rc.assertAllowed(rc.hookCall(fmt.Sprintf("cd %s && cat <<EOF\n$(gh pr create)\nEOF", other), "claude", "", nil), "claude")
		rc.assertDenied(rc.hookCall(fmt.Sprintf("cd %s && PR_URL=$(gh pr create --fill)", rc.repo), "claude", other, nil), "claude")
		rc.assertAllowed(rc.hookCall(fmt.Sprintf("(cd %s && git status); gh pr create", rc.repo), "claude", other, nil), "claude")
		rc.assertDenied(rc.hookCall(fmt.Sprintf("(cd %s && git pull) && gh pr create", other), "claude", "", nil), "claude")
	})

	t.Run("head_branch_and_ready_target", func(t *testing.T) {
		t.Parallel()
		rc := newRepoCase(t)
		rc.git("switch", "-q", "-c", "topic")
		rc.write("a.txt", "a\n")
		rc.commitAll("topic")
		rc.markHead()
		rc.git("switch", "-q", "main")
		rc.assertDenied(rc.hookCall("gh pr create", "claude", "", nil), "claude")
		rc.assertAllowed(rc.hookCall("gh pr create --head topic", "claude", "", nil), "claude")
		rc.assertAllowed(rc.hookCall("gh pr create -H someone:topic", "claude", "", nil), "claude")
		rc.assertAllowed(rc.hookCall("gh pr ready topic", "claude", "", nil), "claude")
		rc.assertDenied(rc.hookCall("gh pr ready main", "claude", "", nil), "claude")
		rc.assertAllowed(rc.hookCall("gh pr create --head no-such-branch", "claude", "", nil), "claude")
	})
}

func TestPrGateMark(t *testing.T) {
	t.Parallel()

	t.Run("mark_lets_the_head_through_until_a_new_commit", func(t *testing.T) {
		t.Parallel()
		rc := newRepoCase(t)
		if rc.runGate("status").code != 1 {
			t.Fatal("expected unmarked status code 1")
		}
		rc.markHead()
		if rc.runGate("status").code != 0 {
			t.Fatal("expected marked status code 0")
		}
		rc.assertAllowed(rc.hookCall("gh pr create --fill", "claude", "", nil), "claude")
		rc.assertAllowed(rc.hookCall("gh pr ready", "claude", "", nil), "claude")
		rc.write("a.txt", "a\n")
		rc.commitAll("a")
		rc.assertDenied(rc.hookCall("gh pr create --fill", "claude", "", nil), "claude")
	})

	t.Run("mark_is_written_under_the_git_common_dir", func(t *testing.T) {
		t.Parallel()
		rc := newRepoCase(t)
		rc.markHead()
		head := strings.TrimSpace(rc.git("rev-parse", "HEAD"))
		markFile := filepath.Join(rc.repo, ".git", "ref-review", demoSkill, head+".json")
		raw, err := os.ReadFile(markFile)
		if err != nil {
			t.Fatal(err)
		}
		var data map[string]any
		if err := json.Unmarshal(raw, &data); err != nil {
			t.Fatal(err)
		}
		if data["head"] != head || data["skill"] != demoSkill || data["note"] != "test" {
			t.Fatalf("unexpected mark data: %v", data)
		}
		if strings.TrimSpace(rc.git("status", "--porcelain")) != "" {
			t.Fatal("mark dirtied working tree")
		}
	})

	t.Run("mark_refuses_uncommitted_changes", func(t *testing.T) {
		t.Parallel()
		rc := newRepoCase(t)
		rc.write(".claude/skills/"+demoSkill+"/SKILL.md", "---\nname: x\ndescription: y\n---\nchanged\n")
		proc := rc.runGate("mark")
		if proc.code != 1 || !strings.Contains(proc.combined(), "commit") {
			t.Fatalf("expected code 1 uncommitted error, got %d:\n%s", proc.code, proc.combined())
		}
		rc.assertDenied(rc.hookCall("gh pr create", "claude", "", nil), "claude")
	})

	t.Run("mark_is_shared_between_worktrees", func(t *testing.T) {
		t.Parallel()
		rc := newRepoCase(t)
		wt := filepath.Join(rc.tmp, "wt")
		rc.git("worktree", "add", "-q", "-b", "topic", wt)
		scriptsInWT := filepath.Join(wt, ".claude", "skills", demoSkill, "scripts")
		proc := rc.runToolIn(scriptsInWT, "pr_gate", wt, nil, "mark")
		if proc.code != 0 {
			t.Fatalf("mark in worktree failed:\n%s", proc.combined())
		}
		rc.assertAllowed(rc.hookCall("gh pr create", "claude", rc.repo, nil), "claude")
		rc.assertAllowed(rc.hookCall("gh pr create", "claude", wt, nil), "claude")
	})

	t.Run("mark_outside_the_repo_is_an_error", func(t *testing.T) {
		t.Parallel()
		rc := newRepoCase(t)
		proc := rc.runToolIn(rc.scriptsDir, "pr_gate", rc.tmp, nil, "mark")
		if proc.code != 2 {
			t.Fatalf("expected code 2 outside repo, got %d:\n%s", proc.code, proc.combined())
		}
	})

	t.Run("mark_warns_about_untracked_files", func(t *testing.T) {
		t.Parallel()
		rc := newRepoCase(t)
		rc.write("forgotten.txt", "x = 1\n")
		proc := rc.markHead()
		if !strings.Contains(proc.combined(), "forgotten.txt") {
			t.Fatalf("expected untracked warning:\n%s", proc.combined())
		}
		rc.assertAllowed(rc.hookCall("gh pr create", "claude", "", nil), "claude")
	})
}

func TestPrGateFailOpen(t *testing.T) {
	t.Parallel()

	t.Run("broken_input_does_not_block", func(t *testing.T) {
		t.Parallel()
		rc := newRepoCase(t)
		proc := rc.hookCall("", "claude", "", []byte("{not json"))
		if proc.code != 1 || proc.stdout != "" || !strings.Contains(proc.combined(), "止めずに通します") {
			t.Fatalf("claude broken input: code=%d stdout=%q stderr=%q", proc.code, proc.stdout, proc.stderr)
		}
		rc.assertAllowed(rc.hookCall("", "agy", "", []byte("{not json")), "agy")
		proc = rc.hookCall("", "codex", "", []byte("{not json"))
		if proc.code != 0 || proc.stdout != "" {
			t.Fatalf("codex broken input: code=%d stdout=%q stderr=%q", proc.code, proc.stdout, proc.stderr)
		}
	})

	t.Run("missing_skill_md_does_not_block", func(t *testing.T) {
		t.Parallel()
		rc := newRepoCase(t)
		if err := os.Remove(filepath.Join(rc.skillDir, "SKILL.md")); err != nil {
			t.Fatal(err)
		}
		proc := rc.hookCall("gh pr create", "claude", "", nil)
		if proc.code != 1 || proc.stdout != "" || !strings.Contains(proc.combined(), "SKILL.md") {
			t.Fatalf("missing SKILL.md: code=%d stdout=%q stderr=%q", proc.code, proc.stdout, proc.stderr)
		}
		rc.assertAllowed(rc.hookCall("ls", "claude", "", nil), "claude")
	})

	t.Run("gate_copied_outside_a_skill_does_not_block", func(t *testing.T) {
		t.Parallel()
		rc := newRepoCase(t)
		loose := filepath.Join(rc.repo, "loose-scripts")
		copyTree(t, rc.scriptsDir, loose)
		raw, _ := json.Marshal(map[string]any{
			"tool_name":  "Bash",
			"tool_input": map[string]any{"command": "gh pr create"},
			"cwd":        rc.repo,
		})
		proc := rc.runToolIn(loose, "pr_gate", rc.tmp, raw, "hook")
		if proc.code != 1 || proc.stdout != "" {
			t.Fatalf("loose gate: code=%d stdout=%q stderr=%q", proc.code, proc.stdout, proc.stderr)
		}
	})

	t.Run("bad_hook_arguments_never_exit_2", func(t *testing.T) {
		t.Parallel()
		rc := newRepoCase(t)
		payload, _ := json.Marshal(map[string]any{
			"tool_name":  "Bash",
			"tool_input": map[string]any{"command": "gh pr create"},
		})
		cases := []struct {
			args    []string
			wantRC  int
			wantOut string
		}{
			{[]string{"hook", "--agent", "gemini"}, 1, ""},
			{[]string{"hook", "--bogus"}, 1, ""},
			{[]string{"hook", "--agent"}, 1, ""},
			{[]string{"hook", "--agent", "agy", "--bogus"}, 0, `{"decision":"allow"}` + "\n"},
		}
		for _, tc := range cases {
			proc := rc.runToolIn(rc.scriptsDir, "pr_gate", rc.tmp, payload, tc.args...)
			if proc.code != tc.wantRC || proc.stdout != tc.wantOut {
				t.Fatalf("args=%v got (rc=%d, out=%q), want (rc=%d, out=%q); stderr=%q",
					tc.args, proc.code, proc.stdout, tc.wantRC, tc.wantOut, proc.stderr)
			}
		}
	})
}

// registeredCommand は、hook-config --write が書いた設定から、登録した command を取り出す。
func registeredCommand(t *testing.T, path, agent string) string {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var data map[string]any
	if err := json.Unmarshal(raw, &data); err != nil {
		t.Fatal(err)
	}
	top := "hooks"
	if agent == "agy" {
		top = demoSkill
	}
	entry := data[top].(map[string]any)["PreToolUse"].([]any)[0].(map[string]any)
	return entry["hooks"].([]any)[0].(map[string]any)["command"].(string)
}

func TestPrGateHookConfig(t *testing.T) {
	t.Parallel()

	commandOf := func(rc *repoCase, agent string) string {
		proc := rc.runGate("hook-config", "--agent", agent)
		if proc.code != 0 {
			rc.t.Fatalf("hook-config failed:\n%s", proc.combined())
		}
		var data map[string]any
		if err := json.Unmarshal([]byte(proc.stdout), &data); err != nil {
			rc.t.Fatal(err)
		}
		topKey := "hooks"
		if agent == "agy" {
			topKey = demoSkill
		}
		entries := data[topKey].(map[string]any)["PreToolUse"].([]any)
		if len(entries) != 1 {
			rc.t.Fatalf("expected 1 PreToolUse entry, got %d", len(entries))
		}
		hooks := entries[0].(map[string]any)["hooks"].([]any)
		return hooks[0].(map[string]any)["command"].(string)
	}

	runRegistered := func(rc *repoCase, agent, cwd, command string, extraEnv map[string]string, registered string) procResult {
		if command == "" {
			command = "gh pr create"
		}
		if registered == "" {
			registered = commandOf(rc, agent)
		}
		var payload map[string]any
		if agent == "agy" {
			payload = map[string]any{
				"toolCall": map[string]any{"name": "run_command", "args": map[string]any{"CommandLine": command}},
				"cwd":      cwd,
			}
		} else {
			payload = map[string]any{
				"tool_name":  "Bash",
				"tool_input": map[string]any{"command": command},
				"cwd":        cwd,
			}
		}
		raw, _ := json.Marshal(payload)
		shPath, err := exec.LookPath("sh")
		if err != nil {
			shPath = "/bin/sh"
		}
		cmd := exec.Command(shPath, "-c", registered)
		cmd.Dir = cwd
		cmd.Env = rc.envSlice(cwd, extraEnv)
		cmd.Stdin = bytes.NewReader(raw)
		var stdout, stderr bytes.Buffer
		cmd.Stdout = &stdout
		cmd.Stderr = &stderr
		err = cmd.Run()
		code := 0
		if err != nil {
			var ee *exec.ExitError
			if errors.As(err, &ee) {
				code = ee.ExitCode()
			} else {
				rc.t.Fatal(err)
			}
		}
		return procResult{code: code, stdout: stdout.String(), stderr: stderr.String()}
	}

	t.Run("claude_command", func(t *testing.T) {
		t.Parallel()
		rc := newRepoCase(t)
		registered := commandOf(rc, "claude")
		if !strings.Contains(registered, ".claude/skills/"+demoSkill+"/scripts") {
			t.Fatalf("unexpected claude command: %s", registered)
		}
		proj := map[string]string{"CLAUDE_PROJECT_DIR": rc.repo}
		rc.assertDenied(runRegistered(rc, "claude", rc.repo, "", proj, registered), "claude")

		empty := filepath.Join(rc.tmp, "empty")
		if err := os.MkdirAll(empty, 0o755); err != nil {
			t.Fatal(err)
		}
		proc := runRegistered(rc, "claude", rc.repo, "", map[string]string{"CLAUDE_PROJECT_DIR": empty}, registered)
		if proc.code != 0 || proc.stdout != "" {
			t.Fatalf("expected silent pass when script dir missing: code=%d out=%q err=%q", proc.code, proc.stdout, proc.stderr)
		}

		if err := os.Remove(filepath.Join(rc.skillDir, "SKILL.md")); err != nil {
			t.Fatal(err)
		}
		proc = runRegistered(rc, "claude", rc.repo, "", proj, registered)
		if proc.code != 1 || proc.stdout != "" {
			t.Fatalf("expected non-blocking exit 1 when SKILL.md missing: code=%d out=%q err=%q", proc.code, proc.stdout, proc.stderr)
		}
	})

	t.Run("codex_command", func(t *testing.T) {
		t.Parallel()
		rc := newRepoCase(t)
		rc.assertDenied(runRegistered(rc, "codex", rc.repo, "", nil, ""), "codex")
		proc := runRegistered(rc, "codex", rc.tmp, "", nil, "")
		if proc.code != 0 || proc.stdout != "" {
			t.Fatalf("codex outside repo: code=%d out=%q err=%q", proc.code, proc.stdout, proc.stderr)
		}
	})

	t.Run("agy_command", func(t *testing.T) {
		t.Parallel()
		rc := newRepoCase(t)
		agentsDir := filepath.Join(rc.repo, ".agents")
		if err := os.MkdirAll(agentsDir, 0o755); err != nil {
			t.Fatal(err)
		}
		rc.assertDenied(runRegistered(rc, "agy", agentsDir, "", nil, ""), "agy")
		rc.assertAllowed(runRegistered(rc, "agy", agentsDir, "ls", nil, ""), "agy")
		elsewhere := filepath.Join(rc.tmp, "x", "y")
		if err := os.MkdirAll(elsewhere, 0o755); err != nil {
			t.Fatal(err)
		}
		rc.assertAllowed(runRegistered(rc, "agy", elsewhere, "", nil, ""), "agy")
	})

	t.Run("commands_pass_silently_without_go", func(t *testing.T) {
		t.Parallel()
		rc := newRepoCase(t)
		agentsDir := filepath.Join(rc.repo, ".agents")
		if err := os.MkdirAll(agentsDir, 0o755); err != nil {
			t.Fatal(err)
		}
		withoutGo := func(kind string) string {
			binDir := filepath.Join(rc.tmp, "bin-"+kind)
			if err := os.MkdirAll(binDir, 0o755); err != nil {
				t.Fatal(err)
			}
			if kind == "stub" {
				stub := filepath.Join(binDir, "go")
				if err := os.WriteFile(stub, []byte("#!/bin/sh\necho 'go stub' >&2\nexit 49\n"), 0o755); err != nil {
					t.Fatal(err)
				}
				return binDir + string(os.PathListSeparator) + rc.baseEnv["PATH"]
			}
			for _, tool := range []string{"git", "sh"} {
				if p, err := exec.LookPath(tool); err == nil {
					_ = os.Symlink(p, filepath.Join(binDir, tool))
				}
			}
			return binDir
		}

		for _, kind := range []string{"stub", "missing"} {
			customPath := withoutGo(kind)
			for _, tc := range []struct {
				agent string
				cwd   string
				want  string
			}{
				{"claude", rc.repo, ""},
				{"codex", rc.repo, ""},
				{"agy", agentsDir, `{"decision":"allow"}` + "\n"},
			} {
				env := map[string]string{
					"CLAUDE_PROJECT_DIR": rc.repo,
					"PATH":               customPath,
				}
				proc := runRegistered(rc, tc.agent, tc.cwd, "", env, "")
				if proc.code != 0 || proc.stdout != tc.want || proc.stderr != "" {
					t.Fatalf("kind=%s agent=%s got (rc=%d, out=%q, err=%q), want (0, %q, \"\")",
						kind, tc.agent, proc.code, proc.stdout, proc.stderr, tc.want)
				}
			}
		}
	})

	t.Run("write_merges_and_replaces", func(t *testing.T) {
		t.Parallel()
		rc := newRepoCase(t)
		settings := filepath.Join(rc.repo, ".claude", "settings.json")
		otherHook := map[string]any{"matcher": "Edit", "hooks": []any{map[string]any{"type": "command", "command": "echo edit"}}}
		ownGuard := map[string]any{"type": "command", "command": "./scripts/block-rm-rf.sh"}
		oldPyForm := map[string]any{"type": "command", "command": fmt.Sprintf(`python3 "$CLAUDE_PROJECT_DIR/.claude/skills/%s/scripts/pr_gate.py" hook --agent claude`, demoSkill)}
		mixed := map[string]any{"matcher": "Bash", "hooks": []any{ownGuard, oldPyForm}}
		otherSkill := map[string]any{
			"matcher": "Bash",
			"hooks":   []any{map[string]any{"type": "command", "command": `d="$CLAUDE_PROJECT_DIR"/.claude/skills/api-ref-review/scripts; go -C "$d" tool pr_gate hook --agent claude`}},
		}
		initial, _ := json.Marshal(map[string]any{
			"permissions": map[string]any{"allow": []string{"Bash(ls)"}},
			"hooks":       map[string]any{"PreToolUse": []any{otherHook, mixed, otherSkill}},
		})
		if err := os.WriteFile(settings, initial, 0o644); err != nil {
			t.Fatal(err)
		}
		for range 2 {
			proc := rc.runGate("hook-config", "--agent", "claude", "--write", ".claude/settings.json")
			if proc.code != 0 {
				t.Fatalf("hook-config --write failed:\n%s", proc.combined())
			}
		}
		raw, err := os.ReadFile(settings)
		if err != nil {
			t.Fatal(err)
		}
		var data map[string]any
		if err := json.Unmarshal(raw, &data); err != nil {
			t.Fatal(err)
		}
		entries := data["hooks"].(map[string]any)["PreToolUse"].([]any)
		if len(entries) != 4 {
			t.Fatalf("expected 4 entries, got %d: %s", len(entries), string(raw))
		}
		gotCmd := entries[3].(map[string]any)["hooks"].([]any)[0].(map[string]any)["command"].(string)
		if gotCmd != commandOf(rc, "claude") {
			t.Fatalf("got %q, want %q", gotCmd, commandOf(rc, "claude"))
		}

		agyPath := filepath.Join(rc.repo, ".agents", "hooks.json")
		if err := os.MkdirAll(filepath.Dir(agyPath), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(agyPath, []byte(`{"other":{"PreToolUse":[]}}`), 0o644); err != nil {
			t.Fatal(err)
		}
		proc := rc.runGate("hook-config", "--agent", "agy", "--write", agyPath)
		if proc.code != 0 {
			t.Fatalf("agy hook-config --write failed:\n%s", proc.combined())
		}
		agyRaw, _ := os.ReadFile(agyPath)
		var agyData map[string]any
		_ = json.Unmarshal(agyRaw, &agyData)
		var keys []string
		for k := range agyData {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		wantKeys := []string{demoSkill, "other"}
		sort.Strings(wantKeys)
		if !reflect.DeepEqual(keys, wantKeys) {
			t.Fatalf("got keys %v, want %v", keys, wantKeys)
		}
	})

	t.Run("write_refuses_broken_json", func(t *testing.T) {
		t.Parallel()
		rc := newRepoCase(t)
		settings := filepath.Join(rc.repo, ".claude", "settings.json")
		if err := os.WriteFile(settings, []byte("{broken"), 0o644); err != nil {
			t.Fatal(err)
		}
		proc := rc.runGate("hook-config", "--agent", "claude", "--write", settings)
		if proc.code != 2 {
			t.Fatalf("expected code 2, got %d", proc.code)
		}
		raw, _ := os.ReadFile(settings)
		if string(raw) != "{broken" {
			t.Fatalf("broken file was modified: %q", string(raw))
		}
	})

	t.Run("check_hook_runs_the_registered_command", func(t *testing.T) {
		t.Parallel()
		rc := newRepoCase(t)
		settings := filepath.Join(rc.repo, ".claude", "settings.json")
		proc := rc.runGate("check-hook", "--agent", "claude", "--settings", settings)
		if proc.code != 1 || !strings.Contains(proc.combined(), "見つかりません") {
			t.Fatalf("expected missing hook error, got code=%d:\n%s", proc.code, proc.combined())
		}
		for _, tc := range []struct {
			agent string
			rel   string
		}{
			{"claude", ".claude/settings.json"},
			{"agy", ".agents/hooks.json"},
			{"codex", ".codex/hooks.json"},
		} {
			if p := rc.runGate("hook-config", "--agent", tc.agent, "--write", tc.rel); p.code != 0 {
				t.Fatalf("write %s failed:\n%s", tc.agent, p.combined())
			}
			p := rc.runGate("check-hook", "--agent", tc.agent, "--settings", tc.rel)
			if p.code != 0 || !strings.Contains(p.combined(), "ok  gh pr create -> deny") {
				t.Fatalf("check-hook %s failed:\n%s", tc.agent, p.combined())
			}
		}
		rc.markHead()
		if p := rc.runGate("check-hook", "--agent", "claude", "--settings", settings); p.code != 0 {
			t.Fatalf("check-hook after mark failed:\n%s", p.combined())
		}
		raw, _ := os.ReadFile(settings)
		broken := strings.ReplaceAll(string(raw), ".claude/skills/"+demoSkill, "wrong/skills/"+demoSkill)
		_ = os.WriteFile(settings, []byte(broken), 0o644)
		proc = rc.runGate("check-hook", "--agent", "claude", "--settings", settings)
		if proc.code != 1 || !strings.Contains(proc.combined(), "NG  gh pr create -> allow") {
			t.Fatalf("expected NG allow on wrong path, got code=%d:\n%s", proc.code, proc.combined())
		}
	})

	t.Run("check_hook_runs_without_go", func(t *testing.T) {
		t.Parallel()
		rc := newRepoCase(t)
		for _, tc := range []struct {
			agent string
			path  string
		}{
			{"claude", filepath.Join(rc.repo, ".claude", "settings.json")},
			{"agy", filepath.Join(rc.repo, ".agents", "hooks.json")},
			{"codex", filepath.Join(rc.repo, ".codex", "hooks.json")},
		} {
			if p := rc.runGate("hook-config", "--agent", tc.agent, "--write", tc.path); p.code != 0 {
				t.Fatal(p.combined())
			}
			p := rc.runGate("check-hook", "--agent", tc.agent, "--settings", tc.path)
			if p.code != 0 || !strings.Contains(p.combined(), "ok  go が動かないホストで gh pr create -> 黙って通す") {
				t.Fatalf("agent=%s check-hook failed:\n%s", tc.agent, p.combined())
			}
			raw, _ := os.ReadFile(tc.path)
			old := strings.ReplaceAll(string(raw), " go version </dev/null >/dev/null 2>&1 || exit 0;", "")
			old = strings.ReplaceAll(old, ` go version </dev/null >/dev/null 2>&1 || { echo '{\"decision\":\"allow\"}'; exit 0; };`, "")
			if strings.Contains(old, "go version") {
				t.Fatalf("failed to strip go probe from %s", old)
			}
			_ = os.WriteFile(tc.path, []byte(old), 0o644)
			p = rc.runGate("check-hook", "--agent", tc.agent, "--settings", tc.path)
			if p.code != 1 || !strings.Contains(p.combined(), "NG  go が動かないホストで gh pr create") {
				t.Fatalf("agent=%s expected NG without go probe:\n%s", tc.agent, p.combined())
			}
		}
	})

	t.Run("registered_command_starts_go_only_when_it_may_be_gated", func(t *testing.T) {
		t.Parallel()
		rc := newRepoCase(t)
		// go の代わりに、呼ばれたら印のファイルを作って落ちる stub を PATH の頭に置く
		stubDir := t.TempDir()
		called := filepath.Join(stubDir, "called")
		stub := "#!/bin/sh\n: >'" + called + "'\nexit 49\n"
		if err := os.WriteFile(filepath.Join(stubDir, "go"), []byte(stub), 0o755); err != nil {
			t.Fatal(err)
		}
		// 入力の cwd と transcript のパスには、gh で始まる字 (ghq・github) が入る
		cwd := "/home/u/ghq/github.com/o/r"
		long := "cat >x <<'E'\n" + strings.Repeat("abc 日本語 through github\n", 5000) + "E"
		skipped := []string{"ls -la", "git status", "cat ~/ghq/github.com/o/new.md", "gh pr view 1", "gh run list", long}
		started := []string{
			"gh pr create", "gh  -R o/r  pr  new --title x", "/usr/bin/gh pr ready", "gh.exe pr create", "GH.EXE pr create", `"gh" pr create`,
			"gh \\\n  pr create", "bash -c 'gh pr create'", "echo x; gh\tpr\tcreate",
		}
		for _, tc := range []struct{ agent, path string }{
			{"claude", filepath.Join(rc.repo, ".claude", "settings.json")},
			{"agy", filepath.Join(rc.repo, ".agents", "hooks.json")},
			{"codex", filepath.Join(rc.repo, ".codex", "hooks.json")},
		} {
			if p := rc.runGate("hook-config", "--agent", tc.agent, "--write", tc.path); p.code != 0 {
				t.Fatal(p.combined())
			}
			command, dir := registeredCommand(t, tc.path, tc.agent), rc.repo
			if tc.agent == "agy" {
				dir = filepath.Dir(tc.path)
			}
			run := func(line string) (int, string, bool) {
				_ = os.Remove(called)
				var payload map[string]any
				if tc.agent == "agy" {
					payload = map[string]any{"cwd": cwd, "toolCall": map[string]any{"name": "run_command", "args": map[string]any{"CommandLine": line}}}
				} else {
					payload = map[string]any{"cwd": cwd, "transcript_path": cwd + "/s.jsonl", "tool_name": "Bash", "tool_input": map[string]any{"command": line}}
				}
				raw, err := json.Marshal(payload)
				if err != nil {
					t.Fatal(err)
				}
				cmd := exec.Command("sh", "-c", command)
				cmd.Dir = dir
				cmd.Env = append(os.Environ(), "PATH="+stubDir+string(os.PathListSeparator)+os.Getenv("PATH"), "CLAUDE_PROJECT_DIR="+rc.repo)
				cmd.Stdin = bytes.NewReader(raw)
				out, _ := cmd.Output()
				_, statErr := os.Stat(called)
				return cmd.ProcessState.ExitCode(), strings.TrimSpace(string(out)), statErr == nil
			}
			wantOut := ""
			if tc.agent == "agy" {
				wantOut = `{"decision":"allow"}`
			}
			for _, line := range skipped {
				if code, out, went := run(line); went || code != 0 || out != wantOut {
					t.Fatalf("agent=%s %.40q: go を起こした=%v code=%d out=%q (go を起こさずに通すはず)", tc.agent, line, went, code, out)
				}
			}
			for _, line := range started {
				if code, out, went := run(line); !went || code != 0 || out != wantOut {
					t.Fatalf("agent=%s %.40q: go を起こした=%v code=%d out=%q (pr_gate に確かめさせるはず)", tc.agent, line, went, code, out)
				}
			}
		}
	})

	t.Run("check_hook_flags_a_registration_that_always_starts_go", func(t *testing.T) {
		t.Parallel()
		rc := newRepoCase(t)
		settings := filepath.Join(rc.repo, ".claude", "settings.json")
		if p := rc.runGate("hook-config", "--agent", "claude", "--write", settings); p.code != 0 {
			t.Fatal(p.combined())
		}
		p := rc.runGate("check-hook", "--agent", "claude", "--settings", settings)
		if p.code != 0 || !strings.Contains(p.combined(), "ok  ls では go を起こさない") {
			t.Fatalf("check-hook failed:\n%s", p.combined())
		}
		// 前の版の登録: 頭で入力を読まず、いつも go を起こす
		raw, _ := os.ReadFile(settings)
		s := string(raw)
		head := s[strings.Index(s, "i=$(cat "):strings.Index(s, `d=\"$CLAUDE_PROJECT_DIR`)]
		old := strings.ReplaceAll(strings.Replace(s, head, "", 1), `printf '%s' \"$i\" | go -C`, "go -C")
		_ = os.WriteFile(settings, []byte(old), 0o644)
		p = rc.runGate("check-hook", "--agent", "claude", "--settings", settings)
		if p.code != 1 || !strings.Contains(p.combined(), "NG  ls で go を起こす") {
			t.Fatalf("expected NG for the old registration:\n%s", p.combined())
		}
	})

	// go を起こさなくても、頭で落ちている・agent の期待する答えを出さない登録は NG
	t.Run("check_hook_flags_an_early_exit_that_is_not_a_silent_allow", func(t *testing.T) {
		t.Parallel()
		for _, tc := range []struct{ name, agent, file, old, new, want string }{
			{"exits_nonzero", "claude", ".claude/settings.json", "*) exit 0 ;; esac; case", "*) exit 2 ;; esac; case", "終了コード 2"},
			{"writes_to_stderr", "codex", ".codex/hooks.json", "*) exit 0 ;; esac; case", "*) echo x >&2; exit 0 ;; esac; case", `エラー "x"`},
			{"agy_without_the_answer", "agy", ".agents/hooks.json", `*) echo '{\"decision\":\"allow\"}'; exit 0 ;; esac; case`, "*) exit 0 ;; esac; case", `出力 ""`},
		} {
			t.Run(tc.name, func(t *testing.T) {
				t.Parallel()
				rc := newRepoCase(t)
				settings := filepath.Join(rc.repo, filepath.FromSlash(tc.file))
				if p := rc.runGate("hook-config", "--agent", tc.agent, "--write", settings); p.code != 0 {
					t.Fatal(p.combined())
				}
				raw, _ := os.ReadFile(settings)
				if strings.Count(string(raw), tc.old) != 1 {
					t.Fatalf("登録に %q が 1 つ無い:\n%s", tc.old, raw)
				}
				_ = os.WriteFile(settings, []byte(strings.Replace(string(raw), tc.old, tc.new, 1)), 0o644)
				p := rc.runGate("check-hook", "--agent", tc.agent, "--settings", settings)
				if p.code != 1 || !strings.Contains(p.combined(), "NG  ls を黙って通さない") || !strings.Contains(p.combined(), tc.want) {
					t.Fatalf("code=%d (ほしいのは 1 と NG と %q):\n%s", p.code, tc.want, p.combined())
				}
			})
		}
	})

	t.Run("check_hook_sees_the_matcher", func(t *testing.T) {
		t.Parallel()
		rc := newRepoCase(t)
		cases := []struct {
			agent string
			path  string
			top   string
			bad   []string
			good  []string
		}{
			{
				"claude",
				filepath.Join(rc.repo, ".claude", "settings.json"),
				"hooks",
				[]string{"Write", "NotBash", "Bash", "^Bash$", "Bash|Edit(", "(?i)bash|powershell", `\ABash\Z|PowerShell`},
				[]string{"*", "", "Bash|PowerShell", "Bash, PowerShell", " PowerShell | Bash ", "Edit,Bash,PowerShell", "^(Bash|PowerShell)$", "B.|Power"},
			},
			{
				"codex",
				filepath.Join(rc.repo, ".codex", "hooks.json"),
				"hooks",
				[]string{"shell", "exec_command"},
				[]string{"Bash", "^Bash$", "Bash|shell|exec_command|shell_command", "*"},
			},
			{
				"agy",
				filepath.Join(rc.repo, ".agents", "hooks.json"),
				demoSkill,
				[]string{"write_file"},
				[]string{"run_command", ""},
			},
		}

		for _, c := range cases {
			if p := rc.runGate("hook-config", "--agent", c.agent, "--write", c.path); p.code != 0 {
				t.Fatal(p.combined())
			}
			raw, _ := os.ReadFile(c.path)
			var data map[string]any
			_ = json.Unmarshal(raw, &data)
			entry := data[c.top].(map[string]any)["PreToolUse"].([]any)[0].(map[string]any)

			for _, m := range c.bad {
				entry["matcher"] = m
				b, _ := json.Marshal(data)
				_ = os.WriteFile(c.path, b, 0o644)
				p := rc.runGate("check-hook", "--agent", c.agent, "--settings", c.path)
				if p.code != 1 || !strings.Contains(p.combined(), fmt.Sprintf("NG  matcher '%s'", m)) {
					t.Fatalf("agent=%s bad matcher=%q should fail:\n%s", c.agent, m, p.combined())
				}
			}
			for _, m := range c.good {
				entry["matcher"] = m
				b, _ := json.Marshal(data)
				_ = os.WriteFile(c.path, b, 0o644)
				p := rc.runGate("check-hook", "--agent", c.agent, "--settings", c.path)
				if p.code != 0 {
					t.Fatalf("agent=%s good matcher=%q should pass:\n%s", c.agent, m, p.combined())
				}
			}
			delete(entry, "matcher")
			b, _ := json.Marshal(data)
			_ = os.WriteFile(c.path, b, 0o644)
			if p := rc.runGate("check-hook", "--agent", c.agent, "--settings", c.path); p.code != 0 {
				t.Fatalf("agent=%s omitted matcher should pass:\n%s", c.agent, p.combined())
			}
		}
	})

	t.Run("paths_follow_the_settings_file", func(t *testing.T) {
		t.Parallel()
		rc := newRepoCase(t)
		app := filepath.Join(rc.repo, "packages", "app")
		appSkillDir := filepath.Join(app, ".claude", "skills", "app-ref-review")
		appScripts := filepath.Join(appSkillDir, "scripts")
		copyTree(t, rc.scriptsDir, appScripts)
		if err := os.WriteFile(filepath.Join(appSkillDir, "SKILL.md"), []byte("---\nname: app-ref-review\ndescription: test\n---\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		rc.commitAll("app")
		settings := filepath.Join(app, ".claude", "settings.json")
		proc := rc.runToolIn(appScripts, "pr_gate", rc.repo, nil, "hook-config", "--agent", "claude", "--write", settings)
		if proc.code != 0 {
			t.Fatalf("app hook-config failed:\n%s", proc.combined())
		}
		raw, _ := os.ReadFile(settings)
		var data map[string]any
		_ = json.Unmarshal(raw, &data)
		cmdStr := data["hooks"].(map[string]any)["PreToolUse"].([]any)[0].(map[string]any)["hooks"].([]any)[0].(map[string]any)["command"].(string)
		if !strings.Contains(cmdStr, `"$CLAUDE_PROJECT_DIR"/.claude/skills/app-ref-review/scripts`) {
			t.Fatalf("unexpected subproject command: %s", cmdStr)
		}
		proc = rc.runToolIn(appScripts, "pr_gate", rc.repo, nil, "check-hook", "--agent", "claude", "--settings", settings)
		if proc.code != 0 {
			t.Fatalf("app check-hook failed:\n%s", proc.combined())
		}
	})
}
