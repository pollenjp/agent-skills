// launcher の論理の試験。OS に触る所は偽物で、どの OS でも流れる。本物のプロセスの試験は e2e_windows_test.go。
package launch

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

const sampleDiagram = `{"editor": {"name": "pJPD"}, "id": "x", "title": "架空の図", "nodes": [], "edges": []}`

// world は、偽物の Windows 1 台。
type world struct {
	t        *testing.T
	env      map[string]string
	onPath   map[string]string
	version  string
	chain    []Proc
	consoles map[uint32]uint32 // pid ごとのコンソール (無ければ、どれも同じ 1)
	dead     map[uint32]bool
	terminal string // hc get の答え (空なら、よくある形)
	calls    [][]string
	started  []Window
	d        Deps
	file     string
	data     string
}

var (
	launcherProc = Proc{PID: 100, Start: 900, Name: "launch.exe"}
	toolChain    = []Proc{launcherProc, {99, 890, "go.exe"}, {98, 880, "mise.exe"}, {97, 870, "bash.exe"}}
	agentProcs   = []Proc{{10, 100, "pwsh.exe"}, {20, 200, "claude-x.exe"}, {30, 300, "claude.exe"}}
	coreProc     = Proc{PID: 5, Start: 50, Name: "herdr-core.exe"}
)

// chainOf は、下から上へ、launcher・agent のシェル・端末の中 (根が先)・端末の道具を並べる。
func chainOf(inside []Proc, above ...Proc) []Proc {
	chain := slices.Clone(toolChain)
	for i := len(inside) - 1; i >= 0; i-- {
		chain = append(chain, inside[i])
	}
	return append(chain, above...)
}

