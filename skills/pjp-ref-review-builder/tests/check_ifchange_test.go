// 雛形の cmd/check_ifchange (<name>.LINT.IfChange / ThenChange の印の検査) を、一時的な git の repo で確かめる。
package refreview_test

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func makeBlock(comment, name, targets, body, end string) string {
	if body == "" {
		body = "x = 1"
	}
	tail := ""
	if end != "" {
		tail = " " + end
	}
	return fmt.Sprintf("%s %s.LINT.IfChange(%s)%s\n%s\n%s %s.LINT.ThenChange(%s)%s\n",
		comment, demoSkill, name, tail, body, comment, demoSkill, targets, tail)
}

func assertCheckerOK(t *testing.T, p procResult) {
	t.Helper()
	if p.code != 0 || !strings.Contains(p.combined(), "通る") {
		t.Fatalf("expected ok (code 0 with 通る), got code=%d:\n%s", p.code, p.combined())
	}
}

func assertCheckerProblem(t *testing.T, p procResult, needles ...string) {
	t.Helper()
	if p.code != 1 {
		t.Fatalf("expected problem (code 1), got code=%d:\n%s", p.code, p.combined())
	}
	comb := p.combined()
	for _, n := range needles {
		if !strings.Contains(comb, n) {
			t.Fatalf("missing %q in output:\n%s", n, comb)
		}
	}
}

