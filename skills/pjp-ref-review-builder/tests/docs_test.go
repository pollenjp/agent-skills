// skill の文書 (SKILL.md・references/) が、雛形 (assets/review-skill/) と字で合っているかを確かめる。
//
// 雛形でないディレクトリ (SKILL.md.tmpl の無い、repo に写した skill。Name・CommentStyles を直してよい) を
// tests/run.sh に渡したときは、どの試験も飛ばす。
package refreview_test

import (
	"encoding/json"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"testing"
)

func requireTemplate(t *testing.T) (string, string) {
	t.Helper()
	skel := skeletonDir(t)
	tmpl := filepath.Join(skel, "SKILL.md.tmpl")
	if info, err := os.Stat(tmpl); err != nil || info.IsDir() {
		t.Skip("雛形でないディレクトリ (SKILL.md.tmpl が無い)")
	}
	return filepath.Dir(testsDir(t)), skel
}

func readUTF8(t *testing.T, p string) string {
	t.Helper()
	raw, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

func parseGoTopValue(t *testing.T, goFile, identName string) ast.Expr {
	t.Helper()
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, goFile, nil, 0)
	if err != nil {
		t.Fatalf("parse %s: %v", goFile, err)
	}
	for _, decl := range file.Decls {
		gen, ok := decl.(*ast.GenDecl)
		if !ok || (gen.Tok != token.CONST && gen.Tok != token.VAR) {
			continue
		}
		for _, spec := range gen.Specs {
			vs, ok := spec.(*ast.ValueSpec)
			if !ok {
				continue
			}
			for i, name := range vs.Names {
				if name.Name == identName && i < len(vs.Values) {
					return vs.Values[i]
				}
			}
		}
	}
	t.Fatalf("%s に %s がありません", goFile, identName)
	return nil
}

func stringLitValue(t *testing.T, expr ast.Expr) string {
	t.Helper()
	bl, ok := expr.(*ast.BasicLit)
	if !ok || bl.Kind != token.STRING {
		t.Fatalf("expected string literal, got %T", expr)
	}
	val, err := strconv.Unquote(bl.Value)
	if err != nil {
		t.Fatal(err)
	}
	return val
}

func extractStringConst(t *testing.T, goFile, name string) string {
	t.Helper()
	return stringLitValue(t, parseGoTopValue(t, goFile, name))
}

func extractStringSlice(t *testing.T, goFile, name string) []string {
	t.Helper()
	comp, ok := parseGoTopValue(t, goFile, name).(*ast.CompositeLit)
	if !ok {
		t.Fatalf("%s is not a composite literal", name)
	}
	var out []string
	for _, elt := range comp.Elts {
		out = append(out, stringLitValue(t, elt))
	}
	return out
}

func extractMapKeys(t *testing.T, goFile, name string) []string {
	t.Helper()
	comp, ok := parseGoTopValue(t, goFile, name).(*ast.CompositeLit)
	if !ok {
		t.Fatalf("%s is not a composite literal", name)
	}
	var keys []string
	for _, elt := range comp.Elts {
		kv, ok := elt.(*ast.KeyValueExpr)
		if !ok {
			t.Fatalf("expected key-value element in %s", name)
		}
		keys = append(keys, stringLitValue(t, kv.Key))
	}
	return keys
}

func extractStringPairs(t *testing.T, goFile, name string) [][2]string {
	t.Helper()
	comp, ok := parseGoTopValue(t, goFile, name).(*ast.CompositeLit)
	if !ok {
		t.Fatalf("%s is not a composite literal", name)
	}
	var pairs [][2]string
	for _, elt := range comp.Elts {
		inner, ok := elt.(*ast.CompositeLit)
		if !ok || len(inner.Elts) != 2 {
			t.Fatalf("expected 2-element composite literal in %s", name)
		}
		pairs = append(pairs, [2]string{
			stringLitValue(t, inner.Elts[0]),
			stringLitValue(t, inner.Elts[1]),
		})
	}
	return pairs
}

func backquotedList(t *testing.T, doc, mustHave string) []string {
	t.Helper()
	listRe := regexp.MustCompile("`[^`\n]+`(?:・\\s*`[^`\n]+`)+")
	itemRe := regexp.MustCompile("`([^`\n]+)`")
	for _, m := range listRe.FindAllString(doc, -1) {
		sub := itemRe.FindAllStringSubmatch(m, -1)
		items := make([]string, len(sub))
		has := false
		for i, s := range sub {
			items[i] = s[1]
			if s[1] == mustHave {
				has = true
			}
		}
		if has {
			return items
		}
	}
	t.Fatalf("`%s` を含む `…`・`…` の並びがありません", mustHave)
	return nil
}

