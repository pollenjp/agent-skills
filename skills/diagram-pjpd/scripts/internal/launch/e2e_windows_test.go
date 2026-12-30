//go:build windows

// 本物の launcher と橋を、本物のプロセスの親子の中で通す試験。端末の道具・シェル・agent・hc・orca・アプリは、この試験の実行ファイルを
// その名前で写したものが演じる (TestMain)。本物の窓・本物の hc・ユーザーの端末には触らない。
package launch

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"testing"
	"time"
	"unicode/utf16"
	"unsafe"
)

func TestMain(m *testing.M) {
	exe, err := os.Executable()
	if err != nil {
		panic(err)
	}
	switch role := stem(filepath.Base(exe)); {
	case role == "pjpd-app":
		playApp(filepath.Dir(exe))
	case role == "hc" || role == "orca" && len(os.Args) > 1 && os.Args[1] == "terminal":
		os.Exit(playCLI(filepath.Dir(exe), os.Args[1:]))
	case len(os.Args) > 1 && os.Args[1] == "stay":
		playHost(filepath.Dir(exe), role, os.Args[2:])
	case role == "timeout":
		playTimeout(filepath.Dir(exe), os.Args[1:])
	case role == "broken-app":
		os.Exit(3)
	default:
		os.Exit(m.Run())
	}
}

// 役者は、どれも 1 分で自分から終わる (試験が落ちても残らない)。
const actorLife = time.Minute

func waitFor(ok func() bool) bool {
	for end := time.Now().Add(actorLife); time.Now().Before(end); time.Sleep(10 * time.Millisecond) {
		if ok() {
			return true
		}
	}
	return false
}

func exists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

func must(err error) {
	if err != nil {
		panic(err)
	}
}

// put は、読む側が書きかけを読まないように書く。
func put(path string, v any) {
	raw, err := json.Marshal(v)
	must(err)
	must(writeFile(path, raw, 0o600))
}

func get[T any](path string) (v T, ok bool) {
	raw, err := os.ReadFile(path)
	return v, err == nil && json.Unmarshal(raw, &v) == nil
}

const createNoWindow = 0x08000000 // 見えない、新しいコンソール

// playHost は、端末の道具・シェル・agent: 渡されたコマンドを起こし、それが終わっても居座る。<名前>.stop ができ、起こしたものも終わったら
// 終わる。agent は、本物と同じに、道具のコマンドを別の見えないコンソールで起こす。
func playHost(dir, role string, command []string) {
	must(os.WriteFile(filepath.Join(dir, role+".pid"), fmt.Append(nil, os.Getpid()), 0o600))
	cmd := exec.Command(command[0], command[1:]...)
	var out bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &out
	if _, ok := agentName(Proc{Name: role}); ok || exists(filepath.Join(dir, "apart")) && role == "bash" {
		cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: createNoWindow}
	}
	must(cmd.Start())
	ended := make(chan struct{})
	go func() {
		_ = cmd.Wait()
		put(filepath.Join(dir, role+".done"), said{cmd.ProcessState.ExitCode(), out.String()})
		close(ended)
	}()
	waitFor(func() bool { return exists(filepath.Join(dir, role+".stop")) })
	<-ended
	os.Exit(0)
}

// playTimeout は、Git Bash の timeout: 渡されたコマンドを、途中のプロセスを挟んで起こす。途中のプロセスは先に終わり、親子が切れる。
func playTimeout(dir string, command []string) {
	started := filepath.Join(dir, "hopped")
	if command[0] == "hop" {
		cmd := exec.Command(command[1], command[2:]...)
		cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
		must(cmd.Start())
		put(started, cmd.Process.Pid)
		os.Exit(0)
	}
	cmd := exec.Command(os.Args[0], append([]string{"hop"}, command...)...)
	cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
	must(cmd.Run())
	pid, _ := get[int](started)
	waitFor(func() bool { return !running(pid) })
	os.Exit(0)
}

type said struct {
	Code int
	Text string
}

