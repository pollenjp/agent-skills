// open.sh・open.ps1 の単体テスト。URL の組み立て (#load= の gzip + base64url・#file= の encodeURIComponent)、
// 上限で #file= に替わること、--print、画面の無いマシンの扱い、xdg-open とクリップボードへの渡し方、
// --step (-Step) で付ける &step=N と、図の手順の外の N を止めること、図の JSON のトップに editor が無いときの注意、
// go / jq / nix develop のフォールバック、CRLF 入力を見る。
//
// open.ps1 は pwsh が PATH にあるときだけ流す。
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
	"strconv"
	"strings"
	"testing"
	"time"
	"unicode/utf8"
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

func onWSL() bool {
	data, err := os.ReadFile("/proc/sys/kernel/osrelease")
	if err != nil {
		return false
	}
	return strings.Contains(strings.ToLower(string(data)), "microsoft")
}

func requireBash(t *testing.T) string {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("open.sh の bash 試験は Unix 系で流す")
	}
	p, err := exec.LookPath("bash")
	if err != nil {
		t.Skip("bash が無い")
	}
	return p
}

func requirePwsh(t *testing.T) string {
	t.Helper()
	p, err := exec.LookPath("pwsh")
	if err != nil {
		t.Skip("pwsh が無い")
	}
	return p
}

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
	p := filepath.Join(dir, "test-open.json")
	if err := os.WriteFile(p, sampleDiagramBytes(t, false, true), 0o600); err != nil {
		t.Fatal(err)
	}
	return p
}

func cleanEnv(overrides map[string]string) []string {
	blocked := map[string]bool{
		"DISPLAY":                     true,
		"WAYLAND_DISPLAY":             true,
		"WSL_DISTRO_NAME":             true,
		"PJPD_OPENER":                 true,
		"PJP_ARCH_EDITOR_OPENER":      true,
		"PJPD_OPEN_REEXEC":            true,
		"PJP_ARCH_EDITOR_OPEN_REEXEC": true,
		"PJPD_OPEN_MISE_REEXEC":       true,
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

func runOpenSh(t *testing.T, cwd string, env map[string]string, args ...string) cmdResult {
	t.Helper()
	bash := requireBash(t)
	openSh := filepath.Join(scriptsDir(t), "open.sh")
	cmdArgs := append([]string{openSh}, args...)
	cmd := exec.Command(bash, cmdArgs...)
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
			t.Fatalf("exec open.sh: %v", err)
		}
	}
	return cmdResult{code: code, stdout: outBuf.String(), stderr: errBuf.String()}
}

func runOpenPs1(t *testing.T, env map[string]string, args ...string) cmdResult {
	t.Helper()
	pwsh := requirePwsh(t)
	openPs1 := filepath.Join(scriptsDir(t), "open.ps1")
	cmdArgs := append([]string{"-NoProfile", "-NonInteractive", "-File", openPs1}, args...)
	cmd := exec.Command(pwsh, cmdArgs...)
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
			t.Fatalf("exec open.ps1: %v", err)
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

func encodeURIComponent(s string) string {
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		c := s[i]
		if (c >= 'A' && c <= 'Z') || (c >= 'a' && c <= 'z') || (c >= '0' && c <= '9') ||
			c == '-' || c == '_' || c == '.' || c == '~' {
			b.WriteByte(c)
		} else {
			_, _ = fmt.Fprintf(&b, "%%%02X", c)
		}
	}
	return b.String()
}

