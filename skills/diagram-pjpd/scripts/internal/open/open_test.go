package open_test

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
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"

	"pjp-diagram-pjpd/scripts/internal/open"
)

var expectedEditor = map[string]any{
	"name":    "pJPD",
	"url":     "https://github.com/pollenjp/pjpd",
	"license": "MIT",
}

const expectedEditorCompact = `{"name": "pJPD", "url": "https://github.com/pollenjp/pjpd", "license": "MIT"}`

func sampleDiagramBytes(t *testing.T, withSteps, withEditor bool) []byte {
	t.Helper()
	nodes := make([]map[string]any, 20)
	for i := range nodes {
		nodes[i] = map[string]any{
			"id":    fmt.Sprintf("n%d", i),
			"label": fmt.Sprintf("箱 %d", i),
			"kind":  "service",
		}
	}
	edges := make([]map[string]any, 19)
	for i := range edges {
		e := map[string]any{
			"from": fmt.Sprintf("n%d", i),
			"to":   fmt.Sprintf("n%d", i+1),
		}
		if withSteps {
			e["id"] = fmt.Sprintf("e%d", i)
		}
		edges[i] = e
	}
	doc := map[string]any{
		"id":    "test-open",
		"title": "テストの図",
		"nodes": nodes,
		"edges": edges,
	}
	if withEditor {
		doc["editor"] = expectedEditor
	}
	if withSteps {
		doc["id"] = "test-open-steps"
		doc["steps"] = []map[string]any{
			{"id": "s1", "title": "最初", "text": "n0 から n1 へ", "edges": []string{"e0"}},
			{"id": "s2", "title": "次", "nodes": []string{"n5"}},
			{"id": "s3", "title": "まとめ", "text": "本文だけ"},
		}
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

func writeDefaultDiagram(t *testing.T, tmp string) string {
	t.Helper()
	dir := filepath.Join(tmp, "日本 語")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	p := filepath.Join(dir, "test-open.pjpd.json")
	if err := os.WriteFile(p, sampleDiagramBytes(t, false, true), 0o600); err != nil {
		t.Fatal(err)
	}
	return p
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
	if strings.ContainsAny(payload, "=+/") {
		t.Fatalf("payload is not unpadded base64url: %q", payload)
	}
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

func testDeps(goos string, env map[string]string) open.Deps {
	return open.Deps{
		GOOS: goos,
		Getenv: func(k string) string {
			return env[k]
		},
		Getwd: os.Getwd,
		Hostname: func() (string, error) {
			return "test-host", nil
		},
		LookPath: func(string) (string, error) {
			return "", errors.New("not found")
		},
		IsWSL: func() bool { return false },
		WSLPathWin: func(p string) (string, error) {
			return `\\wsl.localhost\Ubuntu` + strings.ReplaceAll(p, "/", `\`), nil
		},
		WSLOpen: func(open.Options, string, io.Writer, io.Writer) int {
			return 0
		},
		OpenXDG:       func(string) error { return nil },
		OpenMac:       func(string) error { return nil },
		CopyClipboard: func(string) bool { return false },
		DefaultBrowser: func(string) *open.BrowserCommand {
			return nil
		},
		StartDetached:   func(string, string) error { return nil },
		OpenShell:       func(string) error { return nil },
		JSONFormatDoc:   func() string { return "/skill/references/json-format.md" },
		ExpandWinEnv:    func(s string) string { return s },
		StatRegularFile: func(string) bool { return false },
	}
}

func runWith(d open.Deps, args ...string) (code int, stdout, stderr string) {
	var outBuf, errBuf bytes.Buffer
	code = open.Run(args, &outBuf, &errBuf, d)
	return code, outBuf.String(), errBuf.String()
}

func TestInspectJSON(t *testing.T) {
	t.Parallel()

	validCases := []struct {
		name      string
		input     []byte
		hasEditor bool
		nSteps    int
	}{
		{"with_editor_and_steps", []byte(`{"editor":{"name":"pJPD"},"steps":[{},{},{}]}`), true, 3},
		{"without_editor_no_steps", []byte(`{"id":"x","nodes":[]}`), false, 0},
		{"steps_null_is_zero", []byte(`{"editor":null,"steps":null}`), true, 0},
		{"top_level_array", []byte("[]\n"), false, 0},
		{"utf8_bom_and_crlf", append([]byte{0xEF, 0xBB, 0xBF}, []byte("{\r\n  \"editor\": {},\r\n  \"steps\": [1]\r\n}\r\n")...), true, 1},
	}
	for _, tc := range validCases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			gotEd, gotSteps, err := open.InspectJSON(tc.input)
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if gotEd != tc.hasEditor || gotSteps != tc.nSteps {
				t.Fatalf("got (%v, %d), want (%v, %d)", gotEd, gotSteps, tc.hasEditor, tc.nSteps)
			}
		})
	}

	invalidCases := []struct {
		name  string
		input []byte
	}{
		{"empty", []byte("")},
		{"whitespace_only", []byte("  \r\n\t ")},
		{"bom_only", []byte{0xEF, 0xBB, 0xBF}},
		{"unclosed", []byte("{bad")},
		{"trailing_comma", []byte(`{"a": 1,}`)},
		{"extra_value", []byte(`{"a":1}{"b":2}`)},
		{"invalid_utf8", []byte{'"', 0xff, '"'}},
	}
	for _, tc := range invalidCases {
		t.Run("invalid_"+tc.name, func(t *testing.T) {
			t.Parallel()
			if _, _, err := open.InspectJSON(tc.input); err == nil {
				t.Fatalf("expected error for %s, got nil", tc.name)
			}
		})
	}
}

func TestURLHelpers(t *testing.T) {
	t.Parallel()

	if got := open.FormatCount(0); got != "0" {
		t.Fatalf("got %q", got)
	}
	if got := open.FormatCount(999); got != "999" {
		t.Fatalf("got %q", got)
	}
	if got := open.FormatCount(1000); got != "1,000" {
		t.Fatalf("got %q", got)
	}
	if got := open.FormatCount(32000); got != "32,000" {
		t.Fatalf("got %q", got)
	}
	if got := open.FormatCount(1234567); got != "1,234,567" {
		t.Fatalf("got %q", got)
	}

	schemeCases := []struct {
		in   string
		want string
	}{
		{"https://pollenjp.github.io/pjpd/", "https"},
		{"http://127.0.0.1:8000/index.html", "http"},
		{"HTTP://EXAMPLE.COM/path", "http"},
		{"file:///C:/example.html", "https"},
		{"not-a-valid-url", "https"},
		{"", "https"},
	}
	for _, tc := range schemeCases {
		if got := open.URLScheme(tc.in); got != tc.want {
			t.Fatalf("URLScheme(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

func TestResolveBrowserCommand(t *testing.T) {
	t.Parallel()

	tmp := t.TempDir()
	spacedDir := filepath.Join(tmp, "Program Files", "Dummy Browser")
	if err := os.MkdirAll(spacedDir, 0o755); err != nil {
		t.Fatal(err)
	}
	spacedExe := filepath.Join(spacedDir, "browser.exe")
	if err := os.WriteFile(spacedExe, []byte("MZ"), 0o600); err != nil {
		t.Fatal(err)
	}
	plainExe := filepath.Join(tmp, "app.exe")
	if err := os.WriteFile(plainExe, []byte("MZ"), 0o600); err != nil {
		t.Fatal(err)
	}
	batPath := filepath.Join(tmp, "not-exe.bat")
	if err := os.WriteFile(batPath, []byte("@echo off\r\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	expand := func(s string) string {
		return strings.ReplaceAll(s, "%PJPD_TEST_BROWSER_DIR%", spacedDir)
	}
	exists := func(p string) bool {
		info, err := os.Stat(p)
		return err == nil && !info.IsDir()
	}

	r1 := open.ResolveBrowserCommand(`"`+spacedExe+`" --single-argument %1`, expand, exists)
	if r1 == nil || r1.Exe != spacedExe || r1.ArgsTemplate != "--single-argument %1" {
		t.Fatalf("r1=%+v", r1)
	}

	r2 := open.ResolveBrowserCommand(`"`+spacedExe+`" --flag %* %L`, expand, exists)
	if r2 == nil || r2.Exe != spacedExe || r2.ArgsTemplate != "--flag  %1" {
		t.Fatalf("r2=%+v", r2)
	}

	r3 := open.ResolveBrowserCommand(plainExe+` %l`, expand, exists)
	if r3 == nil || r3.Exe != plainExe || r3.ArgsTemplate != "%1" {
		t.Fatalf("r3=%+v", r3)
	}

	r4 := open.ResolveBrowserCommand(plainExe, expand, exists)
	if r4 == nil || r4.Exe != plainExe || r4.ArgsTemplate != `"%1"` {
		t.Fatalf("r4=%+v", r4)
	}

	r5 := open.ResolveBrowserCommand(`"`+filepath.Join("%PJPD_TEST_BROWSER_DIR%", "browser.exe")+`" --new-window`, expand, exists)
	if r5 == nil || r5.Exe != spacedExe || r5.ArgsTemplate != `--new-window "%1"` {
		t.Fatalf("r5=%+v", r5)
	}

	for _, bad := range []string{
		"",
		`"` + spacedExe,
		`"` + batPath + `" %1`,
		`"` + filepath.Join(tmp, "missing.exe") + `" %1`,
	} {
		if got := open.ResolveBrowserCommand(bad, expand, exists); got != nil {
			t.Fatalf("expected nil for %q, got %+v", bad, got)
		}
	}
}

func TestRunPrintAndValidation(t *testing.T) {
	t.Parallel()

	tmp := t.TempDir()
	jsonPath := writeDefaultDiagram(t, tmp)
	wantBytes, err := os.ReadFile(jsonPath)
	if err != nil {
		t.Fatal(err)
	}
	resolved, err := filepath.EvalSymlinks(jsonPath)
	if err != nil {
		t.Fatal(err)
	}
	d := testDeps("linux", map[string]string{"HOME": tmp})

	// Round-trip load URL
	code, out, errOut := runWith(d, "--print", jsonPath)
	if code != 0 {
		t.Fatalf("code=%d err=%s", code, errOut)
	}
	gotURL := strings.TrimSpace(out)
	if !strings.HasPrefix(gotURL, open.DefaultBaseURL+"?lang=ja#load=") {
		t.Fatalf("unexpected url: %s", gotURL)
	}
	if !bytes.Equal(decodePayload(t, gotURL), wantBytes) {
		t.Fatal("decoded payload mismatch")
	}
	if !strings.Contains(errOut, "開き方: #load=") {
		t.Fatalf("missing mode in stderr: %s", errOut)
	}

	// CRLF + UTF-8 BOM round-trip
	crlfBytes := append([]byte{0xEF, 0xBB, 0xBF}, bytes.ReplaceAll(wantBytes, []byte("\n"), []byte("\r\n"))...)
	crlfPath := filepath.Join(tmp, "crlf.pjpd.json")
	if err := os.WriteFile(crlfPath, crlfBytes, 0o600); err != nil {
		t.Fatal(err)
	}
	code, out, errOut = runWith(d, "--print", crlfPath)
	if code != 0 {
		t.Fatalf("CRLF failed: code=%d err=%s", code, errOut)
	}
	if !bytes.Equal(decodePayload(t, out), crlfBytes) {
		t.Fatal("CRLF payload mismatch")
	}

	// --lang and --base-url (both ? and &)
	code, out, _ = runWith(d, "--print", "--lang", "en", "--base-url", "http://127.0.0.1:8000/index.html", jsonPath)
	if code != 0 || !strings.HasPrefix(out, "http://127.0.0.1:8000/index.html?lang=en#load=") {
		t.Fatalf("code=%d out=%s", code, out)
	}
	code, out, _ = runWith(d, "--print", "--lang=en", "--base-url=http://x/?a=1", jsonPath)
	if code != 0 || !strings.HasPrefix(out, "http://x/?a=1&lang=en#load=") {
		t.Fatalf("code=%d out=%s", code, out)
	}

	// Exact limit vs over limit (#file=)
	loadLen := len(gotURL)
	code, out, _ = runWith(d, "--print", "--max-url", strconv.Itoa(loadLen), jsonPath)
	if code != 0 || !strings.Contains(out, "#load=") {
		t.Fatalf("exact limit failed: code=%d out=%s", code, out)
	}
	code, out, errOut = runWith(d, "--print", "--max-url", strconv.Itoa(loadLen-1), jsonPath)
	wantFile := open.DefaultBaseURL + "?lang=ja#file=" + open.EncodeURIComponent(resolved)
	if code != 0 || strings.TrimSpace(out) != wantFile || !strings.Contains(errOut, "上限") {
		t.Fatalf("over limit failed: code=%d out=%q want=%q err=%q", code, strings.TrimSpace(out), wantFile, errOut)
	}

	// Relative path via PWD fallback (as when run under go -C)
	dPwd := testDeps("linux", map[string]string{"HOME": tmp, "PWD": tmp})
	code, out, _ = runWith(dPwd, "--print", "--max-url", "10", filepath.Join("日本 語", "test-open.pjpd.json"))
	if code != 0 || strings.TrimSpace(out) != wantFile {
		t.Fatalf("PWD relative path failed: code=%d out=%q want=%q", code, strings.TrimSpace(out), wantFile)
	}

	// Invalid JSON, missing file, bad args
	badJSON := filepath.Join(tmp, "bad.pjpd.json")
	for _, body := range []string{"{bad", "", `{"a": 1,}`} {
		if err := os.WriteFile(badJSON, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
		code, out, errOut = runWith(d, "--print", badJSON)
		if code != 1 || out != "" || !strings.Contains(errOut, "JSON として読めない") {
			t.Fatalf("body=%q: code=%d out=%q err=%q", body, code, out, errOut)
		}
	}

	code, _, errOut = runWith(d, "--print", filepath.Join(tmp, "none.pjpd.json"))
	if code != 1 || !strings.Contains(errOut, "ありません") {
		t.Fatalf("missing file: code=%d err=%q", code, errOut)
	}

	badArgSets := [][]string{
		{"--print", "--lang", "fr", jsonPath},
		{"--print", "--max-url", "0", jsonPath},
		{"--print", "--max-url", "abc", jsonPath},
		{"--print", "--nope", jsonPath},
		{"--print"},
		{"--print", jsonPath, jsonPath},
	}
	for _, a := range badArgSets {
		code, out, _ = runWith(d, a...)
		if code != 2 || out != "" {
			t.Fatalf("args=%v: code=%d out=%q", a, code, out)
		}
	}

	code, out, _ = runWith(d, "--help")
	if code != 0 || !strings.Contains(out, "tool open") {
		t.Fatalf("--help failed: code=%d out=%q", code, out)
	}
}

func TestRunSteps(t *testing.T) {
	t.Parallel()

	tmp := t.TempDir()
	noStepsPath := writeDefaultDiagram(t, tmp)
	stepsBytes := sampleDiagramBytes(t, true, true)
	stepsPath := filepath.Join(tmp, "steps.pjpd.json")
	if err := os.WriteFile(stepsPath, stepsBytes, 0o600); err != nil {
		t.Fatal(err)
	}
	resolvedSteps, err := filepath.EvalSymlinks(stepsPath)
	if err != nil {
		t.Fatal(err)
	}

	d := testDeps("linux", map[string]string{"HOME": tmp})

	for _, args := range [][]string{{"--print", "--step", "2", stepsPath}, {"--print", "--step=2", stepsPath}} {
		code, out, errOut := runWith(d, args...)
		if code != 0 || !strings.HasSuffix(strings.TrimSpace(out), "&step=2") {
			t.Fatalf("args=%v code=%d out=%s err=%s", args, code, out, errOut)
		}
		if !bytes.Equal(decodePayload(t, out), stepsBytes) {
			t.Fatal("step payload mismatch")
		}
	}

	for _, tc := range []struct {
		path string
		n    string
	}{
		{stepsPath, "0"},
		{stepsPath, "3"},
		{noStepsPath, "0"},
	} {
		code, out, errOut := runWith(d, "--print", "--step", tc.n, tc.path)
		if code != 0 || !strings.HasSuffix(strings.TrimSpace(out), "&step="+tc.n) {
			t.Fatalf("bounds (%s, %s): code=%d out=%s err=%s", tc.path, tc.n, code, out, errOut)
		}
	}

	for _, tc := range []struct {
		path string
		n    string
		msg  string
	}{
		{stepsPath, "4", "0 (全体) から 3 (手順の数) まで"},
		{noStepsPath, "1", "手順 (steps) がありません"},
	} {
		code, out, errOut := runWith(d, "--print", "--step", tc.n, tc.path)
		if code != 2 || out != "" || !strings.Contains(errOut, tc.msg) {
			t.Fatalf("out of range (%s): code=%d out=%q err=%q", tc.n, code, out, errOut)
		}
	}

	for _, bad := range []string{"-1", "abc", "01", "1.5", "", "99999999999999999999"} {
		code, out, _ := runWith(d, "--print", "--step", bad, stepsPath)
		if code != 2 || out != "" {
			t.Fatalf("bad step %q: code=%d out=%q", bad, code, out)
		}
	}

	if code, _, _ := runWith(d, "--print", stepsPath, "--step"); code != 2 {
		t.Fatalf("missing --step value expected 2, got %d", code)
	}

	// #file= + &step=1
	_, out1, _ := runWith(d, "--print", "--step", "1", stepsPath)
	loadLen := len(strings.TrimSpace(out1))
	code, outFile, _ := runWith(d, "--print", "--step", "1", "--max-url", strconv.Itoa(loadLen-1), stepsPath)
	wantFile := open.DefaultBaseURL + "?lang=ja#file=" + open.EncodeURIComponent(resolvedSteps) + "&step=1"
	if code != 0 || strings.TrimSpace(outFile) != wantFile {
		t.Fatalf("file+step mismatch: code=%d got=%q want=%q", code, strings.TrimSpace(outFile), wantFile)
	}
}

func TestSaveRootAndEditorWarnings(t *testing.T) {
	t.Parallel()

	tmp := t.TempDir()
	outsidePath := writeDefaultDiagram(t, tmp)
	home := filepath.Join(tmp, "home")
	savedPath := filepath.Join(home, ".cache", "pjp-diagram-pjpd", "test-open", "test-open.pjpd.json")
	if err := os.MkdirAll(filepath.Dir(savedPath), 0o755); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(outsidePath)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(savedPath, raw, 0o600); err != nil {
		t.Fatal(err)
	}

	d := testDeps("linux", map[string]string{"HOME": home})
	code, _, errOut := runWith(d, "--print", outsidePath)
	if code != 0 || !strings.Contains(errOut, "の外にあります") || !strings.Contains(errOut, "/<id>/<id>.pjpd.json)") {
		t.Fatalf("expected save-root warning: code=%d err=%s", code, errOut)
	}
	code, _, errOut = runWith(d, "--print", savedPath)
	if code != 0 || strings.Contains(errOut, "の外にあります") {
		t.Fatalf("unexpected save-root warning inside cache: code=%d err=%s", code, errOut)
	}

	// Legacy .json and .pjpdjson diagrams remain accepted (both inside and outside save root)
	for _, ext := range []string{".json", ".pjpdjson"} {
		legacySaved := filepath.Join(home, ".cache", "pjp-diagram-pjpd", "test-open", "legacy"+ext)
		if err := os.WriteFile(legacySaved, raw, 0o600); err != nil {
			t.Fatal(err)
		}
		code, _, errOut = runWith(d, "--print", legacySaved)
		if code != 0 || strings.Contains(errOut, "の外にあります") {
			t.Fatalf("legacy %s inside cache failed: code=%d err=%s", ext, code, errOut)
		}
		legacyOutside := filepath.Join(tmp, "legacy-outside"+ext)
		if err := os.WriteFile(legacyOutside, raw, 0o600); err != nil {
			t.Fatal(err)
		}
		code, _, errOut = runWith(d, "--print", legacyOutside)
		if code != 0 || !strings.Contains(errOut, "/<id>/<id>.pjpd.json)") {
			t.Fatalf("legacy %s outside cache failed: code=%d err=%s", ext, code, errOut)
		}
	}

	// Windows save-root warning uses <id>.pjpd.json
	dWinWithLocal := testDeps("windows", map[string]string{"LOCALAPPDATA": filepath.Join(tmp, "win-local")})
	code, _, errOut = runWith(dWinWithLocal, "--print", outsidePath)
	if code != 0 || !strings.Contains(errOut, `\<id>\<id>.pjpd.json)`) {
		t.Fatalf("expected Windows save-root warning: code=%d err=%s", code, errOut)
	}
	dWinNoLocal := testDeps("windows", map[string]string{})
	code, _, errOut = runWith(dWinNoLocal, "--print", outsidePath)
	if code != 0 || !strings.Contains(errOut, `%LOCALAPPDATA%\pjp-diagram-pjpd\<id>\<id>.pjpd.json)`) {
		t.Fatalf("expected Windows fallback save-root warning: code=%d err=%s", code, errOut)
	}

	// Missing editor warning (object without editor and top-level array)
	noEditorPath := filepath.Join(tmp, "no-editor.pjpd.json")
	if err := os.WriteFile(noEditorPath, sampleDiagramBytes(t, false, false), 0o600); err != nil {
		t.Fatal(err)
	}
	code, _, errOut = runWith(d, "--print", noEditorPath)
	if code != 0 || !strings.Contains(errOut, "editor がありません") || !strings.Contains(errOut, `"editor": `+expectedEditorCompact) {
		t.Fatalf("expected editor warning: code=%d err=%s", code, errOut)
	}

	arrPath := filepath.Join(tmp, "arr.pjpd.json")
	if err := os.WriteFile(arrPath, []byte("[]\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	code, _, errOut = runWith(d, "--print", arrPath)
	if code != 0 || !strings.Contains(errOut, "editor がありません") {
		t.Fatalf("expected editor warning for array: code=%d err=%s", code, errOut)
	}
}

func TestOpenersUnixAndWindowsAndWSL(t *testing.T) {
	t.Parallel()

	tmp := t.TempDir()
	jsonPath := writeDefaultDiagram(t, tmp)
	wantBytes, err := os.ReadFile(jsonPath)
	if err != nil {
		t.Fatal(err)
	}
	resolved, err := filepath.EvalSymlinks(jsonPath)
	if err != nil {
		t.Fatal(err)
	}

	// Headless (PJPD_OPENER and PJP_ARCH_EDITOR_OPENER)
	for _, envVar := range []string{"PJPD_OPENER", "PJP_ARCH_EDITOR_OPENER"} {
		d := testDeps("linux", map[string]string{"HOME": tmp, envVar: "none"})
		code, out, _ := runWith(d, jsonPath)
		lines := strings.Split(strings.TrimSpace(out), "\n")
		if code != 0 || len(lines) < 2 || !strings.Contains(lines[0], "画面の無いマシン") {
			t.Fatalf("%s=none failed: code=%d out=%s", envVar, code, out)
		}
		if !bytes.Equal(decodePayload(t, lines[1]), wantBytes) {
			t.Fatalf("%s=none payload mismatch", envVar)
		}
	}

	// Headless file mode -> exit 3
	dHeadless := testDeps("linux", map[string]string{"HOME": tmp, "PJPD_OPENER": "none"})
	code, out, _ := runWith(dHeadless, "--max-url", "10", jsonPath)
	if code != 3 || strings.Contains(out, "https://") || !strings.Contains(out, "ファイルを写し") {
		t.Fatalf("headless file expected exit 3: code=%d out=%s", code, out)
	}

	// XDG load & file mode with clipboard
	var openedURL, copiedText string
	dXDG := testDeps("linux", map[string]string{"HOME": tmp, "DISPLAY": ":99"})
	dXDG.LookPath = func(name string) (string, error) {
		if name == "xdg-open" {
			return "/usr/bin/xdg-open", nil
		}
		return "", errors.New("not found")
	}
	dXDG.OpenXDG = func(u string) error {
		openedURL = u
		return nil
	}
	dXDG.CopyClipboard = func(s string) bool {
		copiedText = s
		return true
	}

	code, out, _ = runWith(dXDG, jsonPath)
	if code != 0 || !strings.Contains(out, "開き方: #load=") || !strings.Contains(out, "xdg で開いた") {
		t.Fatalf("xdg load failed: code=%d out=%s", code, out)
	}
	if !bytes.Equal(decodePayload(t, openedURL), wantBytes) {
		t.Fatal("xdg openedURL mismatch")
	}

	code, out, _ = runWith(dXDG, "--max-url", "10", jsonPath)
	if code != 0 || !strings.Contains(out, "クリップボードにも入れた") || !strings.Contains(out, "Ctrl+L (場所の欄に移る) → Ctrl+V → Enter") {
		t.Fatalf("xdg file failed: code=%d out=%s", code, out)
	}
	if copiedText != resolved || !strings.Contains(openedURL, "#file=") {
		t.Fatalf("xdg file clipboard=%q url=%q", copiedText, openedURL)
	}

	// macOS file mode
	var macURL string
	dMac := testDeps("darwin", map[string]string{"HOME": tmp})
	dMac.OpenMac = func(u string) error { macURL = u; return nil }
	dMac.CopyClipboard = func(s string) bool { return true }
	code, out, _ = runWith(dMac, "--max-url", "10", jsonPath)
	if code != 0 || !strings.Contains(out, "Cmd+Shift+G (場所の欄に移る) → Cmd+V → Enter") || !strings.Contains(macURL, "#file=") {
		t.Fatalf("mac file failed: code=%d out=%s url=%s", code, out, macURL)
	}

	// WSL delegation
	var wslCalled bool
	var wslGotOpts open.Options
	var wslGotPath string
	dWSL := testDeps("linux", map[string]string{"HOME": tmp, "PJPD_OPENER": "wsl"})
	dWSL.WSLOpen = func(opts open.Options, absPath string, stdout, _ io.Writer) int {
		wslCalled = true
		wslGotOpts = opts
		wslGotPath = absPath
		_, _ = fmt.Fprintln(stdout, "delegated")
		return 0
	}
	stepsPath := filepath.Join(tmp, "steps-wsl.pjpd.json")
	if err := os.WriteFile(stepsPath, sampleDiagramBytes(t, true, true), 0o600); err != nil {
		t.Fatal(err)
	}
	code, out, _ = runWith(dWSL, "--step", "2", stepsPath)
	if code != 0 || !wslCalled || !wslGotOpts.StepGiven || wslGotOpts.Step != 2 || strings.TrimSpace(out) != "delegated" {
		t.Fatalf("wsl delegation failed: code=%d called=%v opts=%+v path=%s out=%s", code, wslCalled, wslGotOpts, wslGotPath, out)
	}

	// WSL --print converts #file= path via wslpath
	dWSLPrint := testDeps("linux", map[string]string{"HOME": tmp})
	dWSLPrint.IsWSL = func() bool { return true }
	dWSLPrint.LookPath = func(name string) (string, error) {
		if name == "wslpath" {
			return "/usr/bin/wslpath", nil
		}
		return "", errors.New("not found")
	}
	dWSLPrint.WSLPathWin = func(string) (string, error) {
		return `\\wsl.localhost\Ubuntu\tmp\test.pjpd.json`, nil
	}
	code, out, _ = runWith(dWSLPrint, "--print", "--max-url", "10", jsonPath)
	wantWSLFile := open.DefaultBaseURL + "?lang=ja#file=" + open.EncodeURIComponent(`\\wsl.localhost\Ubuntu\tmp\test.pjpd.json`)
	if code != 0 || strings.TrimSpace(out) != wantWSLFile {
		t.Fatalf("wsl print file mismatch: code=%d got=%q want=%q", code, strings.TrimSpace(out), wantWSLFile)
	}

	// Windows exe mode (AssocQueryStringW + CreateProcessW detached)
	var detachedExe, detachedArgs string
	dWin := testDeps("windows", map[string]string{"LOCALAPPDATA": tmp})
	dWin.DefaultBrowser = func(scheme string) *open.BrowserCommand {
		if scheme != "https" {
			t.Errorf("expected https scheme, got %s", scheme)
		}
		return &open.BrowserCommand{
			Exe:          `C:\Program Files\Chrome\chrome.exe`,
			ArgsTemplate: `--single-argument %1`,
		}
	}
	dWin.StartDetached = func(exe, args string) error {
		detachedExe = exe
		detachedArgs = args
		return nil
	}
	dWin.CopyClipboard = func(string) bool { return true }

	code, out, _ = runWith(dWin, jsonPath)
	if code != 0 || !strings.Contains(out, "既定のブラウザ (") || detachedExe != `C:\Program Files\Chrome\chrome.exe` || !strings.HasPrefix(detachedArgs, "--single-argument https://") {
		t.Fatalf("win exe load failed: code=%d out=%s exe=%q args=%q", code, out, detachedExe, detachedArgs)
	}

	code, out, _ = runWith(dWin, "--max-url", "10", jsonPath)
	if code != 0 || !strings.Contains(out, "Alt+N (「ファイル名」の欄に移る) → Ctrl+V → Enter") || !strings.Contains(out, "クリップボードにも入れた") {
		t.Fatalf("win exe file failed: code=%d out=%s", code, out)
	}

	// Windows shell fallback (limit 2000)
	var shellURL string
	dWinShell := testDeps("windows", map[string]string{"LOCALAPPDATA": tmp})
	dWinShell.OpenShell = func(u string) error { shellURL = u; return nil }
	code, out, _ = runWith(dWinShell, jsonPath)
	if code != 0 || !strings.Contains(out, "ShellExecute で開いた") || !strings.Contains(out, "2,000") || shellURL == "" {
		t.Fatalf("win shell fallback failed: code=%d out=%s url=%q", code, out, shellURL)
	}

	// Windows PJPD_OPENER=none exits 0
	dWinNone := testDeps("windows", map[string]string{"LOCALAPPDATA": tmp, "PJPD_OPENER": "none"})
	code, out, _ = runWith(dWinNone, jsonPath)
	lines := strings.Split(strings.TrimSpace(out), "\n")
	if code != 0 || len(lines) < 2 || !bytes.Equal(decodePayload(t, lines[1]), wantBytes) {
		t.Fatalf("win none failed: code=%d out=%s", code, out)
	}

	// Unknown PJPD_OPENER exits 2
	dBadOpener := testDeps(runtime.GOOS, map[string]string{"HOME": tmp, "PJPD_OPENER": "bogus"})
	code, _, errOut := runWith(dBadOpener, jsonPath)
	if code != 2 || !strings.Contains(errOut, "知らない開き方です") {
		t.Fatalf("bad opener expected 2: code=%d err=%s", code, errOut)
	}
}