func newWorld(t *testing.T) *world {
	t.Helper()
	dir := t.TempDir()
	w := &world{
		t:       t,
		data:    filepath.Join(dir, "local"),
		file:    filepath.Join(dir, "日本 語", `図.pjpd.json`),
		env:     map[string]string{"HC_TERMINAL_ID": "t7", "HC_SESSION": "mine", "HC_SCOPE": "0-1", "PATH": "p"},
		onPath:  map[string]string{"pjpd-app.exe": filepath.Join(dir, "app", "pjpd-app.exe"), "hc.exe": `C:\tools\hc.exe`, "orca.exe": `C:\tools\orca.exe`},
		version: minAppVersion,
		chain:   chainOf(agentProcs, coreProc),
		dead:    map[uint32]bool{},
	}
	w.env["LOCALAPPDATA"] = w.data
	for _, p := range []string{w.file, w.onPath["pjpd-app.exe"], filepath.Join(dir, "self.exe")} {
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(sampleDiagram), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	resolved, err := filepath.EvalSymlinks(w.file)
	if err != nil {
		t.Fatal(err)
	}
	w.file = resolved
	w.d = Deps{
		GOOS: "windows",
		Environ: func() []string {
			var env []string
			for k, v := range w.env {
				env = append(env, k+"="+v)
			}
			return env
		},
		Getwd:      func() (string, error) { return `C:\skill\scripts`, nil },
		Executable: func() (string, error) { return filepath.Join(dir, "self.exe"), nil },
		LookPath: func(name string) (string, error) {
			if p, ok := w.onPath[name]; ok {
				return p, nil
			}
			return "", errors.New("not found")
		},
		AppVersion: func(string) (string, error) {
			if w.version == "" {
				return "", errors.New("バージョン情報がない")
			}
			return w.version, nil
		},
		Lock:      func(string) (func(), error) { return func() {}, nil },
		Ancestors: func() ([]Proc, error) { return w.chain, nil },
		Alive:     func(p Proc) bool { return !w.dead[p.PID] },
		Console: func(p Proc) (uint32, error) {
			if c, ok := w.consoles[p.PID]; ok {
				return c, nil
			}
			return 1, nil
		},
		StartWindow: func(win Window) (Proc, error) {
			w.started = append(w.started, win)
			return Proc{PID: uint32(1000 + len(w.started)), Start: 5000}, nil
		},
		Run: func(_ context.Context, program string, args, env []string) (output, error) {
			w.calls = append(w.calls, append([]string{program}, args...))
			for _, kv := range env {
				if name, _, _ := strings.Cut(kv, "="); name == "HC_TERMINAL_ID" || name == "ORCA_TERMINAL_HANDLE" {
					w.t.Errorf("CLI に %s が渡った", name)
				}
			}
			answer := w.terminal
			if answer == "" {
				answer = `{"address":"t7","pid":10,"state":"live","turn":3,"status":{"app":"claude-code","state":"working"}}`
			}
			return output{stdout: []byte(answer)}, nil
		},
	}
	return w
}

func (w *world) run(args ...string) (code int, stdout, stderr string) {
	var out, errOut bytes.Buffer
	code = Run(args, strings.NewReader(""), &out, &errOut, w.d)
	return code, out.String(), errOut.String()
}

func (w *world) mustRun(want int, args ...string) string {
	w.t.Helper()
	code, out, errOut := w.run(args...)
	if code != want {
		w.t.Fatalf("終了コード %d (%d のはず)\nstdout: %s\nstderr: %s", code, want, out, errOut)
	}
	return out + errOut
}

func contains(t *testing.T, got string, wants ...string) {
	t.Helper()
	for _, want := range wants {
		if !strings.Contains(got, want) {
			t.Errorf("%q がない:\n%s", want, got)
		}
	}
}

func TestOpensTheAppWithTheTerminalOfTheAgent(t *testing.T) {
	w := newWorld(t)
	contains(t, w.mustRun(exitOK, w.file), "開いた: "+w.file, "送り先: Claude Code (t7)")
	if len(w.started) != 1 {
		t.Fatalf("起こした窓は %d", len(w.started))
	}
	win := w.started[0]
	if win.App != w.onPath["pjpd-app.exe"] || strings.HasPrefix(w.file, win.Dir) {
		t.Errorf("app=%s dir=%s", win.App, win.Dir)
	}
	// 図、名札、送るコマンドの順。送るコマンドは後ろを全部取る
	head := []string{w.file, "--send-label", "Claude Code (t7)", "--send-command"}
	if !slices.Equal(win.Args[:4], head) {
		t.Fatalf("引数の頭: %q", win.Args)
	}
	if got, err := os.ReadFile(win.Args[4]); err != nil || string(got) != sampleDiagram {
		t.Errorf("橋が置かれていない: %s (%v)", win.Args[4], err)
	}
	target, err := parseBridgeArgs(win.Args[6:])
	if err != nil || win.Args[5] != bridgeCommand {
		t.Fatalf("橋の引数を読み戻せない: %q (%v)", win.Args[5:], err)
	}
	if target.Host != hostHerdr || target.Address != "t7" || target.Instance != "10" || target.CLI != `C:\tools\hc.exe` || !sameProcs(target.Agent, agentProcs) {
		t.Errorf("橋の送り先: %+v", target)
	}
	env := strings.Join(win.Env, "\n")
	for _, gone := range []string{"HC_TERMINAL_ID", "HC_SCOPE"} {
		if strings.Contains(env, gone) {
			t.Errorf("窓の env に %s が残っている", gone)
		}
	}
	contains(t, env, "HC_SESSION=mine", "PATH=p")
}

func TestWithoutAnAgentTheWindowHasNoSendCommand(t *testing.T) {
	orca := Proc{6, 60, "Orca.exe"}
	for name, c := range map[string]struct {
		change func(*world)
		why    string
	}{
		"端末の外":       {func(w *world) { w.chain = chainOf(agentProcs[1:]) }, "端末 t7 の中で打たれたことを確かめられない"},
		"agent がいない": {func(w *world) { w.chain = chainOf(agentProcs[:1], coreProc) }, "agent (claude・agy・codex) が動いていない"},
		"住所がない":      {func(w *world) { delete(w.env, "HC_TERMINAL_ID") }, "端末の中で動いていない"},
		"別の端末の住所":    {func(w *world) { w.terminal = `{"pid":11,"state":"live","status":{"state":"idle"}}` }, "端末 t7 の中で打たれたことを確かめられない"},
		// 端末から Start-Process などで開いた別の窓の agent。親子も env も、元の端末につながっている
		"別の窓の agent": {func(w *world) { w.consoles = map[uint32]uint32{30: 2} }, "端末 t7 から起こした別の窓にいる"},
		"窓の無い agent": {func(w *world) { w.consoles = map[uint32]uint32{30: 0, 10: 0} }, "端末 t7 から起こした別の窓にいる"},
		// 前の agent が落ちて報せが残り、今の agent は報せない
		"前の agent の報せ": {func(w *world) {
			w.chain = chainOf(append(slices.Clone(agentProcs[:2]), Proc{30, 134_429_066_652_201_295, "claude.exe"}))
			w.terminal = `{"pid":10,"state":"live","status_ms":1798433065219,"status":{"state":"idle"}}`
		}, "見分けられない"},
		"状態を報せない": {func(w *world) { w.terminal = `{"pid":10,"state":"live","status":null}` }, "見分けられない"},
		"hc がない":  {func(w *world) { delete(w.onPath, "hc.exe") }, "hc.exe が PATH にない"},
		// Orca を hc の端末から起こすと、HC_TERMINAL_ID が Orca の端末へ漏れる。外の端末へ送ってはいけない
		"漏れた HC の env": {func(w *world) {
			w.chain = chainOf([]Proc{{8, 80, "pwsh.exe"}, {30, 300, "claude.exe"}}, orca, agentProcs[0], coreProc)
		}, "ORCA_TERMINAL_HANDLE がない"},
		// その逆。hc に聞けなくても、外の Orca の端末へ送らない
		"漏れた Orca の env": {func(w *world) {
			w.chain = chainOf(agentProcs, Proc{5, 50, "hc.exe"}, Proc{4, 40, "pwsh.exe"}, orca)
			w.env["ORCA_TERMINAL_HANDLE"] = "term_1"
			delete(w.onPath, "hc.exe")
		}, "hc.exe が PATH にない"},
	} {
		t.Run(name, func(t *testing.T) {
			w := newWorld(t)
			c.change(w)
			contains(t, w.mustRun(exitOK, w.file), "送り先: なし", c.why)
			if len(w.started) != 1 || !slices.Equal(w.started[0].Args, []string{w.file}) {
				t.Errorf("起こした窓: %+v", w.started)
			}
		})
	}
}

func TestFindsTheTerminalOfOrca(t *testing.T) {
	w := newWorld(t)
	w.chain = chainOf([]Proc{{10, 100, "pwsh.exe"}, {30, 300, "agy.exe"}}, Proc{6, 60, "Orca.exe"}, Proc{5, 50, "Orca.exe"})
	delete(w.env, "HC_TERMINAL_ID")
	w.env["ORCA_TERMINAL_HANDLE"] = "term_1"
	const orcaTerminal = `{"ok":true,"result":{"terminal":{"incarnationId":%s,"agentIdentity":"antigravity","agentWait":null,"connected":true,"writable":true}}}`
	w.terminal = fmt.Sprintf(orcaTerminal, `"i-1"`)
	contains(t, w.mustRun(exitOK, w.file), "送り先: Antigravity (Orca)")
	target, err := parseBridgeArgs(w.started[0].Args[6:])
	if err != nil {
		t.Fatal(err)
	}
	if target.Host != hostOrca || target.Address != "term_1" || target.Instance != "i-1" || target.CLI != `C:\tools\orca.exe` {
		t.Errorf("橋の送り先: %+v", target)
	}
	if want := []string{`C:\tools\orca.exe`, "terminal", "show", "--terminal", "term_1", "--json"}; !slices.Equal(w.calls[0], want) {
		t.Errorf("打った orca: %q", w.calls[0])
	}
	// 中身の印が無ければ、窓を開いても、橋が端末を確かめられない
	w.terminal = fmt.Sprintf(orcaTerminal, "null")
	contains(t, w.mustRun(exitOK, "--new-window", w.file), "送り先: なし", "中身の印がない")
}

func TestTheOuterAgentOwnsTheTerminal(t *testing.T) {
	inside := append(slices.Clone(agentProcs), Proc{40, 400, "bash.exe"}, Proc{50, 500, "claude.exe"})
	if _, procs, ok := agentUnder(chainOf(inside)); !ok || !sameProcs(procs, agentProcs) {
		t.Errorf("%v %v", procs, ok)
	}
	// 起動役の名前は、agent と見分ける (codex を起こす codex-git など)
	wrapped := []Proc{{10, 100, "pwsh.exe"}, {20, 200, "codex-git.exe"}, {30, 300, "codex.exe"}}
	if name, procs, ok := agentUnder(chainOf(wrapped)); !ok || name != "Codex" || !sameProcs(procs, wrapped) {
		t.Errorf("%s %v %v", name, procs, ok)
	}
	// 端末の根がそのまま agent でもよい
	if _, procs, ok := agentUnder(chainOf(agentProcs[2:])); !ok || !sameProcs(procs, agentProcs[2:]) {
		t.Errorf("%v %v", procs, ok)
	}
}

func TestHandsOverOnlyTheJSONWhenTheAppCannotBeUsed(t *testing.T) {
	for name, c := range map[string]struct {
		change func(*world)
		args   []string
		why    string
	}{
		"Windows でない":  {func(w *world) { w.d.GOOS = "linux" }, nil, "ここは linux"},
		"アプリがない":       {func(w *world) { delete(w.onPath, "pjpd-app.exe") }, nil, filepath.Join("Programs", "pJPD", "pjpd-app.exe")},
		"古い":           {func(w *world) { w.version = "0.2.1" }, nil, "アプリが古い (0.2.1。「agent に送る」は " + minAppVersion},
		"版が分からない":      {func(w *world) { w.version = "" }, nil, "版を読めない"},
		"指したものがない":     {func(*world) {}, []string{"--app", "no-such-app.exe"}, "--app の指すアプリがない"},
		"env の指すものがない": {func(w *world) { w.env[appEnv] = "no-such-app.exe" }, nil, "環境変数 PJPD_APP の指すアプリがない"},
	} {
		t.Run(name, func(t *testing.T) {
			w := newWorld(t)
			c.change(w)
			_, _, errOut := w.run(append(c.args, w.file)...)
			w.mustRun(exitNoApp, append(c.args, w.file)...)
			contains(t, errOut, c.why, "ブラウザも開かず、JSON だけを渡して", "launch: JSON: "+w.file+"\n",
				`ユーザーがブラウザで開くときに自分で打つコマンド: go -C "C:\skill\scripts" tool open "`+w.file+`"`)
			if lines := strings.Count(errOut, "\n"); lines != 4 {
				t.Errorf("わけと案内の 4 行のはず: %q", errOut)
			}
			if len(w.started) != 0 {
				t.Error("窓を起こした")
			}
		})
	}
}

func TestFindsTheAppInOrder(t *testing.T) {
	w := newWorld(t)
	place := func(parts ...string) string {
		p := filepath.Join(append([]string{w.data}, parts...)...)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, nil, 0o600); err != nil {
			t.Fatal(err)
		}
		return p
	}
	byArg, byEnv := place("arg.exe"), place("env.exe")
	byPath, byDefault := w.onPath["pjpd-app.exe"], place("Programs", "pJPD", "pjpd-app.exe")
	w.env[appEnv] = byEnv
	check := func(want string, args ...string) {
		t.Helper()
		w.mustRun(exitOK, append(args, "--new-window", w.file)...)
		if got := w.started[len(w.started)-1].App; got != want {
			t.Errorf("起こしたアプリ: %s (%s のはず)", got, want)
		}
	}
	check(byArg, "--app", byArg)
	check(byArg, "--app="+byArg)
	check(byEnv)
	delete(w.env, appEnv)
	check(byPath)
	delete(w.onPath, "pjpd-app.exe")
	check(byDefault)
	// まだ release していないアプリを試す口
	w.version = "0.2.1"
	check(byArg, "--app", byArg, "--skip-version-check")
}