func TestOpenShPrint(t *testing.T) {
	t.Parallel()
	requireBash(t)

	t.Run("load_url_round_trips_and_crlf", func(t *testing.T) {
		t.Parallel()
		tmp := t.TempDir()
		jsonPath := writeDefaultDiagram(t, tmp)
		wantBytes, err := os.ReadFile(jsonPath)
		if err != nil {
			t.Fatal(err)
		}

		r := runOpenSh(t, "", nil, "--print", jsonPath)
		if r.code != 0 {
			t.Fatalf("code=%d stderr=%s", r.code, r.stderr)
		}
		gotURL := strings.TrimSpace(r.stdout)
		if !strings.HasPrefix(gotURL, baseEditorURL+"?lang=ja#load=") {
			t.Fatalf("unexpected url: %s", gotURL)
		}
		if !bytes.Equal(decodePayload(t, gotURL), wantBytes) {
			t.Fatal("decoded payload did not match original bytes")
		}
		if !strings.Contains(r.stderr, "開き方: #load=") {
			t.Fatalf("missing mode in stderr: %s", r.stderr)
		}

		// CRLF 改行 + UTF-8 BOM の JSON でもそのまま通る
		crlfBytes := append([]byte{0xEF, 0xBB, 0xBF}, bytes.ReplaceAll(wantBytes, []byte("\n"), []byte("\r\n"))...)
		crlfPath := filepath.Join(tmp, "crlf.json")
		if err := os.WriteFile(crlfPath, crlfBytes, 0o600); err != nil {
			t.Fatal(err)
		}
		rc := runOpenSh(t, "", nil, "--print", crlfPath)
		if rc.code != 0 {
			t.Fatalf("CRLF JSON failed: code=%d stderr=%s", rc.code, rc.stderr)
		}
		if !bytes.Equal(decodePayload(t, rc.stdout), crlfBytes) {
			t.Fatal("CRLF payload round-trip mismatch")
		}
	})

	t.Run("lang_and_base_url", func(t *testing.T) {
		t.Parallel()
		tmp := t.TempDir()
		jsonPath := writeDefaultDiagram(t, tmp)
		r := runOpenSh(t, "", nil, "--print", "--lang", "en", "--base-url", "http://127.0.0.1:8000/index.html", jsonPath)
		if r.code != 0 || !strings.HasPrefix(r.stdout, "http://127.0.0.1:8000/index.html?lang=en#load=") {
			t.Fatalf("unexpected: code=%d out=%s err=%s", r.code, r.stdout, r.stderr)
		}
		r2 := runOpenSh(t, "", nil, "--print", "--lang=en", "--base-url=http://x/?a=1", jsonPath)
		if r2.code != 0 || !strings.HasPrefix(r2.stdout, "http://x/?a=1&lang=en#load=") {
			t.Fatalf("unexpected: code=%d out=%s err=%s", r2.code, r2.stdout, r2.stderr)
		}
	})

	t.Run("switches_to_file_over_limit_and_relative_path", func(t *testing.T) {
		t.Parallel()
		if onWSL() {
			t.Skip("WSL では #file= のパスを \\\\wsl.localhost\\… に替える")
		}
		tmp := t.TempDir()
		jsonPath := writeDefaultDiagram(t, tmp)
		resolved, err := filepath.EvalSymlinks(jsonPath)
		if err != nil {
			t.Fatal(err)
		}

		r := runOpenSh(t, "", nil, "--print", jsonPath)
		loadLen := len(strings.TrimSpace(r.stdout))

		rExact := runOpenSh(t, "", nil, "--print", "--max-url", strconv.Itoa(loadLen), jsonPath)
		if !strings.Contains(rExact.stdout, "#load=") {
			t.Fatalf("expected #load= at exact limit, got %s", rExact.stdout)
		}

		rOver := runOpenSh(t, "", nil, "--print", "--max-url", strconv.Itoa(loadLen-1), jsonPath)
		if rOver.code != 0 {
			t.Fatalf("code=%d stderr=%s", rOver.code, rOver.stderr)
		}
		want := baseEditorURL + "?lang=ja#file=" + encodeURIComponent(resolved)
		if strings.TrimSpace(rOver.stdout) != want {
			t.Fatalf("got %q, want %q", strings.TrimSpace(rOver.stdout), want)
		}
		if !strings.Contains(rOver.stderr, "上限") {
			t.Fatalf("expected 上限 in stderr: %s", rOver.stderr)
		}

		rRel := runOpenSh(t, tmp, nil, "--print", "--max-url", "10", filepath.Join("日本 語", "test-open.json"))
		if rRel.code != 0 || strings.TrimSpace(rRel.stdout) != want {
			t.Fatalf("relative path failed: code=%d got=%q want=%q", rRel.code, strings.TrimSpace(rRel.stdout), want)
		}
	})

	t.Run("invalid_json_missing_file_and_bad_args", func(t *testing.T) {
		t.Parallel()
		tmp := t.TempDir()
		jsonPath := writeDefaultDiagram(t, tmp)
		for _, body := range []string{"{bad", "", `{"a": 1,}`} {
			if err := os.WriteFile(jsonPath, []byte(body), 0o600); err != nil {
				t.Fatal(err)
			}
			r := runOpenSh(t, "", nil, "--print", jsonPath)
			if r.code != 1 || r.stdout != "" || !strings.Contains(r.stderr, "JSON として読めない") {
				t.Fatalf("body=%q: code=%d out=%q err=%q", body, r.code, r.stdout, r.stderr)
			}
		}

		rMiss := runOpenSh(t, "", nil, "--print", filepath.Join(tmp, "none.json"))
		if rMiss.code != 1 || !strings.Contains(rMiss.stderr, "ありません") {
			t.Fatalf("missing file: code=%d err=%q", rMiss.code, rMiss.stderr)
		}

		badArgSets := [][]string{
			{"--print", "--lang", "fr", jsonPath},
			{"--print", "--max-url", "0", jsonPath},
			{"--print", "--max-url", "abc", jsonPath},
			{"--print", "--nope", jsonPath},
			{"--print"},
		}
		for _, a := range badArgSets {
			r := runOpenSh(t, "", nil, a...)
			if r.code != 2 || r.stdout != "" {
				t.Fatalf("args=%v: code=%d out=%q err=%q", a, r.code, r.stdout, r.stderr)
			}
		}
	})
}