// call は、役者が起こされたときに受け取ったもの。
type call struct {
	PID  int
	Args []string
	Env  []string
	Dir  string
}

func received(args []string) call {
	dir, err := os.Getwd()
	must(err)
	return call{os.Getpid(), args, os.Environ(), dir}
}

// playApp は、アプリ: 受け取ったものを書き出し、say に文が置かれたら、本物と同じに送るコマンドを起こして、標準入力に文を渡す。
func playApp(dir string) {
	got := received(os.Args[1:])
	put(filepath.Join(dir, fmt.Sprintf("app-%d.json", got.PID)), got)
	waitFor(func() bool {
		if text, ok := get[string](filepath.Join(dir, "say")); ok {
			must(os.Remove(filepath.Join(dir, "say")))
			at := slices.Index(got.Args, "--send-command")
			cmd := exec.Command(got.Args[at+1], got.Args[at+2:]...)
			cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: createNoWindow}
			cmd.Stdin = strings.NewReader(text)
			var errOut bytes.Buffer
			cmd.Stderr = &errOut
			_ = cmd.Run()
			put(filepath.Join(dir, "said"), said{cmd.ProcessState.ExitCode(), errOut.String()})
		}
		return exists(filepath.Join(dir, "close"))
	})
	os.Exit(0)
}

// playCLI は、hc と orca の CLI: 受け取ったものを書き出し、terminal.json の答えを返す。hold があれば、打つ口は消えるまで待つ。
// orca は、本物と同じに、中で起こした別のプロセスが打つ。
func playCLI(dir string, args []string) int {
	if args[0] == "terminal" && os.Getenv("PLAY_ORCA_INNER") == "" {
		cmd := exec.Command(os.Args[0], args...)
		cmd.Env = append(os.Environ(), "PLAY_ORCA_INNER=1")
		cmd.Stdout = os.Stdout
		_ = cmd.Run()
		return cmd.ProcessState.ExitCode()
	}
	switch {
	case args[0] == "get" || args[1] == "show":
		raw, err := os.ReadFile(filepath.Join(dir, "terminal.json"))
		must(err)
		fmt.Printf("%s", raw)
		return 0
	case args[0] == "read":
		fmt.Print("❯ \n")
		return 0
	case args[1] == "read":
		fmt.Print(`{"ok":true,"result":{"terminal":{"tail":[]}}}`)
		return 0
	}
	got := received(args)
	put(filepath.Join(dir, fmt.Sprintf("asked-%d.json", got.PID)), got)
	waitFor(func() bool { return !exists(filepath.Join(dir, "hold")) })
	put(filepath.Join(dir, fmt.Sprintf("typed-%d.json", got.PID)), got)
	if args[0] == "send" {
		fmt.Print(`{"started":true,"status":"working","turn":1}`)
	} else {
		fmt.Print(`{"ok":true,"result":{"send":{"accepted":true}}}`)
	}
	return 0
}

// stage は、役者の並んだ 1 つの端末。
type stage struct {
	t        *testing.T
	dir      string // 役者の実行ファイルと、役者の書くもの
	file     string // 図
	launcher string
	env      []string
	wrap     []string    // agent が、launcher の前に挟むコマンド
	hosts    []*exec.Cmd // 起こした端末の道具
}

