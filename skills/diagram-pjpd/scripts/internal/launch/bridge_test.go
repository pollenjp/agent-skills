// 橋の論理の試験。端末の道具は偽物で、どの OS でも流れる。
package launch

import (
	"bytes"
	"context"
	"errors"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
)

const message = "[pJPD] 図の送信欄から\n種類: 修正の依頼\n- 箱 `a` 「\"x\" $HOME %PATH% & | > C:\\dir\\」\n\nこの 2 つの間に\tキャッシュを足して。🎉"

// fakeCLI は、偽の hc か orca。答えは順に返す (最後のものは繰り返す)。
type fakeCLI struct {
	looks  []string      // 見る口 (hc get・orca terminal show) の答え
	inputs []string      // 入力欄を見る口 (hc read・orca terminal read) の答え。無ければ、何も書いていない入力欄
	sends  []output      // 打つ口の答え
	takes  time.Duration // 打つ口が返るまで (人の書きかけを待つ hc send)

	mu           sync.Mutex
	typed        [][]string
	seen, inputN int
}

func (f *fakeCLI) run(ctx context.Context, program string, args, _ []string) (output, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	next := func(answers []string, n *int) (output, error) {
		*n++
		return output{stdout: []byte(answers[min(*n, len(answers))-1])}, nil
	}
	switch {
	case slices.Contains(args, "get") || slices.Contains(args, "show"):
		return next(f.looks, &f.seen)
	case slices.Contains(args, "read"):
		empty := []string{"❯ \n"}
		if args[0] == "terminal" {
			empty = []string{`{"ok":true,"result":{"terminal":{"tail":["x"]}}}`}
		}
		if f.inputs != nil {
			empty = f.inputs
		}
		return next(empty, &f.inputN)
	}
	f.typed = append(f.typed, append([]string{program}, args...))
	if f.takes > 0 {
		f.mu.Unlock()
		select {
		case <-ctx.Done():
		case <-time.After(f.takes):
		}
		f.mu.Lock()
		if ctx.Err() != nil {
			return output{}, context.Cause(ctx)
		}
	}
	return f.sends[min(len(f.typed), len(f.sends))-1], nil
}

func orcaDraft(text string) string {
	return `{"ok":true,"result":{"terminal":{"draft":"` + text + `"}}}`
}

func hcLook(status string) string {
	if status == "" {
		return `{"pid":10,"state":"live","turn":3,"status":null}`
	}
	return `{"pid":10,"state":"live","turn":3,"status":{"state":"` + status + `"}}`
}

func hcFail(kind, text string) output {
	return output{code: 10, stderr: []byte(`{"error":{"hint":"h","kind":"` + kind + `","message":"` + text + `"}}`)}
}

func orcaShow(rest string) string {
	return `{"ok":true,"result":{"terminal":{"incarnationId":"10","connected":true,"writable":true` + rest + `}}}`
}

var hcSent = output{stdout: []byte(`{"started":true,"status":"idle","turn":3}`)}

func bridgeTo(host string) *Target {
	return &Target{Host: host, Address: "t7", Instance: "10", Agent: agentProcs, Name: "Claude Code (t7)", CLI: "cli"}
}

// say は、窓の「送る」を 1 回押す。gone が nil でなければ、閉じたときに agent が終わる。
func say(t *testing.T, host string, f *fakeCLI, gone chan struct{}, text string) (code int, stderr string) {
	t.Helper()
	d := Deps{
		Environ: func() []string { return nil },
		Watch: func(procs []Proc) (<-chan struct{}, error) {
			if !sameProcs(procs, agentProcs) {
				t.Errorf("見張るプロセス: %v", procs)
			}
			return gone, nil
		},
		Run:     f.run,
		Contain: func() error { return nil },
	}
	var errOut bytes.Buffer
	code = Run(bridgeTo(host).bridgeArgs(), strings.NewReader(text), &bytes.Buffer{}, &errOut, d)
	if code != 0 && strings.Count(errOut.String(), "\n") != 1 {
		t.Errorf("窓に出す文は 1 行のはず: %q", errOut.String())
	}
	return code, errOut.String()
}