func TestDocsSkillMdAndTemplate(t *testing.T) {
	t.Parallel()
	builderDir, skel := requireTemplate(t)
	tmplPath := filepath.Join(skel, "SKILL.md.tmpl")
	skillMdPath := filepath.Join(builderDir, "SKILL.md")

	t.Run("placeholders_match_the_table", func(t *testing.T) {
		inTmpl := make(map[string]bool)
		for _, m := range regexp.MustCompile(`\{\{([A-Z_]+)\}\}`).FindAllStringSubmatch(readUTF8(t, tmplPath), -1) {
			inTmpl[m[1]] = true
		}
		inTable := make(map[string]bool)
		for _, m := range regexp.MustCompile(`(?m)^\| `+"`"+`\{\{([A-Z_]+)\}\}`+"`"+` \|`).FindAllStringSubmatch(readUTF8(t, skillMdPath), -1) {
			inTable[m[1]] = true
		}
		if len(inTmpl) == 0 || !reflect.DeepEqual(inTmpl, inTable) {
			t.Fatalf("template placeholders %v != table placeholders %v", inTmpl, inTable)
		}
	})

	t.Run("steps_match_the_template", func(t *testing.T) {
		m := regexp.MustCompile(`手順の (\d+) つの段 \(([^)]*)\)`).FindStringSubmatch(readUTF8(t, skillMdPath))
		if m == nil {
			t.Fatal("SKILL.md に「手順の N つの段 (… → …)」がありません")
		}
		count, _ := strconv.Atoi(m[1])
		named := strings.Split(m[2], "→")
		stepMatches := regexp.MustCompile(`(?m)^(\d+)\. \*\*`).FindAllStringSubmatch(readUTF8(t, tmplPath), -1)
		for i, sm := range stepMatches {
			n, _ := strconv.Atoi(sm[1])
			if n != i+1 {
				t.Fatalf("SKILL.md.tmpl step numbering broken at %d (got %d)", i+1, n)
			}
		}
		if count != len(stepMatches) || len(named) != len(stepMatches) {
			t.Fatalf("SKILL.md says %d (%d named), template has %d", count, len(named), len(stepMatches))
		}
	})

	t.Run("mark_dir_matches_the_gate", func(t *testing.T) {
		markDir := extractStringConst(t, filepath.Join(skel, "scripts", "cmd", "pr_gate", "main.go"), "MarkDir")
		needle := fmt.Sprintf("`%s/{{SKILL}}/`", markDir)
		if !strings.Contains(readUTF8(t, tmplPath), needle) {
			t.Fatalf("SKILL.md.tmpl missing %s", needle)
		}
	})
}

func TestDocsScriptsAndReferences(t *testing.T) {
	t.Parallel()
	builderDir, skel := requireTemplate(t)
	gateFile := filepath.Join(skel, "scripts", "cmd", "pr_gate", "main.go")
	checkerFile := filepath.Join(skel, "scripts", "cmd", "check_ifchange", "main.go")
	hookDoc := readUTF8(t, filepath.Join(builderDir, "references", "hook.md"))

	t.Run("wrappers_match_the_gate", func(t *testing.T) {
		documented := backquotedList(t, hookDoc, "sudo")
		codeKeys := extractMapKeys(t, gateFile, "WrapperOptions")
		sort.Strings(documented)
		sort.Strings(codeKeys)
		if !reflect.DeepEqual(documented, codeKeys) {
			t.Fatalf("documented wrappers %v != WrapperOptions %v", documented, codeKeys)
		}
	})

	t.Run("not_gated_flags_match_the_gate", func(t *testing.T) {
		documented := backquotedList(t, hookDoc, "--dry-run")
		codeFlags := extractStringSlice(t, gateFile, "NotGatedFlags")
		sort.Strings(documented)
		sort.Strings(codeFlags)
		if !reflect.DeepEqual(documented, codeFlags) {
			t.Fatalf("documented flags %v != NotGatedFlags %v", documented, codeFlags)
		}
	})

	t.Run("comment_styles_match_the_checker", func(t *testing.T) {
		styles := extractStringPairs(t, checkerFile, "CommentStyles")
		var want []string
		for _, pair := range styles {
			if pair[1] != "" {
				want = append(want, pair[0]+" … "+pair[1])
			} else {
				want = append(want, pair[0])
			}
		}
		sort.Strings(want)
		for _, docPath := range []string{
			filepath.Join(builderDir, "references", "ifchange.md"),
			filepath.Join(builderDir, "SKILL.md"),
		} {
			got := backquotedList(t, readUTF8(t, docPath), "//")
			sort.Strings(got)
			if !reflect.DeepEqual(got, want) {
				t.Fatalf("%s styles %v != CommentStyles %v", filepath.Base(docPath), got, want)
			}
		}
	})
}

func TestDocsHookCommands(t *testing.T) {
	t.Parallel()
	builderDir, _ := requireTemplate(t)
	rc := newRepoCase(t)
	doc := readUTF8(t, filepath.Join(builderDir, "references", "hook.md"))
	relPath := ".claude/skills/" + demoSkill + "/scripts"

	for _, tc := range []struct {
		agent     string
		shownPath string
	}{
		{"claude", relPath},
		{"codex", relPath},
		{"agy", "../" + relPath},
	} {
		proc := rc.runGate("hook-config", "--agent", tc.agent)
		if proc.code != 0 {
			t.Fatalf("hook-config %s failed:\n%s", tc.agent, proc.combined())
		}
		var data map[string]any
		if err := json.Unmarshal([]byte(proc.stdout), &data); err != nil {
			t.Fatal(err)
		}
		topKey := "hooks"
		if tc.agent == "agy" {
			topKey = demoSkill
		}
		entry := data[topKey].(map[string]any)["PreToolUse"].([]any)[0].(map[string]any)
		matcher := entry["matcher"].(string)
		hook := entry["hooks"].([]any)[0].(map[string]any)
		command := hook["command"].(string)
		timeout := int(hook["timeout"].(float64))

		if !strings.Contains(command, tc.shownPath) {
			t.Fatalf("agent=%s command %q missing %q", tc.agent, command, tc.shownPath)
		}
		templated := strings.ReplaceAll(command, tc.shownPath, "<path>")
		if !strings.Contains(doc, templated) {
			t.Fatalf("hook.md missing templated command for %s:\n%s", tc.agent, templated)
		}
		if !strings.Contains(doc, fmt.Sprintf("matcher `%s`", matcher)) {
			t.Fatalf("hook.md missing matcher `%s`", matcher)
		}
		if !strings.Contains(doc, fmt.Sprintf("timeout は %d 秒", timeout)) {
			t.Fatalf("hook.md missing timeout %d", timeout)
		}
	}
}
