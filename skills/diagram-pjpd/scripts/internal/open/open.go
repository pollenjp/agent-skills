// Package open は構成図 JSON を検証し、読み込んだ状態の公開エディタ (pJPD) をブラウザで開く。
//
// URL の形 (エディタとの約束。変えるときは pollenjp/pjpd の側と揃える):
//   - <base>?lang=ja#load=<payload>  payload = JSON ファイルのバイト列を gzip し、base64url (詰め物なし) にしたもの
//   - <base>?lang=ja#file=<パス>     #load= の URL が上限を超えたときの保険 (encodeURIComponent した絶対パス)
//   - どちらの後ろにも &step=<N> を付けられる (--step)
package open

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
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"unicode/utf8"
)

const (
	// DefaultBaseURL は既定のエディタ URL。
	DefaultBaseURL = "https://pollenjp.github.io/pjpd/"
	// DefaultMaxURL は #load= の URL の長さの上限の既定値 (Windows CreateProcess の 32,767 字に収まる値)。
	DefaultMaxURL = 32000
	// ShellExecuteMaxURL は Windows で既定ブラウザの exe を引けず ShellExecute へフォールバックするときの上限。
	ShellExecuteMaxURL = 2000
	// URLHeadLen は開いた後に stdout へ出す URL の先頭字数。
	URLHeadLen = 100
)

var (
	utf8BOM    = []byte{0xEF, 0xBB, 0xBF}
	stepRe     = regexp.MustCompile(`^(0|[1-9][0-9]{0,8})$`)
	maxURLRe   = regexp.MustCompile(`^[1-9][0-9]*$`)
	wslCacheRe = regexp.MustCompile(`[\\/]\.cache[\\/]pjp-diagram-pjpd[\\/]`)
)

// Options は CLI 引数をパースした結果。
type Options struct {
	Lang        string
	Step        int
	StepRaw     string
	StepGiven   bool
	PrintOnly   bool
	BaseURL     string
	MaxURL      int
	MaxURLGiven bool
	JSONPath    string
	Help        bool
}

// BrowserCommand は Windows の既定ブラウザ解決結果。
type BrowserCommand struct {
	Exe          string
	ArgsTemplate string
}

// Deps は OS 固有処理や外部コマンド呼び出しを差し替えるための依存集合 (テスト用)。
type Deps struct {
	GOOS            string
	Getenv          func(string) string
	Getwd           func() (string, error)
	Hostname        func() (string, error)
	LookPath        func(string) (string, error)
	IsWSL           func() bool
	WSLPathWin      func(string) (string, error)
	WSLOpen         func(opts Options, absPath string, stdout, stderr io.Writer) int
	OpenXDG         func(targetURL string) error
	OpenMac         func(targetURL string) error
	CopyClipboard   func(text string) bool
	DefaultBrowser  func(scheme string) *BrowserCommand
	StartDetached   func(exe, args string) error
	OpenShell       func(targetURL string) error
	JSONFormatDoc   func() string
	ExpandWinEnv    func(string) string
	StatRegularFile func(string) bool
}

// DefaultDeps は実環境向けの依存集合を返す。
func DefaultDeps() Deps {
	return Deps{
		GOOS:            runtime.GOOS,
		Getenv:          os.Getenv,
		Getwd:           os.Getwd,
		Hostname:        os.Hostname,
		LookPath:        defaultLookPath,
		IsWSL:           defaultIsWSL,
		WSLPathWin:      defaultWSLPathWin,
		WSLOpen:         defaultWSLOpen,
		OpenXDG:         defaultOpenXDG,
		OpenMac:         defaultOpenMac,
		CopyClipboard:   defaultCopyClipboard,
		DefaultBrowser:  defaultBrowser,
		StartDetached:   defaultStartDetached,
		OpenShell:       defaultOpenShell,
		JSONFormatDoc:   JSONFormatDoc,
		ExpandWinEnv:    defaultExpandWinEnv,
		StatRegularFile: defaultStatRegularFile,
	}
}