func TestTypesTheMessageUntouched(t *testing.T) {
	for status, flags := range map[string][]string{
		"idle": {"--if", "idle"}, "working": {"--if", "working"}, "done": nil, "error": nil,
	} {
		f := &fakeCLI{looks: []string{hcLook(status)}, sends: []output{hcSent}}
		if code, errOut := say(t, hostHerdr, f, nil, message); code != 0 || errOut != "" {
			t.Fatalf("%s: %d %s", status, code, errOut)
		}
		want := append(append([]string{"cli", "send", "--json"}, flags...), "--", "t7", message)
		if len(f.typed) != 1 || !slices.Equal(f.typed[0], want) {
			t.Errorf("%s: 打った hc: %q", status, f.typed)
		}
		if slices.Contains(f.typed[0], "--force") {
			t.Error("--force を使った")
		}
	}
	f := &fakeCLI{looks: []string{orcaShow(`,"agentIdentity":"antigravity","agentWait":null`)}, sends: []output{{stdout: []byte(`{"ok":true,"result":{"send":{"accepted":true}}}`)}}}
	if code, errOut := say(t, hostOrca, f, nil, message); code != 0 {
		t.Fatal(errOut)
	}
	if want := []string{"cli", "terminal", "send", "--terminal", "t7", "--text", message, "--enter", "--json"}; !slices.Equal(f.typed[0], want) {
		t.Errorf("打った orca: %q", f.typed)
	}
}

func TestDoesNotTypeWhereNoAgentWouldReadIt(t *testing.T) {
	for name, c := range map[string]struct{ host, look, why string }{
		"確認の画面":       {hostHerdr, hcLook("blocked"), "確認の画面か問いで止まっています"},
		"状態を報せない":     {hostHerdr, hcLook(""), "確かめられない: 状態を報せていない"},
		"知らない状態":      {hostHerdr, hcLook("waiting"), "確かめられない: waiting"},
		"終わった端末":      {hostHerdr, `{"pid":null,"state":"finished"}`, "終わっている"},
		"中身の替わった端末":   {hostHerdr, `{"pid":11,"state":"live","status":{"state":"idle"}}`, "中身が替わっています"},
		"読めない答え":      {hostHerdr, `?`, "hc get の答えを読めない"},
		"Orca の確認の画面": {hostOrca, orcaShow(`,"agentIdentity":"claude","agentWait":{"source":"hook"}`), "確認の画面か問いで止まっています"},
		"Orca のシェル":   {hostOrca, orcaShow(`,"agentWait":null`), "確かめられない: 状態を報せていない"},
		// 欄が無いのは「見ていない」で、「止まっていない」ではない
		"Orca が見ていない":  {hostOrca, orcaShow(`,"agentIdentity":"claude"`), "確かめられない: 状態を報せていない"},
		"閉じた Orca の端末": {hostOrca, `{"ok":true,"result":{"terminal":{"incarnationId":"10","agentIdentity":"claude","connected":false}}}`, "閉じているか"},
		"無い Orca の端末":  {hostOrca, `{"ok":false,"error":{"code":"terminal_gone","message":"gone"}}`, "terminal_gone"},
	} {
		t.Run(name, func(t *testing.T) {
			f := &fakeCLI{looks: []string{c.look}}
			code, errOut := say(t, c.host, f, nil, message)
			if code != 1 || len(f.typed) != 0 {
				t.Errorf("終了コード %d。打った: %q", code, f.typed)
			}
			contains(t, errOut, "送っていません", c.why)
		})
	}
}