func newStage(t *testing.T) *stage {
	t.Helper()
	if testing.Short() {
		t.Skip("本物のプロセスを起こす")
	}
	root := t.TempDir()
	s := &stage{t: t, dir: filepath.Join(root, "役者 の dir"), file: filepath.Join(root, "日本 語 & (1)", "図 %PATH%.pjpd.json")}
	must(os.MkdirAll(s.dir, 0o755))
	must(os.MkdirAll(filepath.Dir(s.file), 0o755))
	must(os.WriteFile(s.file, []byte(sampleDiagram), 0o600))
	var err error
	s.file, err = filepath.EvalSymlinks(s.file)
	must(err)

	s.launcher = filepath.Join(s.dir, "launch.exe")
	build := exec.Command("go", "build", "-o", s.launcher, "../../cmd/launch")
	build.Env = append(os.Environ(), "CGO_ENABLED=0")
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("launcher を組めない: %v\n%s", err, out)
	}
	self, err := os.Executable()
	must(err)
	raw, err := os.ReadFile(self)
	must(err)
	for _, name := range []string{"herdr-core", "orca", "bash", "claude", "agy", "hc", "pjpd-app", "timeout"} {
		must(os.WriteFile(filepath.Join(s.dir, name+".exe"), raw, 0o755))
	}
	stampVersion(filepath.Join(s.dir, "pjpd-app.exe"), 0, 3, 0)

	for _, kv := range withoutAmbient(os.Environ()) {
		name, _, _ := strings.Cut(kv, "=")
		if !slices.ContainsFunc([]string{"PATH", "LOCALAPPDATA", appEnv, "HC_SESSION"}, func(k string) bool { return strings.EqualFold(k, name) }) {
			s.env = append(s.env, kv)
		}
	}
	s.env = append(s.env, "PATH="+s.dir+";"+os.Getenv("PATH"), "LOCALAPPDATA="+filepath.Join(root, "local"), "HC_SESSION=試験")
	t.Cleanup(func() {
		must(os.WriteFile(filepath.Join(s.dir, "close"), nil, 0o600))
		for _, role := range []string{"herdr-core", "orca", "bash", "claude", "agy"} {
			s.stop(role)
		}
		// 終わる印を役者が読んでから消す
		for _, host := range s.hosts {
			_ = host.Wait()
		}
		for _, app := range s.calls("app") {
			waitFor(func() bool { return !running(app.PID) })
		}
		var err error
		if !waitFor(func() bool { err = os.RemoveAll(root); return err == nil }) {
			t.Errorf("片付けられない: %v", err)
		}
	})
	return s
}

func (s *stage) path(name string) string { return filepath.Join(s.dir, name) }

func (s *stage) stop(role string) { must(os.WriteFile(s.path(role+".stop"), nil, 0o600)) }

// launch は、host の端末の中のシェルで動く agent に、launcher を打たせる。
func (s *stage) launch(host, agent, env string, args ...string) said {
	s.t.Helper()
	for _, role := range []string{host, "bash", agent} {
		for _, ext := range []string{".done", ".pid", ".stop"} {
			_ = os.Remove(s.path(role + ext))
		}
	}
	command := slices.Concat([]string{"stay", s.path("bash.exe"), "stay", s.path(agent + ".exe"), "stay"}, s.wrap, []string{s.launcher}, args)
	cmd := exec.Command(s.path(host+".exe"), command...)
	cmd.Env = append(slices.Clone(s.env), env)
	cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: createNoWindow} // 端末は、自分のコンソールを持つ
	must(cmd.Start())
	s.hosts = append(s.hosts, cmd)
	// hc get の答えの pid は、端末の根 (シェル) のもの。launcher が打つ前に置く
	var root int
	waitFor(func() bool { v, ok := get[int](s.path("bash.pid")); root = v; return ok })
	s.terminal(root, "working")
	var out said
	if !waitFor(func() bool { v, ok := get[said](s.path(agent + ".done")); out = v; return ok }) {
		s.t.Fatal("launcher が返らない")
	}
	return out
}

// terminal は、hc と orca が見る端末を替える。
func (s *stage) terminal(pid int, status string) {
	// Orca の答えの欄も並べておく (hc は知らない欄を読まない)
	raw := fmt.Sprintf(`{"address":"t7","pid":%d,"state":"live","turn":1,"status":{"app":"x","state":%q},
		"ok":true,"result":{"terminal":{"incarnationId":"i-1","agentIdentity":"antigravity","agentWait":null,"connected":true,"writable":true}}}`, pid, status)
	must(writeFile(s.path("terminal.json"), []byte(raw), 0o600))
}