func TestCheckIfChangeLint(t *testing.T) {
	t.Parallel()

	t.Run("pairs_across_languages_pass", func(t *testing.T) {
		t.Parallel()
		rc := newRepoCase(t)
		rc.write("src/kind.rs", "enum Kind {}\n"+makeBlock("//", "kind", "scripts/read.go:kind, docs/kinds.md:kind", "", ""))
		rc.write("scripts/read.go", makeBlock("//", "kind", "src/kind.rs:kind", "", ""))
		rc.write("docs/kinds.md", "# Kinds\n\n"+makeBlock("<!--", "kind", "src/kind.rs:kind", "| a |", "-->"))
		rc.write("web/index.html", makeBlock("<!--", "label", "web/app.css:label", "<p>a</p>", "-->"))
		rc.write("web/app.css", makeBlock("/*", "label", "web/index.html:label", "p {}", "*/"))
		rc.write("db/schema.sql", makeBlock("--", "cols", "conf/app.ini:cols", "CREATE TABLE t (a int);", ""))
		rc.write("conf/app.ini", makeBlock(";", "cols", "db/schema.sql:cols", "a = 1", ""))
		rc.commitAll("pairs")
		proc := rc.runChecker("--list")
		assertCheckerOK(t, proc)
		if !strings.Contains(proc.combined(), "塊 7") ||
			!strings.Contains(proc.combined(), "src/kind.rs:2: IfChange(kind) -> scripts/read.go:kind, docs/kinds.md:kind") {
			t.Fatalf("unexpected --list output:\n%s", proc.combined())
		}
	})

	t.Run("other_names_and_placeholders_are_ignored", func(t *testing.T) {
		t.Parallel()
		rc := newRepoCase(t)
		rc.write("docs/rules.md",
			"印は `<name>.LINT.IfChange(<塊の名前>)` と書く。\n\n```\n// <name>.LINT.IfChange(kind)\n// <name>.LINT.ThenChange(src/a.rs:kind)\n```\n")
		rc.write("vendor/lib.cc", "// LINT.IfChange\nint a;\n// LINT.ThenChange(//other/file.cc)\n")
		rc.write("src/b.sh", "# other.LINT.IfChange(x)\n# other.LINT.ThenChange(nowhere.sh:x)\n")
		rc.commitAll("ignored")
		assertCheckerOK(t, rc.runChecker())
	})

	t.Run("name_outside_a_marker_line_fails", func(t *testing.T) {
		t.Parallel()
		rc := newRepoCase(t)
		rc.write("docs/rules.md", fmt.Sprintf("印は `%s.LINT.IfChange(kind)` と書く。\n", demoSkill))
		rc.write("src/a.rs", fmt.Sprintf("let a = 1; // %s.LINT.IfChange(a)\n", demoSkill))
		rc.write("src/b.css", fmt.Sprintf("/* %s.LINT.IfChange(b)\n", demoSkill))
		rc.commitAll("bad")
		assertCheckerProblem(t, rc.runChecker(),
			"docs/rules.md:1: ",
			"src/a.rs:1: ",
			"<name> の置き字",
			"src/b.css:1: コメント /* … */ は印と同じ行で閉じます",
		)
	})

	t.Run("structure_problems", func(t *testing.T) {
		t.Parallel()
		rc := newRepoCase(t)
		rc.write("a.sh", fmt.Sprintf("# %s.LINT.IfChange()\nx\n# %s.LINT.ThenChange(b.sh:b)\n", demoSkill, demoSkill))
		rc.write("b.sh", fmt.Sprintf("# %s.LINT.IfChange(b)\nx\n", demoSkill))
		rc.write("c.sh", fmt.Sprintf("# %s.LINT.ThenChange(a.sh:a)\n", demoSkill))
		rc.write("d.sh",
			fmt.Sprintf("# %s.LINT.IfChange(d)\n# %s.LINT.IfChange(e)\nx\n# %s.LINT.ThenChange(b.sh:b)\n", demoSkill, demoSkill, demoSkill)+
				fmt.Sprintf("# %s.LINT.IfChange(f)\nx\n# %s.LINT.ThenChange(b.sh:b)\n", demoSkill, demoSkill)+
				fmt.Sprintf("# %s.LINT.IfChange(f)\nx\n# %s.LINT.ThenChange(b.sh:b)\n", demoSkill, demoSkill),
		)
		rc.write("e.sh",
			makeBlock("#", "g", "missing.sh:g", "", "")+
				makeBlock("#", "h", "b.sh:nope", "", "")+
				makeBlock("#", "i", "e.sh:i, b.sh:b", "", "")+
				makeBlock("#", "j", `b.sh, /abs.sh:x, ../up.sh:x, sub\win.sh:x`, "", "")+
				fmt.Sprintf("# %s.LINT.IfChange(k)\nx = 1\n# %s.LINT.ThenChange()\n", demoSkill, demoSkill),
		)
		rc.commitAll("problems")
		assertCheckerProblem(t, rc.runChecker(),
			"a.sh:1: IfChange(<塊の名前>) には名前を付けます",
			"b.sh:1: IfChange を ThenChange(…) で閉じていません",
			"c.sh:1: ThenChange の前に、対になる IfChange(<塊の名前>) がありません",
			"d.sh:2: 塊は入れ子にしません (1 行目の IfChange を ThenChange で閉じていない)",
			"d.sh:8: 塊の名前 f は、同じファイルの 5 行目でも使っています",
			"e.sh:3: ThenChange の相手 missing.sh がありません",
			"e.sh:6: ThenChange の相手 b.sh に IfChange(nope) がありません",
			"e.sh:9: ThenChange の相手に、自分の塊 (e.sh:i) を書きません",
			"ThenChange の相手 'b.sh' は <パス>:<塊の名前> の形で書きます",
			"ThenChange の相手のパス '/abs.sh' は、repo の root からの相対パス",
			"ThenChange の相手のパス '../up.sh'",
			`ThenChange の相手のパス 'sub\win.sh'`,
			"e.sh:15: ThenChange(<パス>:<塊の名前>, …) に相手を書きます",
		)
	})

	t.Run("crlf_and_bom_files_are_read", func(t *testing.T) {
		t.Parallel()
		rc := newRepoCase(t)
		rc.write("win/setup.ps1", "\uFEFF"+strings.ReplaceAll(makeBlock("#", "port", "win/app.ini:port", "", ""), "\n", "\r\n"))
		rc.write("win/app.ini", strings.ReplaceAll(makeBlock(";", "port", "win/setup.ps1:port", "", ""), "\n", "\r\n"))
		assertCheckerOK(t, rc.runChecker())
	})

	t.Run("partners_must_point_back", func(t *testing.T) {
		t.Parallel()
		rc := newRepoCase(t)
		rc.write("a.sh", makeBlock("#", "a", "b.sh:b", "", ""))
		rc.write("b.sh", makeBlock("#", "b", "c.sh:c", "", ""))
		rc.write("c.sh", makeBlock("#", "c", "b.sh:b", "", ""))
		assertCheckerProblem(t, rc.runChecker(), "a.sh:3: 相手 b.sh:b の ThenChange に a.sh:a がありません (組の塊は互いを指す)")
	})

	t.Run("color_config_does_not_hide_markers", func(t *testing.T) {
		t.Parallel()
		rc := newRepoCase(t)
		rc.git("config", "color.ui", "always")
		rc.git("config", "color.grep", "always")
		rc.write("a.sh", fmt.Sprintf("# %s.LINT.IfChange()\n", demoSkill))
		assertCheckerProblem(t, rc.runChecker(), "a.sh:1: IfChange(<塊の名前>) には名前を付けます")
	})

	t.Run("binary_attribute_files_are_still_read", func(t *testing.T) {
		t.Parallel()
		rc := newRepoCase(t)
		rc.write(".gitattributes", "*.lock -diff\n")
		rc.write("deps.lock", makeBlock("#", "deps", "a.sh:deps", "", ""))
		rc.write("a.sh", makeBlock("#", "deps", "deps.lock:deps", "", ""))
		rc.commitAll("lock")
		assertCheckerOK(t, rc.runChecker())
	})

	t.Run("a_name_inside_another_name_is_not_counted", func(t *testing.T) {
		t.Parallel()
		rc := newRepoCase(t)
		loose := filepath.Join(rc.tmp, "loose", "scripts")
		copyTree(t, rc.scriptsDir, loose)
		rc.write("a.sh", "# err.LINT.IfChange(x)\n# api-rr.LINT.IfChange(y)\nmsg='err.LINT.ThenChange'\n")
		proc := rc.runToolIn(loose, "check_ifchange", rc.repo, nil, "--name", "rr")
		assertCheckerOK(t, proc)
		if !strings.Contains(proc.combined(), "印のあるファイル 0") {
			t.Fatalf("expected 0 marked files:\n%s", proc.combined())
		}
	})

	t.Run("markers_right_after_the_comment_opener_are_counted", func(t *testing.T) {
		t.Parallel()
		rc := newRepoCase(t)
		rc.write("a.md", fmt.Sprintf("<!--%s.LINT.IfChange(a)-->\nx\n<!--%s.LINT.ThenChange(b.sql:b)-->\n", demoSkill, demoSkill))
		rc.write("b.sql", fmt.Sprintf("--%s.LINT.IfChange(b)\nx\n--%s.LINT.ThenChange(a.md:a)\n", demoSkill, demoSkill))
		assertCheckerOK(t, rc.runChecker())
		rc.write("c.md", fmt.Sprintf("<!--%s.LINT.IfChange(c)-->\nx\n<!--%s.LINT.ThenChange(nowhere.md:c)-->\n", demoSkill, demoSkill))
		assertCheckerProblem(t, rc.runChecker(), "c.md:3: ThenChange の相手 nowhere.md がありません")
	})

	t.Run("untracked_new_files_are_read", func(t *testing.T) {
		t.Parallel()
		rc := newRepoCase(t)
		rc.write("a.sh", makeBlock("#", "a", "new/b.sh:b", "", ""))
		rc.write("new/b.sh", makeBlock("#", "b", "a.sh:a", "", ""))
		assertCheckerOK(t, rc.runChecker())
		rc.write(".gitignore", "ignored/\n")
		rc.write("ignored/c.sh", makeBlock("#", "c", "nowhere.sh:c", "", ""))
		assertCheckerOK(t, rc.runChecker())
	})

	t.Run("name_comes_from_the_skill_directory_or_option", func(t *testing.T) {
		t.Parallel()
		rc := newRepoCase(t)
		loose := filepath.Join(rc.tmp, "loose", "scripts")
		copyTree(t, rc.scriptsDir, loose)
		proc := rc.runToolIn(loose, "check_ifchange", rc.repo, nil)
		if proc.code != 2 || !strings.Contains(proc.combined(), "印の頭の名前が決まりません") {
			t.Fatalf("expected code 2 missing name, got code=%d:\n%s", proc.code, proc.combined())
		}
		rc.write("a.sh", "# short.LINT.IfChange(a)\nx\n# short.LINT.ThenChange(a.sh:b)\n")
		proc = rc.runToolIn(loose, "check_ifchange", rc.repo, nil, "--name", "short")
		assertCheckerProblem(t, proc, "a.sh:3: ThenChange の相手 a.sh に IfChange(b) がありません")
		proc = rc.runToolIn(loose, "check_ifchange", rc.repo, nil, "--name", "bad name")
		if proc.code != 2 {
			t.Fatalf("expected code 2 for invalid name, got %d", proc.code)
		}
	})

	t.Run("outside_a_repo_is_an_error", func(t *testing.T) {
		t.Parallel()
		rc := newRepoCase(t)
		proc := rc.runToolIn(rc.scriptsDir, "check_ifchange", rc.tmp, nil)
		if proc.code != 2 {
			t.Fatalf("expected code 2 outside repo, got %d:\n%s", proc.code, proc.combined())
		}
	})
}