func defaultStatRegularFile(p string) bool {
	info, err := os.Stat(p)
	return err == nil && !info.IsDir()
}

// JSONFormatDoc は、図の JSON の形を書いた references/json-format.md のパスを返す。
func JSONFormatDoc() string {
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		return "references/json-format.md"
	}
	// internal/open/open.go -> scripts -> skill root -> references/json-format.md
	skillDir := filepath.Dir(filepath.Dir(filepath.Dir(filepath.Dir(file))))
	refDir := filepath.Join(skillDir, "references")
	if resolved, err := filepath.EvalSymlinks(refDir); err == nil {
		refDir = resolved
	}
	return filepath.Join(refDir, "json-format.md")
}

// Usage は使い方の 1 行を返す。
func Usage() string {
	return "go -C <skill>/scripts tool open [--lang ja|en] [--step <N>] [--print] [--base-url <URL>] [--max-url <字数>] <図>.pjpd.json"
}

// ParseArgs は CLI 引数をパース・検証する。
func ParseArgs(args []string) (Options, error) {
	opts := Options{
		Lang:    "ja",
		BaseURL: DefaultBaseURL,
	}

	i := 0
	for i < len(args) {
		a := args[i]
		switch {
		case a == "--lang":
			if i+1 >= len(args) {
				return opts, errors.New("--lang に値がありません")
			}
			opts.Lang = args[i+1]
			i += 2
		case strings.HasPrefix(a, "--lang="):
			opts.Lang = strings.TrimPrefix(a, "--lang=")
			i++
		case a == "--step":
			if i+1 >= len(args) {
				return opts, errors.New("--step に値がありません")
			}
			opts.StepRaw = args[i+1]
			opts.StepGiven = true
			i += 2
		case strings.HasPrefix(a, "--step="):
			opts.StepRaw = strings.TrimPrefix(a, "--step=")
			opts.StepGiven = true
			i++
		case a == "--print":
			opts.PrintOnly = true
			i++
		case a == "--base-url":
			if i+1 >= len(args) {
				return opts, errors.New("--base-url に値がありません")
			}
			opts.BaseURL = args[i+1]
			i += 2
		case strings.HasPrefix(a, "--base-url="):
			opts.BaseURL = strings.TrimPrefix(a, "--base-url=")
			i++
		case a == "--max-url":
			if i+1 >= len(args) {
				return opts, errors.New("--max-url に値がありません")
			}
			maxRaw := args[i+1]
			if !maxURLRe.MatchString(maxRaw) {
				return opts, fmt.Errorf("--max-url は正の整数です: %s", maxRaw)
			}
			n, err := strconv.Atoi(maxRaw)
			if err != nil || n <= 0 {
				return opts, fmt.Errorf("--max-url は正の整数です: %s", maxRaw)
			}
			opts.MaxURL = n
			opts.MaxURLGiven = true
			i += 2
		case strings.HasPrefix(a, "--max-url="):
			maxRaw := strings.TrimPrefix(a, "--max-url=")
			if !maxURLRe.MatchString(maxRaw) {
				return opts, fmt.Errorf("--max-url は正の整数です: %s", maxRaw)
			}
			n, err := strconv.Atoi(maxRaw)
			if err != nil || n <= 0 {
				return opts, fmt.Errorf("--max-url は正の整数です: %s", maxRaw)
			}
			opts.MaxURL = n
			opts.MaxURLGiven = true
			i++
		case a == "-h" || a == "--help":
			opts.Help = true
			return opts, nil
		case a == "--":
			i++
			rest := args[i:]
			if len(rest) > 0 {
				if opts.JSONPath != "" || len(rest) != 1 {
					return opts, errors.New("図の JSON は 1 つだけ渡してください")
				}
				opts.JSONPath = rest[0]
			}
			i = len(args)
		case strings.HasPrefix(a, "-"):
			return opts, fmt.Errorf("知らないオプションです: %s", a)
		default:
			if opts.JSONPath != "" {
				return opts, fmt.Errorf("図の JSON は 1 つだけ渡してください: %s と %s", opts.JSONPath, a)
			}
			opts.JSONPath = a
			i++
		}
	}

	if opts.JSONPath == "" {
		return opts, errors.New("図の JSON のパスを渡してください")
	}
	if opts.Lang != "ja" && opts.Lang != "en" {
		return opts, fmt.Errorf("--lang は ja か en です: %s", opts.Lang)
	}
	if opts.StepGiven {
		if !stepRe.MatchString(opts.StepRaw) {
			return opts, fmt.Errorf("--step は 0 以上の整数です: %s", opts.StepRaw)
		}
		n, err := strconv.Atoi(opts.StepRaw)
		if err != nil {
			return opts, fmt.Errorf("--step は 0 以上の整数です: %s", opts.StepRaw)
		}
		opts.Step = n
	}
	if !opts.MaxURLGiven {
		opts.MaxURL = DefaultMaxURL
	}
	return opts, nil
}