func (s *stage) calls(kind string) []call {
	s.t.Helper()
	paths, err := filepath.Glob(filepath.Join(s.dir, kind+"-*.json"))
	must(err)
	var all []call
	for _, p := range paths {
		if c, ok := get[call](p); ok {
			all = append(all, c)
		}
	}
	return all
}

// say は、窓の「送る」を押し、橋の終了コードと文を返す。
func (s *stage) say(text string) said {
	s.t.Helper()
	_ = os.Remove(s.path("said"))
	put(s.path("say"), text)
	var out said
	if !waitFor(func() bool { v, ok := get[said](s.path("said")); out = v; return ok }) {
		s.t.Fatal("橋が返らない")
	}
	return out
}

func envOf(c call, key string) (string, bool) {
	for _, kv := range c.Env {
		if name, value, _ := strings.Cut(kv, "="); strings.EqualFold(name, key) {
			return value, true
		}
	}
	return "", false
}

func TestTheWindowTalksToTheAgentThatOpenedIt(t *testing.T) {
	t.Parallel()
	s := newStage(t)
	out := s.launch("herdr-core", "claude", "HC_TERMINAL_ID=t7", s.file)
	if out.Code != exitOK {
		t.Fatal(out)
	}
	contains(t, out.Text, "開いた: "+s.file, "pJPD 0.3.0", "送り先: Claude Code (t7)")
	apps := s.calls("app")
	if len(apps) != 1 {
		t.Fatalf("アプリは %d", len(apps))
	}
	app := apps[0]
	if head := []string{s.file, "--send-label", "Claude Code (t7)", "--send-command"}; !slices.Equal(app.Args[:4], head) {
		t.Errorf("アプリの引数: %q", app.Args)
	}
	if _, ok := envOf(app, "HC_TERMINAL_ID"); ok {
		t.Error("窓の env に HC_TERMINAL_ID がある")
	}
	if v, _ := envOf(app, "HC_SESSION"); v != "試験" {
		t.Errorf("窓の env の HC_SESSION: %q", v)
	}
	if strings.HasPrefix(s.file, app.Dir) || strings.EqualFold(app.Dir, filepath.Dir(s.launcher)) {
		t.Errorf("窓の作業ディレクトリ: %s", app.Dir)
	}

	// 橋は、launcher の実行ファイル (go tool は終わると消す) が無くなっても動く。文は 1 字も変わらない
	must(os.Remove(s.launcher))
	if got := s.say(message); got.Code != 0 || got.Text != "" {
		t.Fatal(got)
	}
	typed := s.calls("typed")
	if want := []string{"send", "--json", "--if", "working", "--", "t7", message}; len(typed) != 1 || !slices.Equal(typed[0].Args, want) {
		t.Fatalf("hc が受け取ったもの: %+v", typed)
	}
	if _, ok := envOf(typed[0], "HC_TERMINAL_ID"); ok {
		t.Error("hc の env に HC_TERMINAL_ID がある")
	}
	if v, _ := envOf(typed[0], "HC_SESSION"); v != "試験" {
		t.Errorf("hc の env の HC_SESSION: %q", v)
	}

	// 確認の画面では打たない
	pid, _ := get[int](s.path("bash.pid"))
	s.terminal(pid, "blocked")
	got := s.say(message)
	contains(t, got.Text, "確認の画面")
	// agent が終わってシェルに戻った。hc は前の報せのまま idle と言う
	s.terminal(pid, "idle")
	claude, _ := get[int](s.path("claude.pid"))
	s.stop("claude")
	waitFor(func() bool { return !running(claude) })
	after := s.say(message)
	contains(t, after.Text, "送っていません", "もう終わっています")
	if got.Code == 0 || after.Code == 0 || len(s.calls("asked")) != 1 {
		t.Errorf("打ってはいけない端末へ打った: %+v %+v %d", got, after, len(s.calls("asked")))
	}
}

