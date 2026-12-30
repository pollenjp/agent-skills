// Package launch は、図の JSON を pJPD のデスクトップアプリで開き、窓の「agent に送る」を、打った agent の端末に結ぶ。
//
//	agent → 窓: 図のファイルのパス (窓は自分のファイルを見張り、書き直されたら読み直す)
//	窓 → agent: 起動のときに渡す送るコマンド。このプログラム自身の写し (bridge.go の橋) を渡す
//
// アプリの引数の約束 (変えるときは pollenjp/pjpd の側と揃える):
//
//	pjpd-app <図> [--send-label <名札>] [--send-command <プログラム> [<引数>…]]
//
// --send-command は後ろを全部取るので最後に置く。引数に {text} が無ければ、文は標準入力に来る。橋は標準入力で受ける: 引数の長さの
// 上限 (Windows のコマンドラインの 32,767 字) に当たる長い文でも、わけを言って断れる。
package launch

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf16"

	"pjp-diagram-pjpd/scripts/internal/open"
)

// minAppVersion は、「agent に送る」(--send-command) が入った最初の版。これより古いアプリは、この引数を黙って読み飛ばして、送る欄の無い
// 窓を開く。pJPD の release の番号が違ったら、ここだけを替える。
const minAppVersion = "0.3.0"

const (
	appExe = "pjpd-app.exe"
	appEnv = "PJPD_APP"
)

// 終了コード。
const (
	exitOK         = 0
	exitFailed     = 1
	exitUsage      = 2
	exitNoApp      = 3 // アプリでは開けない。図は JSON のまま渡し、ブラウザも開かない
	exitOtherAgent = 4 // もう開いている窓が、この会話には送らない
)

// ambientEnv は、そのプロセスがどの端末・どの会話の中かを表す env。窓は端末の中の物ではないので外す。
//
// HC_TERMINAL_ID が残っていると、hc は窓の文に送り手の札 (<hc from=…>) を付け、受け取った agent は、ユーザーの言葉でなくほかの agent の
// 文と読む。hc が core を選ぶ HC_SESSION・HC_SOCKET と、orca がアプリを選ぶ ORCA_USER_DATA_PATH・ORCA_ENVIRONMENT などは残す。
var ambientEnv = []string{
	"HC_TERMINAL_ID", "HC_TERMINAL_SOCKET", "HC_SCOPE",
	"ORCA_TERMINAL_HANDLE", "ORCA_PANE_KEY", "ORCA_TAB_ID", "ORCA_WORKTREE_ID", "ORCA_WORKSPACE_ID", "ORCA_AGENT_LAUNCH_TOKEN",
}

func withoutAmbient(env []string) []string {
	var kept []string
	for _, kv := range env {
		name, _, _ := strings.Cut(kv, "=")
		ambient := false
		for _, a := range ambientEnv {
			ambient = ambient || strings.EqualFold(name, a)
		}
		if !ambient {
			kept = append(kept, kv)
		}
	}
	return kept
}

// Window は、起こす窓。
type Window struct {
	App  string
	Args []string
	Env  []string
	Dir  string
}

// Deps は、OS に触る所を差し替えるための口 (試験用)。
type Deps struct {
	GOOS       string
	Environ    func() []string
	Getwd      func() (string, error)
	Executable func() (string, error)
	LookPath   func(string) (string, error)
	// AppVersion は、アプリの実行ファイルに書かれた版 (0.3.0 か 0.3.0.0 の形) を返す。
	AppVersion func(path string) (string, error)
	// Lock は、ほかの launcher と同時に動かないようにする。
	Lock func(path string) (unlock func(), err error)
	// Ancestors は、自分から上へプロセスの親子を並べる ([0] が自分)。
	Ancestors func() ([]Proc, error)
	Alive     func(Proc) bool
	// Console は、プロセスのつながっているコンソールを表す数を返す (無ければ 0)。端末の中のプロセスは、どれも同じ数になる。
	Console func(Proc) (uint32, error)
	// Watch は、procs のどれかが終わったら閉じる channel を返す。もう終わっていれば errAgentGone。
	Watch func(procs []Proc) (<-chan struct{}, error)
	// StartWindow は、窓を起こして待たずに返る。窓は、このプロセスとその親が終わっても残る。
	StartWindow func(Window) (Proc, error)
	// Run は、CLI をシェルを通さずに起こして、終わるのを待つ。
	Run func(ctx context.Context, program string, args, env []string) (output, error)
	// Contain は、このプロセスが終わるときに、起こしたものも終わるようにする (橋だけが呼ぶ)。
	Contain func() error
}

