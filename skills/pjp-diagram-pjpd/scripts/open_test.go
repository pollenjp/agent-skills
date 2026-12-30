// cmd/open の E2E テストと SKILL.md / references/json-format.md / platform_windows.go の契約テスト。
package scripts_test

import (
	"bytes"
	"compress/gzip"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"regexp"
	"runtime"
	"strings"
	"testing"
	"time"
)

const baseEditorURL = "https://pollenjp.github.io/pjpd/"

var expectedEditor = map[string]any{
	"name":    "pJPD",
	"url":     "https://github.com/pollenjp/pjpd",
	"license": "MIT",
}

const expectedEditorCompact = `{"name": "pJPD", "url": "https://github.com/pollenjp/pjpd", "license": "MIT"}`

func scriptsDir(t *testing.T) string {
	t.Helper()
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("runtime.Caller failed")
	}
	dir, err := filepath.EvalSymlinks(filepath.Dir(file))
	if err != nil {
		t.Fatal(err)
	}
	return dir
}

func buildOpenBin(t *testing.T) string {
	t.Helper()
	exeName := "open-test-bin"
	if runtime.GOOS == "windows" {
		exeName += ".exe"
	}
	bin := filepath.Join(t.TempDir(), exeName)
	cmd := exec.Command("go", "-C", scriptsDir(t), "build", "-o", bin, "./cmd/open")
	cmd.Env = append(os.Environ(), "CGO_ENABLED=0")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("build ./cmd/open: %v\n%s", err, string(out))
	}
	return bin
}

func cleanEnv(overrides map[string]string) []string {
	blocked := map[string]bool{
		"DISPLAY":                true,
		"WAYLAND_DISPLAY":        true,
		"WSL_DISTRO_NAME":        true,
		"PJPD_OPENER":            true,
		"PJP_ARCH_EDITOR_OPENER": true,
	}
	var out []string
	for _, kv := range os.Environ() {
		k, _, _ := strings.Cut(kv, "=")
		if blocked[k] {
			continue
		}
		if _, over := overrides[k]; over {
			continue
		}
		out = append(out, kv)
	}
	for k, v := range overrides {
		out = append(out, k+"="+v)
	}
	return out
}

type cmdResult struct {
	code   int
	stdout string
	stderr string
}

func runOpenBin(t *testing.T, bin, cwd string, env map[string]string, args ...string) cmdResult {
	t.Helper()
	cmd := exec.Command(bin, args...)
	cmd.Dir = cwd
	cmd.Env = cleanEnv(env)
	var outBuf, errBuf bytes.Buffer
	cmd.Stdout = &outBuf
	cmd.Stderr = &errBuf
	err := cmd.Run()
	code := 0
	if err != nil {
		var exitErr *exec.ExitError
		if errors.As(err, &exitErr) {
			code = exitErr.ExitCode()
		} else {
			t.Fatalf("exec open: %v", err)
		}
	}
	return cmdResult{code: code, stdout: outBuf.String(), stderr: errBuf.String()}
}

func decodePayload(t *testing.T, rawURL string) []byte {
	t.Helper()
	u, err := url.Parse(strings.TrimSpace(rawURL))
	if err != nil {
		t.Fatalf("invalid url %q: %v", rawURL, err)
	}
	if !strings.HasPrefix(u.Fragment, "load=") {
		t.Fatalf("fragment does not start with load=: %q", rawURL)
	}
	payload, _, _ := strings.Cut(u.Fragment[len("load="):], "&")
	compressed, err := base64.RawURLEncoding.DecodeString(payload)
	if err != nil {
		t.Fatalf("base64url decode: %v", err)
	}
	zr, err := gzip.NewReader(bytes.NewReader(compressed))
	if err != nil {
		t.Fatalf("gzip reader: %v", err)
	}
	defer func() { _ = zr.Close() }()
	raw, err := io.ReadAll(zr)
	if err != nil {
		t.Fatalf("gzip read: %v", err)
	}
	return raw
}