func TestStartMillis(t *testing.T) {
	// 2026-12-28 13:44:25.220 (日本時間) に起動した、本物のプロセスの値
	if got := (Proc{Start: 134_429_066_652_201_295}).startMillis(); got != 1798433065220 {
		t.Error(got)
	}
}

func TestOlderThan(t *testing.T) {
	for _, c := range []struct {
		a, b string
		want bool
	}{{"0.2.1", "0.3.0", true}, {"0.3.0", "0.3.0", false}, {"0.3.0.0", "0.3.0", false}, {"0.10.0", "0.3.0", false}, {"1.0.0", "0.3.0", false}, {"0.1.1", "0.3.0", true}} {
		if olderThan(c.a, c.b) != c.want {
			t.Errorf("olderThan(%s, %s) が %v でない", c.a, c.b, c.want)
		}
	}
}

func TestDoesNotOpenTheSameDiagramTwice(t *testing.T) {
	w := newWorld(t)
	w.mustRun(exitOK, w.file)
	contains(t, w.mustRun(exitOK, w.file), "もう開いている", "この会話")
	if len(w.started) != 1 {
		t.Fatalf("起こした窓は %d", len(w.started))
	}

	// 会話を立て直して、同じ端末に別の agent がいる
	restarted := append(slices.Clone(agentProcs[:1]), Proc{21, 800, "claude.exe"})
	w.chain = chainOf(restarted, coreProc)
	out := w.mustRun(exitOtherAgent, w.file)
	contains(t, out, "もう開いている", "この会話 (Claude Code (t7)) には送らない", "閉じてもらってから")
	if strings.Contains(out, "終わっている") {
		t.Errorf("動いている agent を終わったと言った: %s", out)
	}
	w.dead[agentProcs[2].PID] = true
	contains(t, w.mustRun(exitOtherAgent, w.file), "その agent はもう終わっている")
	// この会話の端末が分からなければ、閉じて開き直しても送り先は付かない
	delete(w.env, "HC_TERMINAL_ID")
	out = w.mustRun(exitOtherAgent, w.file)
	contains(t, out, "この会話の端末は決まらない", "端末の中で動いていない")
	if strings.Contains(out, "閉じてもらってから") {
		t.Errorf("開き直しを勧めた: %s", out)
	}
	w.env["HC_TERMINAL_ID"] = "t7"
	if len(w.started) != 1 {
		t.Fatalf("起こした窓は %d", len(w.started))
	}

	// 窓を閉じた後と、頼まれたときは開く
	contains(t, w.mustRun(exitOK, "--new-window", w.file), "開いた")
	w.dead[1001], w.dead[1002] = true, true
	contains(t, w.mustRun(exitOK, w.file), "開いた")
	if len(w.started) != 3 {
		t.Fatalf("起こした窓は %d", len(w.started))
	}
	// 閉じた窓の控えは残さない
	left, err := os.ReadDir(filepath.Join(w.data, "pjp-diagram-pjpd", ".launch", "windows"))
	if err != nil || len(left) != 1 {
		t.Errorf("控えは 1 つのはず: %v (%v)", left, err)
	}
}