// InspectJSON は UTF-8 (BOM 可) の単一 JSON として読めるかを確かめ、トップの editor の有無と steps の長さを返す。
func InspectJSON(raw []byte) (hasEditor bool, nSteps int, err error) {
	raw = bytes.TrimPrefix(raw, utf8BOM)
	if !utf8.Valid(raw) {
		return false, 0, errors.New("invalid UTF-8 encoding")
	}
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 {
		return false, 0, errors.New("empty JSON input")
	}

	dec := json.NewDecoder(bytes.NewReader(trimmed))
	dec.UseNumber()
	var top any
	if err := dec.Decode(&top); err != nil {
		return false, 0, err
	}
	var extra any
	if err := dec.Decode(&extra); !errors.Is(err, io.EOF) {
		if err == nil {
			return false, 0, errors.New("extra data after top-level JSON value")
		}
		return false, 0, err
	}

	obj, ok := top.(map[string]any)
	if !ok {
		return false, 0, nil
	}
	_, hasEditor = obj["editor"]
	if stepsVal, exists := obj["steps"]; exists {
		if arr, isArr := stepsVal.([]any); isArr {
			nSteps = len(arr)
		}
	}
	return hasEditor, nSteps, nil
}

// PayloadOf はバイト列を gzip (最大圧縮・タイムスタンプなし) してパディングなし base64url にする。
func PayloadOf(raw []byte) (string, error) {
	var buf bytes.Buffer
	gw, err := gzip.NewWriterLevel(&buf, gzip.BestCompression)
	if err != nil {
		return "", err
	}
	if _, err := gw.Write(raw); err != nil {
		_ = gw.Close()
		return "", err
	}
	if err := gw.Close(); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(buf.Bytes()), nil
}