func sampleDiagram(t *testing.T) []byte {
	t.Helper()
	doc := map[string]any{
		"editor": expectedEditor,
		"id":     "e2e-open",
		"title":  "テストの図",
		"nodes": []map[string]any{
			{"id": "n0", "label": "入口", "kind": "entry"},
			{"id": "n1", "label": "処理", "kind": "service"},
		},
		"edges": []map[string]any{
			{"id": "e0", "from": "n0", "to": "n1"},
		},
		"steps": []map[string]any{
			{"id": "s1", "title": "最初", "edges": []string{"e0"}},
		},
	}
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	if err := enc.Encode(doc); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestOpenCLIEndToEnd(t *testing.T) {
	t.Parallel()
	bin := buildOpenBin(t)

	tmp := t.TempDir()
	jsonPath := filepath.Join(tmp, "日本 語", "diagram.pjpd.json")
	if err := os.MkdirAll(filepath.Dir(jsonPath), 0o755); err != nil {
		t.Fatal(err)
	}
	wantBytes := sampleDiagram(t)
	if err := os.WriteFile(jsonPath, wantBytes, 0o600); err != nil {
		t.Fatal(err)
	}

	r := runOpenBin(t, bin, "", nil, "--print", "--step", "1", jsonPath)
	if r.code != 0 {
		t.Fatalf("code=%d stderr=%s", r.code, r.stderr)
	}
	gotURL := strings.TrimSpace(r.stdout)
	if !strings.HasPrefix(gotURL, baseEditorURL+"?lang=ja#load=") || !strings.HasSuffix(gotURL, "&step=1") {
		t.Fatalf("unexpected url: %s", gotURL)
	}
	if !bytes.Equal(decodePayload(t, gotURL), wantBytes) {
		t.Fatal("decoded payload mismatch")
	}

	rBadStep := runOpenBin(t, bin, "", nil, "--print", "--step", "2", jsonPath)
	if rBadStep.code != 2 || !strings.Contains(rBadStep.stderr, "0 (全体) から 1 (手順の数) まで") {
		t.Fatalf("expected exit 2 for out-of-range step: %+v", rBadStep)
	}

	rNone := runOpenBin(t, bin, "", map[string]string{"PJPD_OPENER": "none"}, jsonPath)
	lines := strings.Split(strings.TrimSpace(strings.ReplaceAll(rNone.stdout, "\r\n", "\n")), "\n")
	if rNone.code != 0 || len(lines) < 2 || !bytes.Equal(decodePayload(t, lines[1]), wantBytes) {
		t.Fatalf("PJPD_OPENER=none failed: %+v", rNone)
	}
}

func TestOpenCLIUnixFakeOpeners(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Unix の偽 xdg-open / xclip / open / pbcopy 試験は Unix 系で流す")
	}
	t.Parallel()
	bin := buildOpenBin(t)

	tmp := t.TempDir()
	jsonPath := filepath.Join(tmp, "日本 語", "diagram.pjpd.json")
	if err := os.MkdirAll(filepath.Dir(jsonPath), 0o755); err != nil {
		t.Fatal(err)
	}
	wantBytes := sampleDiagram(t)
	if err := os.WriteFile(jsonPath, wantBytes, 0o600); err != nil {
		t.Fatal(err)
	}
	resolved, err := filepath.EvalSymlinks(jsonPath)
	if err != nil {
		t.Fatal(err)
	}

	binDir := filepath.Join(tmp, "bin")
	logDir := filepath.Join(tmp, "log")
	if err := os.MkdirAll(binDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(logDir, 0o755); err != nil {
		t.Fatal(err)
	}
	writeStub := func(name, body string) {
		if err := os.WriteFile(filepath.Join(binDir, name), []byte("#!/bin/sh\n"+body+"\n"), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	writeStub("xdg-open", fmt.Sprintf("printf '%%s' \"$1\" > %q\nmv %q %q", filepath.Join(logDir, "xdg-open.tmp"), filepath.Join(logDir, "xdg-open.tmp"), filepath.Join(logDir, "xdg-open")))
	writeStub("xclip", fmt.Sprintf("cat > %q", filepath.Join(logDir, "xclip")))
	writeStub("open", fmt.Sprintf("printf '%%s' \"$1\" > %q", filepath.Join(logDir, "open")))
	writeStub("pbcopy", fmt.Sprintf("cat > %q", filepath.Join(logDir, "pbcopy")))

	waitFor := func(p string) string {
		for range 100 {
			if data, err := os.ReadFile(p); err == nil {
				return string(data)
			}
			time.Sleep(50 * time.Millisecond)
		}
		t.Fatalf("timed out waiting for %s", p)
		return ""
	}

	pathWithFake := binDir + string(os.PathListSeparator) + os.Getenv("PATH")
	rXdg := runOpenBin(t, bin, "", map[string]string{"PATH": pathWithFake, "DISPLAY": ":99", "PJPD_OPENER": "xdg"}, jsonPath)
	if rXdg.code != 0 || !strings.Contains(rXdg.stdout, "開き方: #load=") {
		t.Fatalf("xdg load failed: %+v", rXdg)
	}
	if !bytes.Equal(decodePayload(t, waitFor(filepath.Join(logDir, "xdg-open"))), wantBytes) {
		t.Fatal("xdg payload mismatch")
	}

	_ = os.Remove(filepath.Join(logDir, "xdg-open"))
	rXdgFile := runOpenBin(t, bin, "", map[string]string{"PATH": pathWithFake, "DISPLAY": ":99", "PJPD_OPENER": "xdg"}, "--max-url", "10", jsonPath)
	if rXdgFile.code != 0 || !strings.Contains(rXdgFile.stdout, "クリップボードにも入れた") || !strings.Contains(rXdgFile.stdout, "Ctrl+L (場所の欄に移る) → Ctrl+V → Enter") {
		t.Fatalf("xdg file failed: %+v", rXdgFile)
	}
	if !strings.Contains(waitFor(filepath.Join(logDir, "xdg-open")), "#file=") {
		t.Fatal("expected #file= in xdg-open")
	}
	if gotClip, _ := os.ReadFile(filepath.Join(logDir, "xclip")); string(gotClip) != resolved {
		t.Fatalf("xclip got %q, want %q", string(gotClip), resolved)
	}

	rMac := runOpenBin(t, bin, "", map[string]string{"PATH": pathWithFake, "PJPD_OPENER": "mac"}, "--max-url", "10", jsonPath)
	if rMac.code != 0 || !strings.Contains(rMac.stdout, "Cmd+Shift+G (場所の欄に移る) → Cmd+V → Enter") {
		t.Fatalf("mac file failed: %+v", rMac)
	}
	if gotClip, _ := os.ReadFile(filepath.Join(logDir, "pbcopy")); string(gotClip) != resolved {
		t.Fatalf("pbcopy got %q, want %q", string(gotClip), resolved)
	}
}

func TestEditorDocsAndWindowsPlatformContract(t *testing.T) {
	t.Parallel()
	sDir := scriptsDir(t)
	skillDir := filepath.Dir(sDir)

	// Windows 実装は UserChoice レジストリ直読みではなく shlwapi.dll の AssocQueryStringW を使うこと
	winSrc, err := os.ReadFile(filepath.Join(sDir, "internal", "open", "platform_windows.go"))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(winSrc), "UserChoice") {
		t.Fatal("platform_windows.go must not read UserChoice registry directly; use AssocQueryStringW")
	}
	if !strings.Contains(string(winSrc), "AssocQueryStringW") || !strings.Contains(string(winSrc), "shlwapi.dll") {
		t.Fatal("platform_windows.go must query default browser via AssocQueryStringW in shlwapi.dll")
	}

	// SKILL.md and references/json-format.md carry the exact editor header
	skillMD, err := os.ReadFile(filepath.Join(skillDir, "SKILL.md"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(skillMD), expectedEditorCompact) {
		t.Fatalf("SKILL.md missing %s", expectedEditorCompact)
	}

	jsonFmtRaw, err := os.ReadFile(filepath.Join(skillDir, "references", "json-format.md"))
	if err != nil {
		t.Fatal(err)
	}
	blockRe := regexp.MustCompile("(?s)```json\n(.*?)```")
	matches := blockRe.FindAllStringSubmatch(string(jsonFmtRaw), -1)
	wholeCount := 0
	snippetCount := 0
	for _, m := range matches {
		body := m[1]
		trimmed := strings.TrimLeft(body, " \t\r\n")
		if strings.HasPrefix(trimmed, "{") && strings.Contains(body, `"nodes": [`) {
			wholeCount++
			dec := json.NewDecoder(strings.NewReader(trimmed))
			if tok, err := dec.Token(); err != nil || tok != json.Delim('{') {
				t.Fatalf("invalid json block: %v", err)
			}
			firstKey, err := dec.Token()
			if err != nil || firstKey != "editor" {
				t.Fatalf("first key of whole diagram JSON example must be editor, got %v", firstKey)
			}
			var doc map[string]any
			if err := json.Unmarshal([]byte(body), &doc); err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(doc["editor"], expectedEditor) {
				t.Fatalf("editor mismatch: %v", doc["editor"])
			}
		} else if strings.HasPrefix(trimmed, `"editor"`) {
			snippetCount++
			var doc map[string]any
			if err := json.Unmarshal([]byte("{"+body+"}"), &doc); err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(doc["editor"], expectedEditor) {
				t.Fatalf("editor snippet mismatch: %v", doc["editor"])
			}
		}
	}
	if wholeCount == 0 || snippetCount != 1 {
		t.Fatalf("expected whole examples > 0 and 1 editor snippet, got whole=%d snippet=%d", wholeCount, snippetCount)
	}

	// SKILL.md と references/*.md に旧 .sh / .ps1 の呼び出し案内が残っておらず、go tool build / export を案内していること
	refEntries, err := os.ReadDir(filepath.Join(skillDir, "references"))
	if err != nil {
		t.Fatal(err)
	}
	docPaths := []string{filepath.Join(skillDir, "SKILL.md")}
	for _, entry := range refEntries {
		if !entry.IsDir() && strings.HasSuffix(entry.Name(), ".md") {
			docPaths = append(docPaths, filepath.Join(skillDir, "references", entry.Name()))
		}
	}
	forbiddenTokens := []string{
		"build.sh",
		"build.ps1",
		"export.sh",
		"export.ps1",
		"open.sh",
		"open.ps1",
		"${OSS_DIR}/scripts/",
		`$OssDir\scripts\`,
	}
	for _, docPath := range docPaths {
		raw, rErr := os.ReadFile(docPath)
		if rErr != nil {
			t.Fatal(rErr)
		}
		text := string(raw)
		for _, tok := range forbiddenTokens {
			if strings.Contains(text, tok) {
				t.Fatalf("%s still contains legacy script reference %q", filepath.Base(docPath), tok)
			}
		}
	}

	exportMD, err := os.ReadFile(filepath.Join(skillDir, "references", "export.md"))
	if err != nil {
		t.Fatal(err)
	}
	for _, doc := range []struct {
		name string
		text string
	}{
		{"SKILL.md", string(skillMD)},
		{"references/export.md", string(exportMD)},
	} {
		for _, required := range []string{
			`go -C "${OSS_DIR}" tool build`,
			`go -C "${OSS_DIR}" tool export`,
			`go -C "$OssDir" tool build`,
			`go -C "$OssDir" tool export`,
		} {
			if !strings.Contains(doc.text, required) {
				t.Fatalf("%s missing %q", doc.name, required)
			}
		}
	}
}