func setupDiffRepo(t *testing.T) *repoCase {
	t.Helper()
	rc := newRepoCase(t)
	rc.write("src/kind.rs", "fn a() {}\n"+makeBlock("//", "kind", "scripts/read.sh:kind", "A,\nB,", "")+"fn z() {}\n")
	rc.write("scripts/read.sh", "set -e\n"+makeBlock("#", "kind", "src/kind.rs:kind", "KINDS='A B'", ""))
	rc.commitAll("base")
	rc.git("switch", "-q", "-c", "topic")
	return rc
}

func TestCheckIfChangeDiff(t *testing.T) {
	t.Parallel()

	t.Run("one_side_only_fails", func(t *testing.T) {
		t.Parallel()
		rc := setupDiffRepo(t)
		rc.edit("src/kind.rs", "B,", "B,\nC,")
		rc.commitAll("add C")
		assertCheckerProblem(t, rc.runChecker("--base", "main"),
			"src/kind.rs:2: IfChange(kind) の中を変えたのに、ThenChange の相手 scripts/read.sh の IfChange(kind) を変えていません")
	})

	t.Run("both_sides_pass", func(t *testing.T) {
		t.Parallel()
		rc := setupDiffRepo(t)
		rc.edit("src/kind.rs", "B,", "B,\nC,")
		rc.edit("scripts/read.sh", "'A B'", "'A B C'")
		rc.commitAll("add C")
		assertCheckerOK(t, rc.runChecker("--base", "main"))
	})

	t.Run("lines_outside_blocks_do_not_count", func(t *testing.T) {
		t.Parallel()
		rc := setupDiffRepo(t)
		rc.edit("src/kind.rs", "fn z() {}", "fn z() { 1 }")
		rc.edit("scripts/read.sh", "set -e", "set -eu")
		rc.commitAll("outside")
		assertCheckerOK(t, rc.runChecker("--base", "main"))
	})

	t.Run("no_ifttt_at_the_head_of_a_line_skips", func(t *testing.T) {
		t.Parallel()
		rc := setupDiffRepo(t)
		rc.edit("src/kind.rs", "B,", "B,\nC,")
		rc.commitAll("add C\n\nNO_IFTTT=read.sh は C を読まなくてよい")
		proc := rc.runChecker("--base", "main")
		assertCheckerOK(t, proc)
		if !strings.Contains(proc.combined(), "NO_IFTTT で片方だけの変更の検査を飛ばす: read.sh は C を読まなくてよい") ||
			!strings.Contains(proc.combined(), "(飛ばした) src/kind.rs:2") {
			t.Fatalf("unexpected NO_IFTTT output:\n%s", proc.combined())
		}
	})

	t.Run("no_ifttt_in_the_middle_of_a_line_does_not_skip", func(t *testing.T) {
		t.Parallel()
		rc := setupDiffRepo(t)
		rc.edit("src/kind.rs", "B,", "B,\nC,")
		rc.commitAll("add C (逃がすなら NO_IFTTT=<わけ> と書く)")
		assertCheckerProblem(t, rc.runChecker("--base", "main"), "src/kind.rs:2: IfChange(kind) の中を変えたのに")
	})

	t.Run("marker_only_changes_pass", func(t *testing.T) {
		t.Parallel()
		rc := setupDiffRepo(t)
		rc.write("docs/kinds.md", makeBlock("<!--", "kind", "src/kind.rs:kind", "| A | B |", "-->"))
		rc.edit("src/kind.rs", "ThenChange(scripts/read.sh:kind)", "ThenChange(scripts/read.sh:kind, docs/kinds.md:kind)")
		rc.commitAll("add docs to the pair")
		assertCheckerOK(t, rc.runChecker("--base", "main"))
	})

	t.Run("new_block_pointing_at_an_untouched_block_fails", func(t *testing.T) {
		t.Parallel()
		rc := setupDiffRepo(t)
		rc.write("web/app.js", makeBlock("//", "kind", "src/kind.rs:kind", "const KINDS = ['A', 'B'];", ""))
		rc.commitAll("new reader")
		assertCheckerProblem(t, rc.runChecker("--base", "main"),
			"web/app.js:1: IfChange(kind) の中を変えたのに、ThenChange の相手 src/kind.rs の IfChange(kind) を変えていません")
	})

	t.Run("deleting_a_block_and_the_partner_markers_passes", func(t *testing.T) {
		t.Parallel()
		rc := setupDiffRepo(t)
		rc.write("scripts/read.sh", "set -e\n")
		rc.write("src/kind.rs", "fn a() {}\nA,\nB,\nfn z() {}\n")
		rc.commitAll("drop the reader and the pair")
		assertCheckerOK(t, rc.runChecker("--base", "main"))
	})

	t.Run("deleting_a_block_alone_fails", func(t *testing.T) {
		t.Parallel()
		rc := setupDiffRepo(t)
		rc.write("scripts/read.sh", "set -e\n")
		rc.commitAll("drop the reader")
		assertCheckerProblem(t, rc.runChecker("--base", "main"),
			"src/kind.rs:5: ThenChange の相手 scripts/read.sh に IfChange(kind) がありません",
			"scripts/read.sh:2 (消した塊): IfChange(kind) の中を変えたのに、ThenChange の相手 src/kind.rs の IfChange(kind)",
		)
	})

	t.Run("moving_a_block_inside_the_file_passes", func(t *testing.T) {
		t.Parallel()
		rc := setupDiffRepo(t)
		rc.write("src/kind.rs", "fn a() {}\nfn z() {}\n"+makeBlock("//", "kind", "scripts/read.sh:kind", "A,\nB,", ""))
		rc.commitAll("move the block down")
		assertCheckerOK(t, rc.runChecker("--base", "main"))
	})

	t.Run("moving_a_marker_line_to_widen_or_narrow_passes", func(t *testing.T) {
		t.Parallel()
		rc := setupDiffRepo(t)
		rc.write("src/kind.rs",
			fmt.Sprintf("fn a() {}\n// %s.LINT.IfChange(kind)\nA,\nB,\nfn z() {}\n// %s.LINT.ThenChange(scripts/read.sh:kind)\n", demoSkill, demoSkill))
		rc.commitAll("widen")
		assertCheckerOK(t, rc.runChecker("--base", "main"))

		rc.write("src/kind.rs",
			fmt.Sprintf("fn a() {}\nA,\n// %s.LINT.IfChange(kind)\nB,\nfn z() {}\n// %s.LINT.ThenChange(scripts/read.sh:kind)\n", demoSkill, demoSkill))
		rc.commitAll("narrow")
		assertCheckerOK(t, rc.runChecker("--base", "main"))

		rc.edit("src/kind.rs", "fn z() {}", "fn z() { 1 }")
		rc.commitAll("edit inside")
		assertCheckerProblem(t, rc.runChecker("--base", "main"), "src/kind.rs:3: IfChange(kind) の中を変えたのに")
	})

	t.Run("diff_settings_do_not_matter", func(t *testing.T) {
		t.Parallel()
		rc := setupDiffRepo(t)
		rc.git("config", "diff.interHunkContext", "10")
		rc.git("config", "diff.noprefix", "true")
		rc.edit("src/kind.rs", "fn a() {}", "fn a() { 0 }")
		rc.edit("src/kind.rs", "ThenChange(scripts/read.sh:kind)", "ThenChange( scripts/read.sh:kind )")
		rc.commitAll("outside and marker only")
		assertCheckerOK(t, rc.runChecker("--base", "main"))
		rc.edit("src/kind.rs", "B,", "B,\nC,")
		rc.commitAll("one side")
		assertCheckerProblem(t, rc.runChecker("--base", "main"), "src/kind.rs:2: IfChange(kind) の中を変えたのに")
	})

	t.Run("form_feed_lines_keep_line_numbers", func(t *testing.T) {
		t.Parallel()
		rc := setupDiffRepo(t)
		rc.write("scripts/read.sh", "set -e\n\f\n"+makeBlock("#", "kind", "src/kind.rs:kind", "KINDS='A B'", ""))
		rc.commitAll("form feed")
		rc.git("switch", "-q", "-c", "topic2")
		rc.edit("scripts/read.sh", "'A B'", "'A B C'")
		rc.commitAll("one side")
		assertCheckerProblem(t, rc.runChecker("--base", "topic"), "scripts/read.sh:3: IfChange(kind) の中を変えたのに")
	})

	t.Run("empty_base_is_an_error", func(t *testing.T) {
		t.Parallel()
		rc := setupDiffRepo(t)
		proc := rc.runChecker("--base", "")
		if proc.code != 2 || !strings.Contains(proc.combined(), "--base が空です") {
			t.Fatalf("expected code 2 empty base, got %d:\n%s", proc.code, proc.combined())
		}
	})

	t.Run("moving_a_file_and_fixing_the_partner_passes", func(t *testing.T) {
		t.Parallel()
		rc := setupDiffRepo(t)
		if err := os.MkdirAll(filepath.Join(rc.repo, "tools"), 0o755); err != nil {
			t.Fatal(err)
		}
		rc.git("mv", "scripts/read.sh", "tools/read.sh")
		rc.edit("src/kind.rs", "ThenChange(scripts/read.sh:kind)", "ThenChange(tools/read.sh:kind)")
		rc.commitAll("move")
		assertCheckerOK(t, rc.runChecker("--base", "main"))
	})

	t.Run("unknown_base_is_an_error", func(t *testing.T) {
		t.Parallel()
		rc := setupDiffRepo(t)
		proc := rc.runChecker("--base", "no-such-branch")
		if proc.code != 2 || !strings.Contains(proc.combined(), "merge-base") {
			t.Fatalf("expected code 2 merge-base, got %d:\n%s", proc.code, proc.combined())
		}
	})

	t.Run("base_that_moved_on_uses_the_merge_base", func(t *testing.T) {
		t.Parallel()
		rc := setupDiffRepo(t)
		rc.edit("scripts/read.sh", "'A B'", "'A B C'")
		rc.edit("src/kind.rs", "B,", "B,\nC,")
		rc.commitAll("add C on topic")
		rc.git("switch", "-q", "main")
		rc.write("other.txt", "main moved\n")
		rc.commitAll("main moves on")
		rc.git("switch", "-q", "topic")
		assertCheckerOK(t, rc.runChecker("--base", "main"))
	})
}