func TestDoesNotTypeAfterTheAgentHasEnded(t *testing.T) {
	f := &fakeCLI{looks: []string{hcLook("idle")}, sends: []output{hcSent}}
	d := Deps{
		Environ: func() []string { return nil },
		Watch:   func([]Proc) (<-chan struct{}, error) { return nil, errAgentGone },
		Run:     f.run,
		Contain: func() error { return errors.New("no job") },
	}
	var errOut bytes.Buffer
	if code := Run(bridgeTo(hostHerdr).bridgeArgs(), strings.NewReader(message), &bytes.Buffer{}, &errOut, d); code != 1 {
		t.Errorf("終了コード %d", code)
	}
	contains(t, errOut.String(), "送っていません", "Claude Code (t7)", "もう終わっています", "開き直す")
	if f.seen != 0 || len(f.typed) != 0 {
		t.Errorf("hc を起こした: %d %q", f.seen, f.typed)
	}
}

func TestDoesNotContinueADraft(t *testing.T) {
	rule := strings.Repeat("─", 40)
	for name, c := range map[string]struct {
		screen string
		holds  bool
	}{
		"何も書いていない":             {"● 答え\n" + rule + "\n❯ \n" + rule + "\n  Opus | main", false},
		"案内の字":                 {rule + "\n❯ Try \"edit main.go to…\"\n" + rule, false},
		"ふつうの書きかけ":             {rule + "\n❯ ここを直し\n" + rule, false},
		"コマンドの書きかけ":            {rule + "\n❯ /exit\n" + rule + "\n  Opus | main", true},
		"シェルの入力 (Claude Code)": {rule + "\n! rm -rf build\n" + rule + "\n  ! for bash mode", true},
		"枠のある入力欄":              {"╭────╮\n│ > !ls │\n╰────╯", true},
		"Codex":                {"› /model\n\n  100% context left", true},
		"打ち込んだ文の中の !":          {rule + "\n❯ [pJPD] 図の送信欄から\n  ! 大事\n  > /etc を見て\n" + rule, false},
		"使い方の案内":               {rule + "\n❯ \n" + rule + "\n  ! for bash mode", false},
		"答えの中の ! と引用":          {"! 注意\n> /etc を見た\n" + rule + "\n❯ \n" + rule, false},
		"選ぶ画面":                 {"❯ 1. Yes\n  2. No", false},
		"入力欄が見つからない":           {"C:\\work", false},
		"空の画面":                 {"", false},
	} {
		if holdsCommand(c.screen) != c.holds {
			t.Errorf("%s: %v のはず", name, c.holds)
		}
	}
	for host, f := range map[string]*fakeCLI{
		hostHerdr: {looks: []string{hcLook("idle")}, inputs: []string{"❯ /exit"}},
		hostOrca:  {looks: []string{orcaShow(`,"agentIdentity":"claude","agentWait":null`)}, inputs: []string{orcaDraft("書きかけ")}},
	} {
		code, errOut := say(t, host, f, nil, message)
		if code != 1 || len(f.typed) != 0 {
			t.Errorf("%s: 終了コード %d。打った: %q", host, code, f.typed)
		}
		contains(t, errOut, "送っていません", "書きかけがあります")
	}
}

func TestKeepsLookingWhileTheCommandWaits(t *testing.T) {
	old := lookAgain
	lookAgain = 5 * time.Millisecond
	t.Cleanup(func() { lookAgain = old })
	const forever = time.Minute
	for name, c := range map[string]struct {
		f   *fakeCLI
		why string
	}{
		"agent が終わりかけて報せを消した": {&fakeCLI{looks: []string{hcLook("done"), hcLook("done"), hcLook("")}, takes: forever}, "終わろうとしている"},
		"中身が替わった":             {&fakeCLI{looks: []string{hcLook("done"), `{"pid":11,"state":"live","turn":3,"status":{"state":"done"}}`}, takes: forever}, "終わろうとしている"},
		"/ で始まる書きかけが残った":      {&fakeCLI{looks: []string{hcLook("working")}, inputs: []string{"❯ ", "❯ ", "❯ /exit"}, takes: forever}, "書きかけがあります"},
	} {
		t.Run(name, func(t *testing.T) {
			code, errOut := say(t, hostHerdr, c.f, nil, message)
			if code != 1 {
				t.Errorf("終了コード %d", code)
			}
			contains(t, errOut, "送っていません", c.why)
		})
	}
	// 打ち込んで動き出した後は、止めない
	f := &fakeCLI{looks: []string{hcLook("done"), hcLook("done"), hcLook("working"), hcLook("")}, takes: 100 * time.Millisecond, sends: []output{hcSent}}
	if code, errOut := say(t, hostHerdr, f, nil, message); code != 0 {
		t.Error(errOut)
	}
}