func running(pid int) bool {
	h, err := syscall.OpenProcess(synchronize, false, uint32(pid))
	if err != nil {
		return false
	}
	defer func() { _ = syscall.CloseHandle(h) }()
	event, _ := syscall.WaitForSingleObject(h, 0)
	return event == syscall.WAIT_TIMEOUT
}

func TestTheWaitingCommandIsStoppedWhenTheAgentEnds(t *testing.T) {
	t.Parallel()
	for host, c := range map[string]struct{ agent, env, name string }{
		"herdr-core": {"claude", "HC_TERMINAL_ID=t7", "Claude Code (t7)"},
		"orca":       {"agy", "ORCA_TERMINAL_HANDLE=term_1", "Antigravity (Orca)"},
	} {
		t.Run(host, func(t *testing.T) {
			t.Parallel()
			s := newStage(t)
			if out := s.launch(host, c.agent, c.env, s.file); out.Code != exitOK {
				t.Fatal(out)
			}
			// 端末に人の書きかけがあり、打つコマンドが待っている
			put(s.path("hold"), true)
			go func() {
				waitFor(func() bool { return len(s.calls("asked")) == 1 })
				s.stop(c.agent)
			}()
			got := s.say(message)
			if got.Code != 1 {
				t.Errorf("%+v", got)
			}
			contains(t, got.Text, "agent ("+c.name+") が終わりました")
			waiting := s.calls("asked")[0].PID
			must(os.Remove(s.path("hold")))
			waitFor(func() bool { return !running(waiting) })
			if typed := s.calls("typed"); len(typed) != 0 {
				t.Errorf("agent の終わった端末へ打った: %+v", typed)
			}
		})
	}
}

func TestFindsTheAgentWhenTheParentsAreGone(t *testing.T) {
	t.Parallel()
	s := newStage(t)
	s.wrap = []string{s.path("timeout.exe")}
	out := s.launch("herdr-core", "claude", "HC_TERMINAL_ID=t7", s.file)
	contains(t, out.Text, "送り先: Claude Code (t7)")
}

func TestAnAgentInAnotherWindowIsNotTheTerminals(t *testing.T) {
	t.Parallel()
	s := newStage(t)
	put(s.path("apart"), true)
	out := s.launch("herdr-core", "claude", "HC_TERMINAL_ID=t7", s.file)
	contains(t, out.Text, "送り先: なし", "端末 t7 から起こした別の窓にいる")
	if apps := s.calls("app"); len(apps) != 1 || len(apps[0].Args) != 1 {
		t.Errorf("アプリ: %+v", apps)
	}
}

func TestOneWindowForOneDiagram(t *testing.T) {
	t.Parallel()
	s := newStage(t)
	args := []string{"HC_TERMINAL_ID=t7", s.file}
	first := s.launch("herdr-core", "claude", args[0], args[1])
	if first.Code != exitOK {
		t.Fatal(first)
	}
	// 同じ端末で会話を立て直した agent (前の agent は、まだ動いている)。パスの大文字と小文字は違う
	second := s.launch("herdr-core", "claude", args[0], strings.ToUpper(s.file))
	contains(t, second.Text, "もう開いている", "この会話 (Claude Code (t7)) には送らない", "閉じてもらってから")
	if second.Code != exitOtherAgent || len(s.calls("app")) != 1 {
		t.Errorf("%+v。アプリは %d", second, len(s.calls("app")))
	}
	// 窓を閉じた後は開く
	pid := s.calls("app")[0].PID
	put(s.path("close"), true)
	waitFor(func() bool { return !running(pid) })
	must(os.Remove(s.path("close")))
	third := s.launch("herdr-core", "claude", args[0], args[1])
	if third.Code != exitOK || len(s.calls("app")) != 2 {
		t.Errorf("%+v。アプリは %d", third, len(s.calls("app")))
	}
}