// EncodeURIComponent は JavaScript の encodeURIComponent 相当 (A-Za-z0-9-_.~ 以外を UTF-8 バイトごとに %XX) にする。
func EncodeURIComponent(s string) string {
	var b strings.Builder
	b.Grow(len(s))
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

// FormatCount は非負整数を 3 桁ごとにカンマ区切りにする。
func FormatCount(n int) string {
	s := strconv.Itoa(n)
	if len(s) <= 3 {
		return s
	}
	var out strings.Builder
	rem := len(s) % 3
	if rem == 0 {
		rem = 3
	}
	out.WriteString(s[:rem])
	for i := rem; i < len(s); i += 3 {
		out.WriteByte(',')
		out.WriteString(s[i : i+3])
	}
	return out.String()
}

// URLScheme は URL のスキームが http または https なら小文字で返し、それ以外は https を返す。
func URLScheme(rawURL string) string {
	if rawURL == "" {
		return "https"
	}
	u, err := url.Parse(rawURL)
	if err != nil || !u.IsAbs() {
		return "https"
	}
	scheme := strings.ToLower(u.Scheme)
	if scheme == "http" || scheme == "https" {
		return scheme
	}
	return "https"
}

// ResolveBrowserCommand は Windows の AssocQueryStringW が返すコマンド行から exe パスと引数テンプレートを解く。
func ResolveBrowserCommand(commandLine string, expandEnv func(string) string, fileExists func(string) bool) *BrowserCommand {
	cmd := strings.TrimSpace(commandLine)
	if cmd == "" {
		return nil
	}
	var exe, rest string
	if strings.HasPrefix(cmd, `"`) {
		end := strings.Index(cmd[1:], `"`)
		if end < 0 {
			return nil
		}
		exe = cmd[1 : 1+end]
		rest = strings.TrimSpace(cmd[2+end:])
	} else {
		if sp := strings.IndexByte(cmd, ' '); sp < 0 {
			exe = cmd
			rest = ""
		} else {
			exe = cmd[:sp]
			rest = strings.TrimSpace(cmd[sp+1:])
		}
	}
	if expandEnv != nil {
		exe = expandEnv(exe)
	}
	if !strings.HasSuffix(strings.ToLower(exe), ".exe") {
		return nil
	}
	if fileExists != nil && !fileExists(exe) {
		return nil
	}
	rest = strings.ReplaceAll(rest, "%*", "")
	rest = strings.ReplaceAll(rest, "%L", "%1")
	rest = strings.ReplaceAll(rest, "%l", "%1")
	rest = strings.TrimSpace(rest)
	if !strings.Contains(rest, "%1") {
		rest = strings.TrimSpace(rest + ` "%1"`)
	}
	return &BrowserCommand{
		Exe:          exe,
		ArgsTemplate: rest,
	}
}

// ResolveInputPath は、引数の図のパスを、symlink を解いた絶対パスにする。図のファイルが無ければ誤り。
func ResolveInputPath(jsonPath string, getenv func(string) string) (string, error) {
	candidate := jsonPath
	if !filepath.IsAbs(candidate) {
		// go -C <scripts> で cwd が変わった場合でも、Unix シェルが設定した PWD に元のファイルがあれば拾う
		if info, err := os.Stat(candidate); err != nil || info.IsDir() {
			if pwd := getenv("PWD"); pwd != "" {
				alt := filepath.Join(pwd, candidate)
				if info2, err2 := os.Stat(alt); err2 == nil && !info2.IsDir() {
					candidate = alt
				}
			}
		}
	}
	info, err := os.Stat(candidate)
	if err != nil || info.IsDir() {
		return "", fmt.Errorf("図の JSON がありません: %s", jsonPath)
	}
	abs, err := filepath.Abs(candidate)
	if err != nil {
		return "", err
	}
	if resolved, err := filepath.EvalSymlinks(abs); err == nil {
		return resolved, nil
	}
	return abs, nil
}

// MissingEditorNote は、図のトップに editor が無いことを知らせる文。
func MissingEditorNote(absPath, formatDoc string) string {
	return fmt.Sprintf(`%s のトップに editor がありません。先頭に "editor": {"name": "pJPD", "url": "https://github.com/pollenjp/pjpd", "license": "MIT"} を足してください (%s の「editor」)`, absPath, formatDoc)
}

func detectOpener(opts Options, d Deps) (opener string, browser *BrowserCommand) {
	if opts.PrintOnly {
		return "print", nil
	}
	override := d.Getenv("PJPD_OPENER")
	if override == "" {
		override = d.Getenv("PJP_ARCH_EDITOR_OPENER")
	}
	if override != "" {
		if d.GOOS == "windows" && override == "exe" {
			browser = d.DefaultBrowser(URLScheme(opts.BaseURL))
		}
		return override, browser
	}

	if d.GOOS == "windows" {
		browser = d.DefaultBrowser(URLScheme(opts.BaseURL))
		if browser != nil {
			return "exe", browser
		}
		return "shell", nil
	}

	if d.IsWSL() {
		if _, err1 := d.LookPath("wslpath"); err1 == nil {
			if _, err2 := d.LookPath("go"); err2 == nil {
				return "wsl", nil
			}
		}
	}
	if d.GOOS == "darwin" {
		return "mac", nil
	}
	if d.Getenv("DISPLAY") != "" || d.Getenv("WAYLAND_DISPLAY") != "" {
		if _, err := d.LookPath("xdg-open"); err == nil {
			return "xdg", nil
		}
	}
	return "none", nil
}

func checkSaveRoot(absPath string, d Deps, stderr io.Writer) {
	if d.GOOS == "windows" {
		localAppData := d.Getenv("LOCALAPPDATA")
		var saveRoot string
		if localAppData != "" {
			saveRoot = filepath.Join(localAppData, "pjp-diagram-pjpd")
		}
		inSaveRoot := wslCacheRe.MatchString(absPath)
		if !inSaveRoot && saveRoot != "" {
			prefix := strings.TrimRight(saveRoot, `\/`) + string(os.PathSeparator)
			if len(absPath) >= len(prefix) && strings.EqualFold(absPath[:len(prefix)], prefix) {
				inSaveRoot = true
			}
		}
		if !inSaveRoot {
			shown := `%LOCALAPPDATA%\pjp-diagram-pjpd\<id>\<id>.pjpd.json`
			if saveRoot != "" {
				shown = saveRoot + `\<id>\<id>.pjpd.json`
			}
			_, _ = fmt.Fprintf(stderr, "open: 注意: %s は保存先 (%s) の外にあります。開いた後も、元の JSON を保存先に置いてください (URL はブラウザの履歴にしか残らない)\n", absPath, shown)
		}
		return
	}

	home := d.Getenv("HOME")
	saveRoot := filepath.Join(home, ".cache", "pjp-diagram-pjpd")
	saveRootReal := saveRoot
	if resolved, err := filepath.EvalSymlinks(saveRoot); err == nil {
		saveRootReal = resolved
	}
	sep := string(os.PathSeparator)
	inSave := strings.HasPrefix(absPath, saveRoot+sep) || strings.HasPrefix(absPath, saveRootReal+sep)
	if !inSave {
		_, _ = fmt.Fprintf(stderr, "open: 注意: %s は保存先 (%s/<id>/<id>.pjpd.json) の外にあります。開いた後も、元の JSON を保存先に置いてください (URL はブラウザの履歴にしか残らない)\n", absPath, saveRoot)
	}
}

func writeURLSummary(stdout io.Writer, targetURL string) {
	if len(targetURL) > URLHeadLen {
		_, _ = fmt.Fprintf(stdout, "URL: %s… (全 %s 字。全体は --print で出る)\n", targetURL[:URLHeadLen], FormatCount(len(targetURL)))
	} else {
		_, _ = fmt.Fprintf(stdout, "URL: %s\n", targetURL)
	}
}

func fileStepsText(opener string, goos string) string {
	if goos == "windows" {
		return "ブラウザに出る帯の「このファイルを読む」のボタンを押し、開いたファイル選択で Alt+N (「ファイル名」の欄に移る) → Ctrl+V → Enter を押してください。"
	}
	if opener == "mac" {
		return "ブラウザに出る帯の「このファイルを読む」のボタンを押し、開いたファイル選択で Cmd+Shift+G (場所の欄に移る) → Cmd+V → Enter を押してください。"
	}
	return "ブラウザに出る帯の「このファイルを読む」のボタンを押し、開いたファイル選択で Ctrl+L (場所の欄に移る) → Ctrl+V → Enter を押してください。"
}

// Run は CLI 全体のエントリポイント。終了コードを返す。
func Run(args []string, stdout, stderr io.Writer, d Deps) int {
	opts, err := ParseArgs(args)
	if err != nil {
		_, _ = fmt.Fprintf(stderr, "open: %s\n%s\n", err.Error(), Usage())
		return 2
	}
	if opts.Help {
		_, _ = fmt.Fprintln(stdout, Usage())
		return 0
	}

	absPath, err := ResolveInputPath(opts.JSONPath, d.Getenv)
	if err != nil {
		_, _ = fmt.Fprintf(stderr, "open: %s\n", err.Error())
		return 1
	}

	raw, err := os.ReadFile(absPath)
	if err != nil {
		_, _ = fmt.Fprintf(stderr, "open: 図の JSON を読めません: %s (%v)\n", opts.JSONPath, err)
		return 1
	}

	hasEditor, nSteps, err := InspectJSON(raw)
	if err != nil {
		_, _ = fmt.Fprintf(stderr, "open: JSON として読めないので開きません: %s\n%s\n", opts.JSONPath, err.Error())
		return 1
	}

	if opts.StepGiven && opts.Step > nSteps {
		if nSteps == 0 {
			_, _ = fmt.Fprintf(stderr, "open: --step %d は使えません。この図には手順 (steps) がありません: %s\n%s\n", opts.Step, opts.JSONPath, Usage())
		} else {
			_, _ = fmt.Fprintf(stderr, "open: --step %d は使えません。0 (全体) から %d (手順の数) までにしてください: %s\n%s\n", opts.Step, nSteps, opts.JSONPath, Usage())
		}
		return 2
	}

	opener, browser := detectOpener(opts, d)
	if d.GOOS == "windows" {
		switch opener {
		case "print", "none", "exe", "shell":
		default:
			_, _ = fmt.Fprintf(stderr, "open: 知らない開き方です (PJPD_OPENER): %s\n", opener)
			return 2
		}
	} else {
		switch opener {
		case "print", "none", "xdg", "mac", "wsl":
		default:
			_, _ = fmt.Fprintf(stderr, "open: 知らない開き方です (PJPD_OPENER): %s\n", opener)
			return 2
		}
	}

	// WSL は Windows 側バイナリに開くところ (AssocQueryStringW・CreateProcessW・クリップボード・注意表示) を任せる
	if opener == "wsl" {
		return d.WSLOpen(opts, absPath, stdout, stderr)
	}

	if !hasEditor {
		_, _ = fmt.Fprintf(stderr, "open: 注意: %s\n", MissingEditorNote(absPath, d.JSONFormatDoc()))
	}
	checkSaveRoot(absPath, d, stderr)

	var pageURL string
	if strings.Contains(opts.BaseURL, "?") {
		pageURL = opts.BaseURL + "&lang=" + opts.Lang
	} else {
		pageURL = opts.BaseURL + "?lang=" + opts.Lang
	}

	stepPart := ""
	if opts.StepGiven {
		stepPart = "&step=" + opts.StepRaw
	}

	payload, err := PayloadOf(raw)
	if err != nil {
		_, _ = fmt.Fprintf(stderr, "open: JSON の圧縮に失敗しました: %v\n", err)
		return 1
	}
	loadURL := pageURL + "#load=" + payload + stepPart

	limit := opts.MaxURL
	if !opts.MaxURLGiven {
		switch opener {
		case "exe":
			if browser != nil {
				// コマンド行 = "<exe>" <引数の雛形の %1 を URL に替えたもの>。終わりの NUL と余白の分も引く
				overhead := len(browser.Exe) + 3 + len(browser.ArgsTemplate) - 2
				calc := 32767 - 1 - overhead - 64
				if calc < limit {
					limit = calc
				}
				if limit < 1 {
					limit = 1
				}
			}
		case "shell":
			limit = ShellExecuteMaxURL
		default:
			limit = DefaultMaxURL
		}
	}

	urlPath := absPath
	if opener == "print" && d.GOOS != "windows" && d.IsWSL() {
		if _, err := d.LookPath("wslpath"); err == nil {
			if winPath, err := d.WSLPathWin(absPath); err == nil && winPath != "" {
				urlPath = winPath
			}
		}
	}

	var mode, targetURL, why string
	if len(loadURL) <= limit {
		mode = "load"
		targetURL = loadURL
		why = fmt.Sprintf("URL %s 字 ≦ 上限 %s 字", FormatCount(len(loadURL)), FormatCount(limit))
	} else {
		mode = "file"
		targetURL = pageURL + "#file=" + EncodeURIComponent(urlPath) + stepPart
		why = fmt.Sprintf("#load= の URL が %s 字で、上限 %s 字を超えた", FormatCount(len(loadURL)), FormatCount(limit))
	}

	if opener == "print" {
		_, _ = fmt.Fprintf(stderr, "開き方: #%s= (%s)\n", mode, why)
		_, _ = fmt.Fprintln(stdout, targetURL)
		return 0
	}

	if opener == "none" {
		if d.GOOS == "windows" {
			_, _ = fmt.Fprintf(stdout, "開き方: なし (ブラウザを起こさない。ブラウザで次の URL を開いてください。%s)\n", why)
			_, _ = fmt.Fprintln(stdout, targetURL)
			return 0
		}
		if mode == "file" {
			host, _ := d.Hostname()
			_, _ = fmt.Fprintf(stdout, "開き方: なし (画面の無いマシン。%s)\n", why)
			_, _ = fmt.Fprintf(stdout, "#file= のパス (%s) はこのマシン (%s) のもので、ほかのマシンのブラウザでは選べません。\n", absPath, host)
			_, _ = fmt.Fprintln(stdout, "ブラウザの動くマシンにファイルを写し、そこで open を打ち直してください。")
			return 3
		}
		_, _ = fmt.Fprintf(stdout, "開き方: なし (画面の無いマシン。ブラウザで次の URL を開いてください。%s)\n", why)
		_, _ = fmt.Fprintln(stdout, targetURL)
		return 0
	}

	var how string
	switch opener {
	case "xdg":
		if err := d.OpenXDG(targetURL); err != nil {
			_, _ = fmt.Fprintf(stderr, "open: ブラウザを起こせなかった: %v\n", err)
			_, _ = fmt.Fprintf(stdout, "ブラウザで次の URL を開いてください:\n%s\n", targetURL)
			return 1
		}
		how = "xdg で開いた"
	case "mac":
		if err := d.OpenMac(targetURL); err != nil {
			_, _ = fmt.Fprintf(stderr, "open: ブラウザを起こせなかった: %v\n", err)
			_, _ = fmt.Fprintf(stdout, "ブラウザで次の URL を開いてください:\n%s\n", targetURL)
			return 1
		}
		how = "mac で開いた"
	case "exe":
		if browser == nil {
			_, _ = fmt.Fprintln(stderr, "open: ブラウザを起こせなかった: 既定のブラウザの exe が見つかりません")
			_, _ = fmt.Fprintf(stdout, "ブラウザで次の URL を開いてください:\n%s\n", targetURL)
			return 1
		}
		cmdArgs := strings.ReplaceAll(browser.ArgsTemplate, "%1", targetURL)
		if err := d.StartDetached(browser.Exe, cmdArgs); err != nil {
			_, _ = fmt.Fprintf(stderr, "open: ブラウザを起こせなかった: %v\n", err)
			_, _ = fmt.Fprintf(stdout, "ブラウザで次の URL を開いてください:\n%s\n", targetURL)
			return 1
		}
		how = fmt.Sprintf("既定のブラウザ (%s) を直に起こした", filepath.Base(browser.Exe))
	case "shell":
		if err := d.OpenShell(targetURL); err != nil {
			_, _ = fmt.Fprintf(stderr, "open: ブラウザを起こせなかった: %v\n", err)
			_, _ = fmt.Fprintf(stdout, "ブラウザで次の URL を開いてください:\n%s\n", targetURL)
			return 1
		}
		how = "ShellExecute で開いた"
	}

	_, _ = fmt.Fprintf(stdout, "開き方: #%s= (%s。%s)\n", mode, why, how)
	writeURLSummary(stdout, targetURL)
	if mode == "file" {
		if d.CopyClipboard(absPath) {
			_, _ = fmt.Fprintf(stdout, "パス: %s (クリップボードにも入れた)\n", absPath)
		} else {
			_, _ = fmt.Fprintf(stdout, "パス: %s\n", absPath)
		}
		_, _ = fmt.Fprintln(stdout, fileStepsText(opener, d.GOOS))
	}
	return 0
}