func TestStopsTheCommandWhenTheAgentEndsMeanwhile(t *testing.T) {
	gone := make(chan struct{})
	f := &fakeCLI{looks: []string{hcLook("idle")}, takes: time.Minute}
	time.AfterFunc(50*time.Millisecond, func() { close(gone) })
	code, errOut := say(t, hostHerdr, f, gone, message)
	if code != 1 {
		t.Errorf("終了コード %d", code)
	}
	contains(t, errOut, "agent (Claude Code (t7)) が終わりました", "確かめて")
}

func TestLooksAgainWhenTheStateHasChanged(t *testing.T) {
	moved := hcFail("status_mismatch", "t7 is done, not working")
	f := &fakeCLI{looks: []string{hcLook("working"), hcLook("done")}, sends: []output{moved, hcSent}}
	if code, errOut := say(t, hostHerdr, f, nil, message); code != 0 {
		t.Fatal(errOut)
	}
	if len(f.typed) != 2 || !slices.Contains(f.typed[0], "working") || slices.Contains(f.typed[1], "--if") {
		t.Errorf("打った hc: %q", f.typed)
	}
	// 見た後に確認の画面が出た
	f = &fakeCLI{looks: []string{hcLook("working")}, sends: []output{hcFail("blocked", "t7 is blocked")}}
	code, errOut := say(t, hostHerdr, f, nil, message)
	if code != 1 || len(f.typed) != 1 {
		t.Errorf("終了コード %d。打った hc: %q", code, f.typed)
	}
	contains(t, errOut, "確認の画面か問いで止まっています")
	// 変わり続けるなら諦める
	f = &fakeCLI{looks: []string{hcLook("working")}, sends: []output{moved}}
	code, errOut = say(t, hostHerdr, f, nil, message)
	if code != 1 || len(f.typed) != maxLooks {
		t.Errorf("終了コード %d。打った回数 %d", code, len(f.typed))
	}
	contains(t, errOut, "状態が続けて変わり")
}

func TestSaysWhetherTheTerminalHasTheMessage(t *testing.T) {
	const ready = `,"agentIdentity":"claude","agentWait":null`
	refused := func(reason string) output {
		return output{code: 1, stdout: []byte(`{"ok":true,"result":{"send":{"accepted":false,"refusedReason":"` + reason + `"}}}`)}
	}
	failed := func(code string) output {
		return output{code: 1, stdout: []byte(`{"ok":false,"error":{"code":"` + code + `","message":"m"}}`)}
	}
	const notSent, unknown = "送っていません", "届いたかが分かりません"
	for name, c := range map[string]struct {
		host      string
		sent      output
		says, why string
	}{
		"hc: 端末がない":        {hostHerdr, hcFail("not_found", "no terminal t7"), notSent, "no terminal t7"},
		"hc: つながらない":       {hostHerdr, hcFail("unavailable", "the core is not reachable"), unknown, "the core is not reachable"},
		"hc: わけの分からない終わり":  {hostHerdr, output{code: 101, stderr: []byte("panicked\nat x")}, unknown, "at x"},
		"hc: 読めない答え":       {hostHerdr, output{stdout: []byte("?")}, unknown, "答えを読めない"},
		"Orca: 確認の画面":      {hostOrca, refused("permission"), notSent, "確認の画面か問いで止まっています"},
		"Orca: agent がいない": {hostOrca, refused("no-agent"), notSent, "no-agent"},
		"Orca: 確認の画面 (誤り)": {hostOrca, failed("agent_prompt_blocked"), notSent, "確認の画面か問いで止まっています"},
		"Orca: 端末がない":      {hostOrca, failed("terminal_gone"), notSent, "terminal_gone"},
		"Orca: 答えが途切れた":    {hostOrca, failed("agent_prompt_stalled"), unknown, "agent_prompt_stalled"},
		"Orca: 読めない答え":     {hostOrca, output{stdout: []byte("?")}, unknown, "終了コード 0"},
	} {
		t.Run(name, func(t *testing.T) {
			look := hcLook("idle")
			if c.host == hostOrca {
				look = orcaShow(ready)
			}
			code, errOut := say(t, c.host, &fakeCLI{looks: []string{look}, sends: []output{c.sent}}, nil, message)
			if code != 1 || strings.Contains(errOut, notSent) != (c.says == notSent) {
				t.Errorf("終了コード %d: %s", code, errOut)
			}
			contains(t, errOut, c.says, c.why)
		})
	}
}