func TestOpenShSteps(t *testing.T) {
	t.Parallel()
	requireBash(t)

	tmp := t.TempDir()
	noStepsPath := writeDefaultDiagram(t, tmp)
	stepsBytes := sampleDiagramBytes(t, true, true)
	stepsPath := filepath.Join(tmp, "steps.json")
	if err := os.WriteFile(stepsPath, stepsBytes, 0o600); err != nil {
		t.Fatal(err)
	}

	for _, args := range [][]string{{"--step", "2"}, {"--step=2"}} {
		r := runOpenSh(t, "", nil, append([]string{"--print"}, append(args, stepsPath)...)...)
		if r.code != 0 {
			t.Fatalf("args=%v code=%d err=%s", args, r.code, r.stderr)
		}
		got := strings.TrimSpace(r.stdout)
		if !strings.HasPrefix(got, baseEditorURL+"?lang=ja#load=") || !strings.HasSuffix(got, "&step=2") {
			t.Fatalf("unexpected step url: %s", got)
		}
		if !bytes.Equal(decodePayload(t, got), stepsBytes) {
			t.Fatal("step payload mismatch")
		}
	}

	rNoStep := runOpenSh(t, "", nil, "--print", stepsPath)
	if strings.Contains(rNoStep.stdout, "step=") {
		t.Fatalf("unexpected step= in %s", rNoStep.stdout)
	}

	for _, tc := range []struct {
		path string
		n    string
	}{
		{stepsPath, "0"},
		{stepsPath, "3"},
		{noStepsPath, "0"},
	} {
		r := runOpenSh(t, "", nil, "--print", "--step", tc.n, tc.path)
		if r.code != 0 || !strings.HasSuffix(strings.TrimSpace(r.stdout), "&step="+tc.n) {
			t.Fatalf("bounds (%s, %s): code=%d out=%s err=%s", tc.path, tc.n, r.code, r.stdout, r.stderr)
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
		r := runOpenSh(t, "", nil, "--print", "--step", tc.n, tc.path)
		if r.code != 2 || r.stdout != "" || !strings.Contains(r.stderr, tc.msg) {
			t.Fatalf("out of range (%s): code=%d out=%q err=%q", tc.n, r.code, r.stdout, r.stderr)
		}
	}

	for _, bad := range []string{"-1", "abc", "01", "1.5", "", "99999999999999999999"} {
		r := runOpenSh(t, "", nil, "--print", "--step", bad, stepsPath)
		if r.code != 2 || r.stdout != "" {
			t.Fatalf("bad step %q: code=%d out=%q err=%q", bad, r.code, r.stdout, r.stderr)
		}
	}
	if r := runOpenSh(t, "", nil, "--print", stepsPath, "--step"); r.code != 2 {
		t.Fatalf("expected 2 for missing --step value, got %d", r.code)
	}

	if !onWSL() {
		resolved, err := filepath.EvalSymlinks(stepsPath)
		if err != nil {
			t.Fatal(err)
		}
		r1 := runOpenSh(t, "", nil, "--print", "--step", "1", stepsPath)
		loadLen := len(strings.TrimSpace(r1.stdout))
		if rEq := runOpenSh(t, "", nil, "--print", "--step", "1", "--max-url", strconv.Itoa(loadLen), stepsPath); !strings.Contains(rEq.stdout, "#load=") {
			t.Fatalf("expected #load= at exact limit with step, got %s", rEq.stdout)
		}
		rFile := runOpenSh(t, "", nil, "--print", "--step", "1", "--max-url", strconv.Itoa(loadLen-1), stepsPath)
		wantFile := baseEditorURL + "?lang=ja#file=" + encodeURIComponent(resolved) + "&step=1"
		if rFile.code != 0 || strings.TrimSpace(rFile.stdout) != wantFile {
			t.Fatalf("file+step mismatch: got %q want %q", strings.TrimSpace(rFile.stdout), wantFile)
		}
	}

	rHeadless := runOpenSh(t, "", map[string]string{"PJPD_OPENER": "none"}, "--step", "3", stepsPath)
	lines := strings.Split(strings.TrimSpace(rHeadless.stdout), "\n")
	if rHeadless.code != 0 || len(lines) < 2 || !strings.HasSuffix(lines[1], "&step=3") {
		t.Fatalf("headless step failed: %v", rHeadless)
	}

	// WSL delegates to powershell.exe with -Step
	binDir := filepath.Join(tmp, "wslbin")
	if err := os.MkdirAll(binDir, 0o755); err != nil {
		t.Fatal(err)
	}
	psLog := filepath.Join(tmp, "ps-args")
	if err := os.WriteFile(filepath.Join(binDir, "powershell.exe"), []byte(fmt.Sprintf("#!/bin/sh\nprintf '%%s\\n' \"$@\" > %q\n", psLog)), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(binDir, "wslpath"), []byte("#!/bin/sh\nprintf 'W:%s\\n' \"$2\"\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	rWSL := runOpenSh(t, "", map[string]string{
		"PATH":        binDir + string(os.PathListSeparator) + os.Getenv("PATH"),
		"PJPD_OPENER": "wsl",
	}, "--step", "2", stepsPath)
	if rWSL.code != 0 {
		t.Fatalf("WSL delegation failed: %s", rWSL.stderr)
	}
	psArgsRaw, err := os.ReadFile(psLog)
	if err != nil {
		t.Fatal(err)
	}
	psArgs := strings.Split(strings.TrimSpace(string(psArgsRaw)), "\n")
	foundStep := false
	for i, a := range psArgs {
		if a == "-Step" && i+1 < len(psArgs) && psArgs[i+1] == "2" {
			foundStep = true
		}
		if a == "-MaxUrl" {
			t.Fatalf("unexpected -MaxUrl in %v", psArgs)
		}
	}
	resolvedSteps, _ := filepath.EvalSymlinks(stepsPath)
	if !foundStep || psArgs[len(psArgs)-1] != "W:"+resolvedSteps {
		t.Fatalf("unexpected psArgs: %v", psArgs)
	}
}

func TestSaveRootAndEditorWarnings(t *testing.T) {
	t.Parallel()
	requireBash(t)

	tmp := t.TempDir()
	outsidePath := writeDefaultDiagram(t, tmp)
	home := filepath.Join(tmp, "home")
	savedPath := filepath.Join(home, ".cache", "pjp-diagram-pjpd", "test-open", "test-open.json")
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

	rOut := runOpenSh(t, "", map[string]string{"HOME": home}, "--print", outsidePath)
	if rOut.code != 0 || !strings.Contains(rOut.stderr, "の外にあります") {
		t.Fatalf("expected save-root warning: code=%d err=%s", rOut.code, rOut.stderr)
	}
	rIn := runOpenSh(t, "", map[string]string{"HOME": home}, "--print", savedPath)
	if rIn.code != 0 || strings.Contains(rIn.stderr, "の外にあります") {
		t.Fatalf("unexpected save-root warning inside cache: code=%d err=%s", rIn.code, rIn.stderr)
	}

	// Missing editor warning
	noEditorBytes := sampleDiagramBytes(t, false, false)
	noEditorPath := filepath.Join(tmp, "no-editor.json")
	if err := os.WriteFile(noEditorPath, noEditorBytes, 0o600); err != nil {
		t.Fatal(err)
	}
	for _, env := range []map[string]string{nil, {"PJPD_OPENER": "none"}} {
		var args []string
		if env == nil {
			args = []string{"--print", noEditorPath}
		} else {
			args = []string{noEditorPath}
		}
		r := runOpenSh(t, "", env, args...)
		if r.code != 0 || !strings.Contains(r.stderr, "editor がありません") || !strings.Contains(r.stderr, `"editor": `+expectedEditorCompact) {
			t.Fatalf("expected editor warning: code=%d err=%s", r.code, r.stderr)
		}
	}

	arrPath := filepath.Join(tmp, "arr.json")
	if err := os.WriteFile(arrPath, []byte("[]\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	rArr := runOpenSh(t, "", nil, "--print", arrPath)
	if rArr.code != 0 || !strings.Contains(rArr.stderr, "editor がありません") {
		t.Fatalf("expected editor warning for top-level array: code=%d err=%s", rArr.code, rArr.stderr)
	}
}

func TestOpenShOpeners(t *testing.T) {
	t.Parallel()
	requireBash(t)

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

	for _, envVar := range []string{"PJPD_OPENER", "PJP_ARCH_EDITOR_OPENER"} {
		r := runOpenSh(t, "", map[string]string{envVar: "none"}, jsonPath)
		lines := strings.Split(strings.TrimSpace(r.stdout), "\n")
		if r.code != 0 || len(lines) < 2 || !strings.Contains(lines[0], "画面の無いマシン") {
			t.Fatalf("%s=none failed: %v", envVar, r)
		}
		if !bytes.Equal(decodePayload(t, lines[1]), wantBytes) {
			t.Fatalf("%s=none payload mismatch", envVar)
		}
	}

	rHeadlessFile := runOpenSh(t, "", map[string]string{"PJPD_OPENER": "none"}, "--max-url", "10", jsonPath)
	if rHeadlessFile.code != 3 || strings.Contains(rHeadlessFile.stdout, "https://") || !strings.Contains(rHeadlessFile.stdout, "ファイルを写し") {
		t.Fatalf("headless file mode expected exit 3: %v", rHeadlessFile)
	}

	if !onWSL() {
		rAuto := runOpenSh(t, "", nil, jsonPath)
		if rAuto.code != 0 || !strings.Contains(rAuto.stdout, "画面の無いマシン") {
			t.Fatalf("auto headless failed: %v", rAuto)
		}
	}

	// Fake xdg-open + xclip + open + pbcopy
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
	rXdg := runOpenSh(t, "", map[string]string{"PATH": pathWithFake, "DISPLAY": ":99"}, jsonPath)
	if rXdg.code != 0 || !strings.Contains(rXdg.stdout, "開き方: #load=") {
		t.Fatalf("xdg-open load failed: %v", rXdg)
	}
	if !bytes.Equal(decodePayload(t, waitFor(filepath.Join(logDir, "xdg-open"))), wantBytes) {
		t.Fatal("xdg-open url payload mismatch")
	}

	_ = os.Remove(filepath.Join(logDir, "xdg-open"))
	rXdgFile := runOpenSh(t, "", map[string]string{"PATH": pathWithFake, "DISPLAY": ":99"}, "--max-url", "10", jsonPath)
	if rXdgFile.code != 0 || !strings.Contains(rXdgFile.stdout, "クリップボードにも入れた") || !strings.Contains(rXdgFile.stdout, "Ctrl+L (場所の欄に移る) → Ctrl+V → Enter") {
		t.Fatalf("xdg-open file mode failed: %v", rXdgFile)
	}
	if !strings.Contains(waitFor(filepath.Join(logDir, "xdg-open")), "#file=") {
		t.Fatal("expected #file= in xdg-open")
	}
	if gotClip, _ := os.ReadFile(filepath.Join(logDir, "xclip")); string(gotClip) != resolved {
		t.Fatalf("xclip got %q, want %q", string(gotClip), resolved)
	}

	rMac := runOpenSh(t, "", map[string]string{"PATH": pathWithFake, "PJPD_OPENER": "mac"}, "--max-url", "10", jsonPath)
	if rMac.code != 0 || !strings.Contains(rMac.stdout, "Cmd+Shift+G (場所の欄に移る) → Cmd+V → Enter") {
		t.Fatalf("mac file mode failed: %v", rMac)
	}
	if gotClip, _ := os.ReadFile(filepath.Join(logDir, "pbcopy")); string(gotClip) != resolved {
		t.Fatalf("pbcopy got %q, want %q", string(gotClip), resolved)
	}
}

func TestJsonToolFallbacks(t *testing.T) {
	t.Parallel()
	bash := requireBash(t)

	tmp := t.TempDir()
	jsonPath := writeDefaultDiagram(t, tmp)
	wantBytes, err := os.ReadFile(jsonPath)
	if err != nil {
		t.Fatal(err)
	}

	// Build a minimal PATH without go, jq, mise, nix
	buildFilteredPath := func(subDir string, skipRe *regexp.Regexp) string {
		binDir := filepath.Join(tmp, subDir)
		if err := os.MkdirAll(binDir, 0o755); err != nil {
			t.Fatal(err)
		}
		for _, d := range filepath.SplitList(os.Getenv("PATH")) {
			entries, err := os.ReadDir(d)
			if err != nil {
				continue
			}
			for _, e := range entries {
				name := e.Name()
				if skipRe.MatchString(name) {
					continue
				}
				dst := filepath.Join(binDir, name)
				if _, err := os.Lstat(dst); err == nil {
					continue
				}
				src := filepath.Join(d, name)
				info, err := os.Stat(src)
				if err != nil || info.IsDir() || info.Mode()&0o111 == 0 {
					continue
				}
				_ = os.Symlink(src, dst)
			}
		}
		return binDir
	}

	// 1. jq-only fallback (no go in PATH, jq present)
	if _, err := exec.LookPath("jq"); err == nil {
		jqOnlyPath := buildFilteredPath("bin-jq-only", regexp.MustCompile(`^(go|mise)$`))
		rJq := runOpenSh(t, "", map[string]string{"PATH": jqOnlyPath}, "--print", jsonPath)
		if rJq.code != 0 || !bytes.Equal(decodePayload(t, rJq.stdout), wantBytes) {
			t.Fatalf("jq-only fallback failed: code=%d err=%s", rJq.code, rJq.stderr)
		}
		emptyPath := filepath.Join(tmp, "empty.json")
		if err := os.WriteFile(emptyPath, nil, 0o600); err != nil {
			t.Fatal(err)
		}
		rJqEmpty := runOpenSh(t, "", map[string]string{"PATH": jqOnlyPath}, "--print", emptyPath)
		if rJqEmpty.code != 1 {
			t.Fatalf("jq-only should reject empty file, got %d", rJqEmpty.code)
		}
	}

	// 2. Neither go nor jq nor nix in standalone copy -> appropriate guidance with/without nix/flake.nix
	noToolsPath := buildFilteredPath("bin-no-tools", regexp.MustCompile(`^(go|jq|mise|nix)$`))
	openSrc, err := os.ReadFile(filepath.Join(scriptsDir(t), "open.sh"))
	if err != nil {
		t.Fatal(err)
	}
	for _, withFlake := range []bool{false, true} {
		repoDir := filepath.Join(tmp, fmt.Sprintf("copy-%v", withFlake))
		copyScripts := filepath.Join(repoDir, "skills", "pjp-diagram-pjpd", "scripts")
		if err := os.MkdirAll(copyScripts, 0o755); err != nil {
			t.Fatal(err)
		}
		copiedOpen := filepath.Join(copyScripts, "open.sh")
		if err := os.WriteFile(copiedOpen, openSrc, 0o755); err != nil {
			t.Fatal(err)
		}
		if withFlake {
			if err := os.MkdirAll(filepath.Join(repoDir, "nix"), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(repoDir, "nix", "flake.nix"), []byte("{}\n"), 0o600); err != nil {
				t.Fatal(err)
			}
		}
		cmd := exec.Command(bash, copiedOpen, "--print", jsonPath)
		cmd.Env = cleanEnv(map[string]string{"PATH": noToolsPath})
		var errBuf bytes.Buffer
		cmd.Stderr = &errBuf
		err := cmd.Run()
		if err == nil {
			t.Fatalf("withFlake=%v expected failure without tools", withFlake)
		}
		stderr := errBuf.String()
		if !strings.Contains(stderr, "go か jq を入れてください") {
			t.Fatalf("withFlake=%v missing guidance: %s", withFlake, stderr)
		}
		if withFlake && !strings.Contains(stderr, "devShell へ入り直します") {
			t.Fatalf("expected devShell hint when flake exists: %s", stderr)
		}
		if !withFlake && strings.Contains(stderr, "nix") {
			t.Fatalf("unexpected nix mention without flake: %s", stderr)
		}
	}

	// 3. Real repo nix/ devShell re-exec when go, jq, and mise are absent from PATH (if nix and ../../../nix/flake.nix exist)
	repoFlake := filepath.Join(scriptsDir(t), "..", "..", "..", "nix", "flake.nix")
	if _, err := os.Stat(repoFlake); err == nil {
		if _, nixErr := exec.LookPath("nix"); nixErr == nil {
			nixOnlyPath := buildFilteredPath("bin-nix-only", regexp.MustCompile(`^(go|jq|mise)$`))
			rNix := runOpenSh(t, "", map[string]string{"PATH": nixOnlyPath}, "--print", jsonPath)
			if rNix.code != 0 || !bytes.Equal(decodePayload(t, rNix.stdout), wantBytes) {
				t.Fatalf("nix develop fallback failed: code=%d err=%s", rNix.code, rNix.stderr)
			}
		}
	}
}

func TestEditorDocsAndOpenPs1Encoding(t *testing.T) {
	t.Parallel()
	sDir := scriptsDir(t)
	skillDir := filepath.Dir(sDir)

	// open.ps1 UTF-8 BOM & Alt+N text
	ps1Raw, err := os.ReadFile(filepath.Join(sDir, "open.ps1"))
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.HasPrefix(ps1Raw, []byte{0xEF, 0xBB, 0xBF}) {
		t.Fatal("open.ps1 must have UTF-8 BOM for Windows PowerShell 5.1")
	}
	if !utf8.Valid(ps1Raw[3:]) {
		t.Fatal("open.ps1 body is not valid UTF-8")
	}
	if !strings.Contains(string(ps1Raw[3:]), "Alt+N (「ファイル名」の欄に移る) → Ctrl+V → Enter") {
		t.Fatal("open.ps1 missing Alt+N instruction")
	}
	if strings.Contains(string(ps1Raw[3:]), "UserChoice") {
		t.Fatal("open.ps1 must not read UserChoice registry directly; use AssocQueryStringW")
	}
	if !strings.Contains(string(ps1Raw[3:]), "AssocQueryStringW") || !strings.Contains(string(ps1Raw[3:]), "shlwapi.dll") {
		t.Fatal("open.ps1 must query default browser via AssocQueryStringW in shlwapi.dll")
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
}

func TestOpenPs1Parity(t *testing.T) {
	t.Parallel()
	requirePwsh(t)
	requireBash(t)

	tmp := t.TempDir()
	jsonPath := writeDefaultDiagram(t, tmp)
	wantBytes, err := os.ReadFile(jsonPath)
	if err != nil {
		t.Fatal(err)
	}

	rPrint := runOpenPs1(t, nil, "-Print", "-Lang", "en", jsonPath)
	if rPrint.code != 0 || !strings.HasPrefix(strings.TrimSpace(rPrint.stdout), baseEditorURL+"?lang=en#load=") {
		t.Fatalf("open.ps1 -Print failed: %v", rPrint)
	}
	if !bytes.Equal(decodePayload(t, rPrint.stdout), wantBytes) {
		t.Fatal("open.ps1 payload mismatch")
	}

	rFile := runOpenPs1(t, nil, "-Print", "-MaxUrl", "10", jsonPath)
	shFile := runOpenSh(t, "", nil, "--print", "--max-url", "10", jsonPath)
	if rFile.code != 0 || strings.TrimSpace(rFile.stdout) != strings.TrimSpace(shFile.stdout) {
		t.Fatalf("open.ps1 file mode %q != open.sh %q", rFile.stdout, shFile.stdout)
	}

	for _, envVar := range []string{"PJPD_OPENER", "PJP_ARCH_EDITOR_OPENER"} {
		rNone := runOpenPs1(t, map[string]string{envVar: "none"}, jsonPath)
		lines := strings.Split(strings.TrimSpace(rNone.stdout), "\n")
		if rNone.code != 0 || len(lines) < 2 || !bytes.Equal(decodePayload(t, lines[1]), wantBytes) {
			t.Fatalf("open.ps1 %s=none failed: %v", envVar, rNone)
		}
	}
}

func runPowerShellFile(t *testing.T, shellPath string, env map[string]string, scriptPath string, args ...string) cmdResult {
	t.Helper()
	cmdArgs := append([]string{"-NoProfile", "-NonInteractive", "-ExecutionPolicy", "Bypass", "-File", scriptPath}, args...)
	cmd := exec.Command(shellPath, cmdArgs...)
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
			t.Fatalf("exec %s: %v", shellPath, err)
		}
	}
	return cmdResult{code: code, stdout: outBuf.String(), stderr: errBuf.String()}
}

func TestOpenPs1Windows(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("Windows 固有の open.ps1 テストは Windows でのみ実行する")
	}
	t.Parallel()

	type shellEntry struct {
		name string
		path string
	}
	var shells []shellEntry
	for _, name := range []string{"powershell.exe", "pwsh"} {
		if p, err := exec.LookPath(name); err == nil {
			shells = append(shells, shellEntry{name: name, path: p})
		}
	}
	if len(shells) == 0 {
		t.Skip("powershell.exe も pwsh も見つからない")
	}

	openPs1 := filepath.Join(scriptsDir(t), "open.ps1")

	for _, sh := range shells {
		sh := sh
		t.Run(sh.name, func(t *testing.T) {
			t.Parallel()
			tmp := t.TempDir()
			jsonPath := writeDefaultDiagram(t, tmp)
			wantBytes, err := os.ReadFile(jsonPath)
			if err != nil {
				t.Fatal(err)
			}

			// 1. -Print / PJPD_OPENER=none はブラウザを起動せず正常終了する
			rPrint := runPowerShellFile(t, sh.path, nil, openPs1, "-Print", "-Lang", "en", jsonPath)
			if rPrint.code != 0 || !strings.HasPrefix(strings.TrimSpace(rPrint.stdout), baseEditorURL+"?lang=en#load=") {
				t.Fatalf("%s -Print failed: %v", sh.name, rPrint)
			}
			if !bytes.Equal(decodePayload(t, rPrint.stdout), wantBytes) {
				t.Fatalf("%s -Print payload mismatch", sh.name)
			}

			for _, envVar := range []string{"PJPD_OPENER", "PJP_ARCH_EDITOR_OPENER"} {
				rNone := runPowerShellFile(t, sh.path, map[string]string{envVar: "none"}, openPs1, jsonPath)
				lines := strings.Split(strings.TrimSpace(strings.ReplaceAll(rNone.stdout, "\r\n", "\n")), "\n")
				if rNone.code != 0 || len(lines) < 2 || !bytes.Equal(decodePayload(t, lines[1]), wantBytes) {
					t.Fatalf("%s %s=none failed: %v", sh.name, envVar, rNone)
				}
			}

			// 2. AST から関数定義を抽出して単体テスト (スキーム抽出・コマンドパース・AssocQueryStringW 解決)
			spacedDir := filepath.Join(tmp, "Program Files", "Dummy Browser")
			if err := os.MkdirAll(spacedDir, 0o755); err != nil {
				t.Fatal(err)
			}
			spacedExe := filepath.Join(spacedDir, "browser.exe")
			if err := os.WriteFile(spacedExe, []byte("MZ"), 0o600); err != nil {
				t.Fatal(err)
			}
			plainDir := filepath.Join(tmp, "PlainBrowser")
			if err := os.MkdirAll(plainDir, 0o755); err != nil {
				t.Fatal(err)
			}
			plainExe := filepath.Join(plainDir, "app.exe")
			if err := os.WriteFile(plainExe, []byte("MZ"), 0o600); err != nil {
				t.Fatal(err)
			}
			batPath := filepath.Join(plainDir, "not-exe.bat")
			if err := os.WriteFile(batPath, []byte("@echo off\r\n"), 0o600); err != nil {
				t.Fatal(err)
			}

			psSingleQuote := func(s string) string {
				return "'" + strings.ReplaceAll(s, "'", "''") + "'"
			}
			harness := filepath.Join(tmp, "test_helpers.ps1")
			harnessBody := fmt.Sprintf(`$ErrorActionPreference = 'Stop'
$tokens = $null
$errors = $null
$ast = [System.Management.Automation.Language.Parser]::ParseFile(%s, [ref]$tokens, [ref]$errors)
if ($errors -and $errors.Count -gt 0) {
  throw "Parse errors: $($errors | Out-String)"
}
$wanted = @('Get-UrlScheme', 'Initialize-PjpdLauncher', 'Resolve-BrowserCommand', 'Get-DefaultBrowser')
$funcs = $ast.FindAll({ param($n) $n -is [System.Management.Automation.Language.FunctionDefinitionAst] -and ($wanted -contains $n.Name) }, $true)
if ($funcs.Count -ne $wanted.Count) {
  throw "Expected $($wanted.Count) helper functions, found $($funcs.Count)"
}
foreach ($f in $funcs) {
  . ([scriptblock]::Create($f.Extent.Text))
}

function Assert-Eq($Actual, $Expected, [string]$Label) {
  if ($Actual -ne $Expected) {
    throw "Assertion failed ($Label): got '$Actual', want '$Expected'"
  }
}

# Get-UrlScheme
Assert-Eq (Get-UrlScheme 'https://pollenjp.github.io/pjpd/') 'https' 'https url'
Assert-Eq (Get-UrlScheme 'http://127.0.0.1:8000/index.html') 'http' 'http url'
Assert-Eq (Get-UrlScheme 'HTTP://EXAMPLE.COM/path') 'http' 'uppercase http'
Assert-Eq (Get-UrlScheme 'file:///C:/example.html') 'https' 'file fallback'
Assert-Eq (Get-UrlScheme 'not-a-valid-url') 'https' 'invalid fallback'
Assert-Eq (Get-UrlScheme '') 'https' 'empty fallback'

# Resolve-BrowserCommand
$spacedExe = %s
$plainExe = %s
$batPath = %s

$r1 = Resolve-BrowserCommand ('"' + $spacedExe + '" --single-argument %%1')
Assert-Eq $r1.Exe $spacedExe 'quoted exe'
Assert-Eq $r1.ArgsTemplate '--single-argument %%1' 'quoted args'

$r2 = Resolve-BrowserCommand ('"' + $spacedExe + '" --flag %%* %%L')
Assert-Eq $r2.Exe $spacedExe 'replace %%* and %%L exe'
Assert-Eq $r2.ArgsTemplate '--flag  %%1' 'replace %%* and %%L args'

$r3 = Resolve-BrowserCommand ($plainExe + ' %%l')
Assert-Eq $r3.Exe $plainExe 'unquoted exe'
Assert-Eq $r3.ArgsTemplate '%%1' 'replace %%l'

$r4 = Resolve-BrowserCommand $plainExe
Assert-Eq $r4.Exe $plainExe 'no args exe'
Assert-Eq $r4.ArgsTemplate '"%%1"' 'append %%1'

$r5 = Resolve-BrowserCommand ('"%%PJPD_TEST_BROWSER_DIR%%\browser.exe" --new-window')
Assert-Eq $r5.Exe $spacedExe 'env expanded exe'
Assert-Eq $r5.ArgsTemplate '--new-window "%%1"' 'env expanded args'

Assert-Eq (Resolve-BrowserCommand '') $null 'empty cmd'
Assert-Eq (Resolve-BrowserCommand ('"' + $spacedExe)) $null 'unclosed quote'
Assert-Eq (Resolve-BrowserCommand ('"' + $batPath + '" %%1')) $null 'non-exe rejected'
Assert-Eq (Resolve-BrowserCommand '"C:\nonexistent\pjpd-missing-browser.exe" %%1') $null 'missing exe rejected'

# AssocQueryStringW via Get-DefaultBrowser (ブラウザは起動しない)
Assert-Eq (Get-DefaultBrowser 'nonexistent-scheme-pjpd-test') $null 'unknown scheme returns null'
foreach ($scheme in @('http', 'https')) {
  $b = Get-DefaultBrowser $scheme
  if ($null -ne $b) {
    if (-not $b.Exe.ToLowerInvariant().EndsWith('.exe')) {
      throw "Resolved $scheme browser is not .exe: $($b.Exe)"
    }
    if (-not (Test-Path -LiteralPath $b.Exe -PathType Leaf)) {
      throw "Resolved $scheme browser does not exist: $($b.Exe)"
    }
    if (-not $b.ArgsTemplate.Contains('%%1')) {
      throw "Resolved $scheme browser missing %%1: $($b.ArgsTemplate)"
    }
  }
}
Write-Output 'OK'
`, psSingleQuote(openPs1), psSingleQuote(spacedExe), psSingleQuote(plainExe), psSingleQuote(batPath))
			// Write harness with UTF-8 BOM for Windows PowerShell 5.1
			harnessBytes := append([]byte{0xEF, 0xBB, 0xBF}, []byte(harnessBody)...)
			if err := os.WriteFile(harness, harnessBytes, 0o600); err != nil {
				t.Fatal(err)
			}

			rHarness := runPowerShellFile(t, sh.path, map[string]string{"PJPD_TEST_BROWSER_DIR": spacedDir}, harness)
			if rHarness.code != 0 || strings.TrimSpace(rHarness.stdout) != "OK" {
				t.Fatalf("%s helper tests failed: code=%d out=%q err=%q", sh.name, rHarness.code, rHarness.stdout, rHarness.stderr)
			}
		})
	}
}