func TestTheAppIsTooOldOrEndsAtOnce(t *testing.T) {
	t.Parallel()
	s := newStage(t)
	old := s.path("broken-app.exe")
	raw, err := os.ReadFile(s.path("pjpd-app.exe"))
	must(err)
	must(os.WriteFile(old, raw, 0o755))
	stampVersion(old, 0, 2, 1)
	out := s.launch("herdr-core", "claude", "HC_TERMINAL_ID=t7", "--app", old, s.file)
	contains(t, out.Text, "アプリが古い (0.2.1", "JSON だけを渡して", "tool open")
	if out.Code != exitNoApp {
		t.Errorf("%+v", out)
	}
	broken := s.launch("herdr-core", "claude", "HC_TERMINAL_ID=t7", "--app", old, "--skip-version-check", s.file)
	contains(t, broken.Text, "すぐに終わった (終了コード 3)")
	if broken.Code != exitFailed || len(s.calls("app")) != 0 {
		t.Errorf("%+v。アプリは %d", broken, len(s.calls("app")))
	}
}

func TestTheWindowOutlivesTheJobOfTheCommand(t *testing.T) {
	t.Parallel()
	s := newStage(t)
	// コマンドが終わると、起こしたものを job ごと終わらせる agent (Windows の Antigravity)。抜け出すことも許さない
	job, _, err := procCreateJobObject.Call(0, 0)
	if job == 0 {
		t.Fatal(err)
	}
	limits := make([]byte, 144)
	binary.LittleEndian.PutUint32(limits[16:], jobLimitKillOnClose)
	if ok, _, err := procSetInformationJob.Call(job, jobExtendedLimitInformation, uintptr(unsafe.Pointer(&limits[0])), uintptr(len(limits))); ok == 0 {
		t.Fatal(err)
	}
	cmd := exec.Command(s.launcher, s.file)
	cmd.Env = s.env
	var out bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &out
	cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: 0x4} // CREATE_SUSPENDED
	must(cmd.Start())
	h, err := syscall.OpenProcess(0x1F0FFF, false, uint32(cmd.Process.Pid))
	must(err)
	if ok, _, err := procAssignProcessToJob.Call(job, uintptr(h)); ok == 0 {
		t.Fatal(err)
	}
	if status, _, _ := syscall.NewLazyDLL("ntdll.dll").NewProc("NtResumeProcess").Call(uintptr(h)); status != 0 {
		t.Fatalf("NtResumeProcess: %x", status)
	}
	_ = syscall.CloseHandle(h)
	if err := cmd.Wait(); err != nil {
		t.Fatalf("%v: %s", err, &out)
	}
	contains(t, out.String(), "送り先: なし")
	var app call
	if !waitFor(func() bool {
		if apps := s.calls("app"); len(apps) == 1 {
			app = apps[0]
		}
		return app.PID != 0
	}) {
		t.Fatal("アプリが起きない")
	}
	must(syscall.CloseHandle(syscall.Handle(job)))
	time.Sleep(300 * time.Millisecond)
	if !running(app.PID) {
		t.Error("窓が、コマンドの job と一緒に終わった")
	}
	if len(app.Args) != 1 || app.Args[0] != s.file {
		t.Errorf("アプリの引数: %q", app.Args)
	}
}

func TestTheWindowTalksToOrca(t *testing.T) {
	t.Parallel()
	s := newStage(t)
	out := s.launch("orca", "agy", "ORCA_TERMINAL_HANDLE=term_1", s.file)
	contains(t, out.Text, "送り先: Antigravity (Orca)")
	if got := s.say(message); got.Code != 0 {
		t.Fatal(got)
	}
	typed := s.calls("typed")
	want := []string{"terminal", "send", "--terminal", "term_1", "--text", message, "--enter", "--json"}
	if len(typed) != 1 || !slices.Equal(typed[0].Args, want) {
		t.Fatalf("orca が受け取ったもの: %+v", typed)
	}
	if _, ok := envOf(typed[0], "ORCA_TERMINAL_HANDLE"); ok {
		t.Error("orca の env に ORCA_TERMINAL_HANDLE がある")
	}
}