func TestSaysWhenTheMessageStaysInTheInput(t *testing.T) {
	old := startWait
	startWait = 0
	t.Cleanup(func() { startWait = old })
	notStarted := output{stdout: []byte(`{"started":false,"status":"done","turn":3}`)}
	f := &fakeCLI{looks: []string{hcLook("done")}, sends: []output{notStarted}}
	code, errOut := say(t, hostHerdr, f, nil, message)
	if code != 1 || len(f.typed) != 1 {
		t.Errorf("終了コード %d。打った回数 %d", code, len(f.typed))
	}
	contains(t, errOut, "打ち込みましたが", "動き出していません", "Enter")
	if strings.Contains(errOut, "送っていません") {
		t.Errorf("打ち込んだ文を、送っていないと言った: %s", errOut)
	}
	// 遅れて動き出した・もう答え終えた (ターンの数が増えた)
	for _, later := range []string{hcLook("working"), strings.Replace(hcLook("done"), `"turn":3`, `"turn":4`, 1)} {
		f = &fakeCLI{looks: []string{hcLook("done"), later}, sends: []output{notStarted}}
		if code, errOut := say(t, hostHerdr, f, nil, message); code != 0 {
			t.Error(errOut)
		}
	}
}

func TestRefusesATextThatIsNoMessageOfTheWindow(t *testing.T) {
	for text, why := range map[string]string{
		"":                   "始まっていない",
		"/clear":             "始まっていない",
		"!rm x":              "始まっていない",
		"[pJPD] a\x1b[201~b": "制御文字 (U+001B) が入っている",
		"[pJPD] a\rb":        "制御文字 (U+000D)",
		"[pJPD] \xff":        "UTF-8",
		"[pJPD] " + strings.Repeat("あ", maxCommandLine): "長すぎる",
	} {
		f := &fakeCLI{looks: []string{hcLook("idle")}, sends: []output{hcSent}}
		code, errOut := say(t, hostHerdr, f, nil, text)
		if code != 1 || len(f.typed) != 0 {
			t.Errorf("%.20q: 終了コード %d。打った: %d", text, code, len(f.typed))
		}
		contains(t, errOut, "送っていません", why)
	}
}

func TestRejectsBrokenBridgeArguments(t *testing.T) {
	good := bridgeTo(hostHerdr).bridgeArgs()[1:]
	if _, err := parseBridgeArgs(good); err != nil {
		t.Fatal(err)
	}
	without := func(key string) []string {
		i := slices.Index(good, key)
		return slices.Delete(slices.Clone(good), i, i+2)
	}
	for _, bad := range [][]string{
		nil, good[:len(good)-1], append(slices.Clone(good), "--wat", "x"), append(slices.Clone(good), "--agent", "x"),
		append(slices.Clone(good), "--host", "tmux"), without("--to"), without("--agent"), without("--instance"), without("--cli"),
	} {
		if _, err := parseBridgeArgs(bad); err == nil {
			t.Errorf("読んだ: %q", bad)
		}
	}
	var errOut bytes.Buffer
	if code := Run([]string{bridgeCommand}, strings.NewReader(message), &bytes.Buffer{}, &errOut, Deps{}); code != exitUsage {
		t.Errorf("終了コード %d", code)
	}
	contains(t, errOut.String(), "送っていません")
}