// DefaultDeps は、本物の OS に触る口を返す。
func DefaultDeps() Deps {
	d := Deps{
		GOOS:       runtime.GOOS,
		Environ:    os.Environ,
		Getwd:      os.Getwd,
		Executable: os.Executable,
		LookPath:   exec.LookPath,
		Run:        runCommand,
	}
	setPlatform(&d)
	return d
}

func runCommand(ctx context.Context, program string, args, env []string) (output, error) {
	var stdout, stderr bytes.Buffer
	cmd := exec.CommandContext(ctx, program, args...)
	cmd.Env, cmd.Stdout, cmd.Stderr = env, &stdout, &stderr
	cmd.WaitDelay = time.Second // 止めたコマンドの子が出力を握っていても、待ち続けない
	if err := cmd.Start(); err != nil {
		return output{}, &startError{err}
	}
	if err := cmd.Wait(); err != nil && ctx.Err() != nil {
		return output{}, context.Cause(ctx)
	}
	return output{stdout: stdout.Bytes(), stderr: stderr.Bytes(), code: cmd.ProcessState.ExitCode()}, nil
}

// commandLineLen は、Windows のコマンドラインにしたときの長さ。引用符と、逃がす字の分は多めに数える。
func commandLineLen(program string, args []string) int {
	n := 0
	for _, a := range append([]string{program}, args...) {
		n += len(utf16.Encode([]rune(a))) + strings.Count(a, `"`) + strings.Count(a, `\`) + 3
	}
	return n
}

func (d Deps) getenv(key string) string {
	for _, kv := range d.Environ() {
		if name, value, _ := strings.Cut(kv, "="); strings.EqualFold(name, key) {
			return value
		}
	}
	return ""
}

func (d Deps) runnerOf(cli string) runner {
	return func(ctx context.Context, args ...string) (output, error) {
		if n := commandLineLen(cli, args); n > maxCommandLine {
			return output{}, &startError{fmt.Errorf("文が長すぎる。約 %d 字あり、1 回に打てるのは約 3 万字まで。長い中身はファイルに置き、そのパスを書いて送る", n)}
		}
		return d.Run(ctx, cli, args, withoutAmbient(d.Environ()))
	}
}

type options struct {
	file      string
	app       string
	anyAppVer bool
	another   bool
	help      bool
}

// Usage は使い方。
func Usage() string {
	return "go -C <skill>/scripts tool launch [--app <pjpd-app.exe>] [--skip-version-check] [--new-window] <図>.pjpd.json"
}

func parseArgs(args []string) (options, error) {
	var o options
	setFile := func(rest ...string) error {
		if o.file != "" || len(rest) != 1 {
			return errors.New("図の JSON は 1 つだけ渡してください")
		}
		o.file = rest[0]
		return nil
	}
	for i := 0; i < len(args); i++ {
		switch a := args[i]; {
		case a == "-h" || a == "--help":
			return options{help: true}, nil
		case a == "--app":
			i++
			if i == len(args) || args[i] == "" {
				return o, errors.New("--app に値がありません")
			}
			o.app = args[i]
		case strings.HasPrefix(a, "--app="):
			o.app = strings.TrimPrefix(a, "--app=")
		case a == "--skip-version-check":
			o.anyAppVer = true
		case a == "--new-window":
			o.another = true
		case a == "--":
			if err := setFile(args[i+1:]...); err != nil {
				return o, err
			}
			i = len(args)
		case strings.HasPrefix(a, "-"):
			return o, fmt.Errorf("知らないオプションです: %s", a)
		default:
			if err := setFile(a); err != nil {
				return o, err
			}
		}
	}
	if o.file == "" {
		return o, errors.New("図の JSON のパスを渡してください")
	}
	return o, nil
}

// Run は CLI の入口。終了コードを返す。
func Run(args []string, stdin io.Reader, stdout, stderr io.Writer, d Deps) int {
	if len(args) > 0 && args[0] == bridgeCommand {
		return runBridge(args[1:], stdin, stderr, d)
	}
	say := func(format string, a ...any) { _, _ = fmt.Fprintf(stdout, format+"\n", a...) }
	warn := func(format string, a ...any) { _, _ = fmt.Fprintf(stderr, "launch: "+format+"\n", a...) }

	o, err := parseArgs(args)
	if err != nil {
		warn("%v\n%s", err, Usage())
		return exitUsage
	}
	if o.help {
		say("%s", Usage())
		return exitOK
	}
	file, err := open.ResolveInputPath(o.file, d.getenv)
	if err != nil {
		warn("%v", err)
		return exitFailed
	}
	raw, err := os.ReadFile(file)
	if err != nil {
		warn("図の JSON を読めません: %v", err)
		return exitFailed
	}
	hasEditor, _, err := open.InspectJSON(raw)
	if err != nil {
		warn("JSON として読めないので開きません: %s\n%v", file, err)
		return exitFailed
	}
	if !hasEditor {
		warn("注意: %s", open.MissingEditorNote(file, open.JSONFormatDoc()))
	}

	app, version, err := d.findApp(o)
	if err != nil {
		warn("pJPD のアプリでは開けません: %v", err)
		// 読むのは agent。コマンドだけを見て自分で打たないよう、誰が打つものかを同じ行に書く
		scripts, _ := d.Getwd()
		warn("ブラウザも開かず、JSON だけを渡してください。SKILL.md の (b) のとおり確かめてから、次の 2 つをユーザーへの返答に書きます")
		warn("JSON: %s", file)
		warn("ユーザーがブラウザで開くときに自分で打つコマンド: go -C \"%s\" tool open \"%s\"", scripts, file)
		return exitNoApp
	}

	home := d.getenv("LOCALAPPDATA")
	if home == "" {
		warn("LOCALAPPDATA がありません")
		return exitFailed
	}
	s := store{filepath.Join(home, "pjp-diagram-pjpd", ".launch")}
	if err := os.MkdirAll(s.dir, 0o700); err != nil {
		warn("控えの置き場を作れません: %v", err)
		return exitFailed
	}
	unlock, err := d.Lock(filepath.Join(s.dir, "lock"))
	if err != nil {
		warn("ほかの launcher が終わるのを待てませんでした: %v", err)
		return exitFailed
	}
	defer unlock()

	target, why := d.findTarget()
	windows, unread := s.openWindows(d.Alive)
	if !o.another {
		for _, w := range windows {
			if strings.EqualFold(w.File, file) {
				return d.reportOpen(w, target, why, say)
			}
		}
	}

	w := Window{App: app, Args: []string{file}, Env: withoutAmbient(d.Environ()), Dir: s.dir}
	rec := record{File: file, Target: target}
	if target != nil {
		self, err := d.Executable()
		if err == nil {
			rec.Bridge, err = s.installBridge(self)
		}
		if err != nil {
			warn("送るコマンドを置けません: %v", err)
			return exitFailed
		}
		w.Args = append(w.Args, "--send-label", target.Name, "--send-command", rec.Bridge)
		w.Args = append(w.Args, target.bridgeArgs()...)
	}
	if rec.Window, err = d.StartWindow(w); err != nil {
		warn("pJPD のアプリを起こせません: %v", err)
		return exitFailed
	}
	if err := s.save(rec); err != nil {
		warn("注意: 窓の控えを書けません。次に打つと、同じ図の窓がもう 1 つ開きます: %v", err)
	}
	if unread == nil {
		s.dropBridges(windows, rec.Bridge)
	}

	say("開いた: %s (pJPD %s。pid %d)", file, version, rec.Window.PID)
	if target == nil {
		say("送り先: なし (%s)。窓の「送る」は「コピー」になり、ユーザーが会話に貼る", why)
	} else {
		say("送り先: %s。窓の「送る」で書かれた文が、%s で始まる発言としてこの会話に届く", target.Name, textPrefix)
	}
	return exitOK
}

// reportOpen は、同じ図の窓 w がもう開いているときの出力。窓の送り先は、窓を閉じるまで変えられない。
func (d Deps) reportOpen(w record, target *Target, why string, say func(string, ...any)) int {
	say("もう開いている: %s (pid %d)。窓は図のファイルが変わると自分で読み直すので、新しくは起こさない", w.File, w.Window.PID)
	to := "なし (窓の「送る」は「コピー」)"
	if w.Target != nil {
		to = w.Target.Name
		if slices.ContainsFunc(w.Target.Agent, func(p Proc) bool { return !d.Alive(p) }) {
			to += "。その agent はもう終わっているので、窓からは送れない"
		}
	}
	switch {
	case target == nil:
		say("送り先: %s。この会話の端末は決まらない (%s)", to, why)
		if w.Target == nil {
			return exitOK
		}
	case w.Target.same(target):
		say("送り先: %s (この会話)", to)
		return exitOK
	default:
		say("送り先: %s。この会話 (%s) には送らない", to, target.Name)
		say("この会話に送る窓にするには、ユーザーにその窓を閉じてもらってから、もう一度打つ (閉じずにもう 1 つ開くなら --new-window)")
	}
	return exitOtherAgent
}

// findApp は、アプリの実行ファイルと版を返す。誤りは、アプリで開けないわけ (1 行)。
func (d Deps) findApp(o options) (path, version string, err error) {
	if d.GOOS != "windows" {
		return "", "", fmt.Errorf("アプリは Windows だけにあり、ここは %s", d.GOOS)
	}
	isFile := func(p string) bool {
		info, err := os.Stat(p)
		return err == nil && !info.IsDir()
	}
	named, by := o.app, "--app"
	if named == "" {
		named, by = d.getenv(appEnv), "環境変数 "+appEnv
	}
	if named != "" {
		// 指されたものが無ければ、ほかを探さない (試すつもりでないアプリが開く)
		if path, err = filepath.Abs(named); err != nil || !isFile(path) {
			return "", "", fmt.Errorf("%s の指すアプリがない: %s", by, named)
		}
	} else if path, err = d.LookPath(appExe); err != nil {
		path = filepath.Join(d.getenv("LOCALAPPDATA"), "Programs", "pJPD", appExe)
		if !isFile(path) {
			return "", "", fmt.Errorf("%s が PATH にも既定の導入先 (%s) にもない", appExe, path)
		}
	}
	version, err = d.AppVersion(path)
	if o.anyAppVer {
		if err != nil {
			version = "版は不明"
		}
		return path, version, nil
	}
	if err != nil {
		return "", "", fmt.Errorf("アプリの版を読めない: %s (%w)", path, err)
	}
	if olderThan(version, minAppVersion) {
		return "", "", fmt.Errorf("アプリが古い (%s。「agent に送る」は %s から): %s", version, minAppVersion, path)
	}
	return path, version, nil
}

// olderThan は、数を . で並べた版 a が b より前か。読めない所は 0 とみる。
func olderThan(a, b string) bool {
	x, y := strings.Split(a, "."), strings.Split(b, ".")
	for i := range max(len(x), len(y)) {
		at := func(v []string) int {
			if i >= len(v) {
				return 0
			}
			n, _ := strconv.Atoi(v[i])
			return n
		}
		if at(x) != at(y) {
			return at(x) < at(y)
		}
	}
	return false
}