func TestAProcessIsKnownByItsStart(t *testing.T) {
	t.Parallel()
	chain, err := ancestors()
	must(err)
	self := chain[0]
	if self.PID != uint32(os.Getpid()) || len(chain) < 2 || !alive(self) {
		t.Fatalf("自分から上の親子: %v", chain)
	}
	// pid は同じで、起動の時刻が違う: 前のプロセスは終わり、pid が使い回された
	reused := Proc{PID: self.PID, Start: self.Start - 1}
	if alive(reused) {
		t.Error("使い回された pid を、前のプロセスとみた")
	}
	if _, err := watch([]Proc{self, reused}); !errors.Is(err, errAgentGone) {
		t.Errorf("見張りの誤り: %v", err)
	}
	// 終わったプロセス。ハンドルを持っている間は、まだ開ける
	cmd := exec.Command(os.Args[0], "-test.run", "^$")
	must(cmd.Start())
	h, err := syscall.OpenProcess(processQueryLimited|synchronize, false, uint32(cmd.Process.Pid))
	must(err)
	defer func() { _ = syscall.CloseHandle(h) }()
	start, err := startOf(h)
	must(err)
	gone, err := watch([]Proc{{PID: uint32(cmd.Process.Pid), Start: start}})
	must(err)
	must(cmd.Wait())
	<-gone
	if alive(Proc{PID: uint32(cmd.Process.Pid), Start: start}) {
		t.Error("終わったプロセスを、動いているとみた")
	}
}

func TestReadsTheVersionOfARealProgram(t *testing.T) {
	t.Parallel()
	v, err := appVersion(filepath.Join(os.Getenv("SystemRoot"), "System32", "notepad.exe"))
	if err != nil || !strings.HasPrefix(v, "10.0.") {
		t.Errorf("notepad.exe の版: %q (%v)", v, err)
	}
	self, err := os.Executable()
	must(err)
	if v, err := appVersion(self); err == nil {
		t.Errorf("バージョン情報のない実行ファイルの版: %q", v)
	}
}

func TestTheLockIsHeldByOne(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), "lock")
	unlock, err := lockFile(path)
	must(err)
	got := make(chan error)
	go func() {
		again, err := lockFile(path)
		if err == nil {
			again()
		}
		got <- err
	}()
	select {
	case err := <-got:
		t.Fatalf("2 つ目も取れた (%v)", err)
	case <-time.After(200 * time.Millisecond):
	}
	unlock()
	if err := <-got; err != nil {
		t.Error(err)
	}
}

// stampVersion は、実行ファイルにバージョン情報 (VS_VERSIONINFO) を書き込む。
func stampVersion(path string, major, minor, patch uint32) {
	key := utf16.Encode([]rune("VS_VERSION_INFO\x00"))
	var b bytes.Buffer
	le := func(v any) { must(binary.Write(&b, binary.LittleEndian, v)) }
	const fixedLen = 52
	le([]uint16{uint16(6 + len(key)*2 + 2 + fixedLen), fixedLen, 0})
	le(key)
	le(uint16(0)) // 4 バイトの境へそろえる
	ms, ls := major<<16|minor, patch<<16
	le([]uint32{0xFEEF04BD, 0x10000, ms, ls, ms, ls, 0x3f, 0, 0x40004, 1, 0, 0, 0})

	name, err := syscall.UTF16PtrFromString(path)
	must(err)
	h, _, err := kernel32.NewProc("BeginUpdateResourceW").Call(uintptr(unsafe.Pointer(name)), 0)
	if h == 0 {
		panic(err)
	}
	const rtVersion = 16
	raw := b.Bytes()
	if ok, _, err := kernel32.NewProc("UpdateResourceW").Call(h, rtVersion, 1, 0, uintptr(unsafe.Pointer(&raw[0])), uintptr(len(raw))); ok == 0 {
		panic(err)
	}
	if ok, _, err := kernel32.NewProc("EndUpdateResourceW").Call(h, 0); ok == 0 {
		panic(err)
	}
}