func TestAWindowWithoutATargetIsNotTakenOver(t *testing.T) {
	w := newWorld(t)
	chain := w.chain
	w.chain = chainOf(agentProcs[:1])
	w.mustRun(exitOK, w.file)
	contains(t, w.mustRun(exitOK, w.file), "もう開いている", "送り先: なし", "agent (claude・agy・codex) が動いていない")
	w.chain = chain
	contains(t, w.mustRun(exitOtherAgent, w.file), "送り先: なし", "閉じてもらってから")
	if len(w.started) != 1 {
		t.Fatalf("起こした窓は %d", len(w.started))
	}
}

func TestKeepsTheBridgesOfOpenWindows(t *testing.T) {
	w := newWorld(t)
	self, _ := w.d.Executable()
	bridges := filepath.Join(w.data, "pjp-diagram-pjpd", ".launch", "bin")
	bridgeCount := func() int {
		entries, err := os.ReadDir(bridges)
		if err != nil {
			t.Fatal(err)
		}
		return len(entries)
	}
	w.mustRun(exitOK, w.file)
	first := w.started[0].Args[4]
	// skill が新しくなって橋が変わっても、開いている窓の橋は残る
	if err := os.WriteFile(self, []byte("新しい橋"), 0o600); err != nil {
		t.Fatal(err)
	}
	w.mustRun(exitOK, "--new-window", w.file)
	if _, err := os.Stat(first); err != nil || bridgeCount() != 2 || w.started[1].Args[4] == first {
		t.Fatalf("前の窓の橋: %v。橋は %d", err, bridgeCount())
	}
	w.dead[1001] = true
	w.mustRun(exitOK, "--new-window", w.file)
	if _, err := os.Stat(first); !errors.Is(err, os.ErrNotExist) || bridgeCount() != 1 {
		t.Errorf("閉じた窓の橋が残っている: %v。橋は %d", err, bridgeCount())
	}
	// 読めない控えがあれば、どの橋が要るか分からないので消さない
	if err := os.WriteFile(filepath.Join(filepath.Dir(bridges), "windows", "broken.json"), []byte("{"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(self, []byte("もっと新しい橋"), 0o600); err != nil {
		t.Fatal(err)
	}
	w.dead[1002], w.dead[1003] = true, true
	w.mustRun(exitOK, w.file)
	if bridgeCount() != 2 {
		t.Errorf("橋は %d", bridgeCount())
	}
}

func TestRejectsBadInput(t *testing.T) {
	w := newWorld(t)
	broken := filepath.Join(filepath.Dir(w.file), "broken.pjpd.json")
	if err := os.WriteFile(broken, []byte("{"), 0o600); err != nil {
		t.Fatal(err)
	}
	noEditor := filepath.Join(filepath.Dir(w.file), "no-editor.pjpd.json")
	if err := os.WriteFile(noEditor, []byte("{}"), 0o600); err != nil {
		t.Fatal(err)
	}
	contains(t, w.mustRun(exitUsage), "パスを渡してください", Usage())
	contains(t, w.mustRun(exitUsage, w.file, broken), "1 つだけ")
	contains(t, w.mustRun(exitUsage, "--wat", w.file), "知らないオプション")
	contains(t, w.mustRun(exitUsage, w.file, "--app"), "--app に値がありません")
	contains(t, w.mustRun(exitFailed, w.file+".no"), "図の JSON がありません")
	contains(t, w.mustRun(exitFailed, broken), "JSON として読めない")
	contains(t, w.mustRun(exitOK, "--help"), Usage())
	if len(w.started) != 0 {
		t.Fatal("窓を起こした")
	}
	contains(t, w.mustRun(exitOK, "--", noEditor), "注意: ", `"editor": {"name": "pJPD"`)
	// アプリで開けず、JSON だけを渡すときも知らせる (ほかに気づく所が無い)
	delete(w.onPath, "pjpd-app.exe")
	contains(t, w.mustRun(exitNoApp, noEditor), "注意: ", `"editor": {"name": "pJPD"`)
}

// 手順は、このプログラムの出す字と終了コードを見て動く。
func TestTheDocsNameWhatTheProgramUses(t *testing.T) {
	read := func(path ...string) string {
		raw, err := os.ReadFile(filepath.Join(append([]string{"..", "..", ".."}, path...)...))
		if err != nil {
			t.Fatal(err)
		}
		return string(raw)
	}
	skill := read("SKILL.md")
	contains(t, skill, `/scripts" tool launch "$env:LOCALAPPDATA\pjp-diagram-pjpd\<id>\<id>.pjpd.json"`, "`"+textPrefix+"` で始まる", "「送り先:」",
		fmt.Sprintf("終了コード %d: アプリで開けない", exitNoApp), fmt.Sprintf("**JSON だけを渡す (終了コード %d)**", exitNoApp), fmt.Sprintf("終了コード %d: 同じ図の窓が開いていて、この会話には送らない", exitOtherAgent))
	doc := read("references", "launch.md")
	for _, option := range regexp.MustCompile(`--[a-z-]+`).FindAllString(Usage(), -1) {
		contains(t, doc, "`"+option)
	}
	contains(t, doc, "`"+appEnv+"`", `%LOCALAPPDATA%\Programs\pJPD\`+appExe, `%LOCALAPPDATA%\pjp-diagram-pjpd\.launch\`,

		fmt.Sprintf("| %d | 図を読めない", exitFailed), fmt.Sprintf("| %d | 引数の誤り", exitUsage),
		fmt.Sprintf("| %d | アプリで開けない", exitNoApp), fmt.Sprintf("| %d | 同じ図の窓が開いているが", exitOtherAgent))
}

func TestTheRecordKeepsTheTargetOnlyToCompare(t *testing.T) {
	want := record{File: "f", Window: Proc{PID: 1, Start: 1<<63 + 1}, Target: &Target{Host: hostHerdr, Address: "t7", Instance: "10", Agent: agentProcs, Name: "n", CLI: "cli"}, Bridge: "b"}
	raw, err := json.Marshal(want)
	if err != nil {
		t.Fatal(err)
	}
	var got record
	if err := json.Unmarshal(raw, &got); err != nil {
		t.Fatal(err)
	}
	if !got.Target.same(want.Target) || !got.Window.same(want.Window) || got.Bridge != "b" || got.File != "f" {
		t.Errorf("読み戻した控え: %+v", got)
	}
	// 控えから送るコマンドを組み立てられないよう、CLI のパスは書かない
	if strings.Contains(string(raw), "cli") {
		t.Errorf("控えに CLI がある: %s", raw)
	}
	for _, bad := range []string{"", "1", "@2", "0@2", "x@2", "1@", "1@x", "4294967296@1"} {
		if err := new(Proc).UnmarshalText([]byte(bad)); err == nil {
			t.Errorf("%q を読んだ", bad)
		}
	}
	if fmt.Sprint(agentProcs[0]) != "10@100" {
		t.Error(agentProcs[0])
	}
}

func TestAcceptsAllDiagramExtensions(t *testing.T) {
	w := newWorld(t)
	for _, ext := range []string{".pjpd.json", ".json", ".pjpdjson"} {
		p := filepath.Join(filepath.Dir(w.file), "ext-check"+ext)
		if err := os.WriteFile(p, []byte(sampleDiagram), 0o600); err != nil {
			t.Fatal(err)
		}
		resolved, err := filepath.EvalSymlinks(p)
		if err != nil {
			t.Fatal(err)
		}
		contains(t, w.mustRun(exitOK, resolved), "開いた: "+resolved)
	}
}
