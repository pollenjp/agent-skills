package launch

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"io"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

// 橋: 窓の「送る」のたびに、アプリが起こす側。文を標準入力で受け、agent が端末にいるときだけ打ち込む。
//
//	<橋> send --host <herdr|orca> --to <住所> --instance <印> --agent <pid@起動>,… --name <名前> --cli <hc.exe か orca.exe>
//
// agent が終わった端末はシェルのプロンプトに戻っていて、打った文がコマンドとして動く。端末の道具の報せだけでは守れない: Windows の hc は、
// agent が落ちた端末を、落ちる前の idle のまま出し、`hc send --if idle` もそこへ打ち込む。そこで、launcher を打った agent のプロセスその
// ものを見張り、終わっていれば打たない。
//
// 同じ端末で別の agent が動いていても (会話を立て直した後)、打たない: 報せからは、別の agent がいるのか、落ちた agent の報せが残って
// いるのかを見分けられない。新しい会話で窓を開き直せば、その agent を見張る橋になる。

const (
	bridgeCommand = "send"
	// 窓が送る文の頭。これで始まらない文は打たない: agent の入力欄は、/ や ! で始まる文を、文でなくコマンドとして動かす
	textPrefix = "[pJPD]"
	// アプリは 90 秒で橋を止める。その前に、わけを言って終わる
	sendTimeout = 80 * time.Second
	lookTimeout = 10 * time.Second
	// Windows のコマンドラインは 32,767 字まで。引数の quote と、文のほかの引数の分を残す
	maxCommandLine = 32000
	// 見てから打つまでに状態が変わったときに、見直す回数と間隔
	maxLooks  = 5
	lookPause = 100 * time.Millisecond
)

var (
	errAgentGone = errors.New("agent が終わった")
	errReplaced  = errors.New("端末の中身が替わった")
)

func (t *Target) bridgeArgs() []string {
	procs := make([]string, len(t.Agent))
	for i, p := range t.Agent {
		procs[i] = p.String()
	}
	return []string{
		bridgeCommand,
		"--host", t.Host,
		"--to", t.Address,
		"--instance", t.Instance,
		"--agent", strings.Join(procs, ","),
		"--name", t.Name,
		"--cli", t.CLI,
	}
}

func parseBridgeArgs(args []string) (*Target, error) {
	t := &Target{}
	fields := map[string]*string{
		"--host": &t.Host, "--to": &t.Address, "--instance": &t.Instance, "--name": &t.Name, "--cli": &t.CLI,
	}
	for len(args) > 0 {
		if len(args) == 1 {
			return nil, fmt.Errorf("%s に値がありません", args[0])
		}
		key, value := args[0], args[1]
		args = args[2:]
		if field, ok := fields[key]; ok {
			*field = value
			continue
		}
		if key != "--agent" {
			return nil, fmt.Errorf("知らない引数です: %s", key)
		}
		for s := range strings.SplitSeq(value, ",") {
			var p Proc
			if err := p.UnmarshalText([]byte(s)); err != nil {
				return nil, err
			}
			t.Agent = append(t.Agent, p)
		}
	}
	if _, ok := terminals[t.Host]; !ok {
		return nil, fmt.Errorf("--host は herdr か orca です: %q", t.Host)
	}
	for key, field := range fields {
		if *field == "" {
			return nil, fmt.Errorf("%s がありません", key)
		}
	}
	if len(t.Agent) == 0 {
		return nil, errors.New("--agent がありません")
	}
	return t, nil
}

// notice は、窓にそのまま出す文。何も打っていない誤りは notice にせずに返せば、deliver が「送っていません」を付ける。
type notice string

func (n notice) Error() string { return string(n) }

// runBridge は橋の入口。窓に出るのは標準エラーの文なので、短く、次にすることまで書く。
func runBridge(args []string, stdin io.Reader, stderr io.Writer, d Deps) int {
	t, err := parseBridgeArgs(args)
	if err != nil {
		_, _ = fmt.Fprintf(stderr, "送っていません。窓を開いた橋の引数が壊れています (%v)。窓を閉じて、開き直してください\n", err)
		return 2
	}
	_ = d.Contain() // できなくても、文は送れる。止めたときに Orca の CLI の子が残りうるだけ
	text, err := io.ReadAll(stdin)
	if err == nil {
		err = d.deliver(t, string(text))
	}
	if err != nil {
		_, _ = fmt.Fprintln(stderr, err)
		return 1
	}
	return 0
}

func checkText(text string) error {
	switch {
	case !utf8.ValidString(text):
		return errors.New("文が UTF-8 ではない")
	case !strings.HasPrefix(text, textPrefix):
		return fmt.Errorf("文が %s で始まっていない。窓の「送る」の文ではない", textPrefix)
	}
	// アプリは制御文字を落として渡す。残っていれば、端末でキーを押したのと同じに働きうる
	if i := strings.IndexFunc(text, func(r rune) bool { return unicode.IsControl(r) && r != '\n' && r != '\t' }); i >= 0 {
		return fmt.Errorf("文に制御文字 (%U) が入っている", []rune(text[i:])[0])
	}
	return nil
}

// deliver は、文を t の端末に打ち込む。誤りは notice。
func (d Deps) deliver(t *Target, text string) error {
	const reopen = "この窓を閉じて、今の会話で図の窓を開き直すよう頼んでください"
	notSent := func(format string, a ...any) error {
		return notice("送っていません。" + fmt.Sprintf(format, a...))
	}

	if err := checkText(text); err != nil {
		return notSent("%v", err)
	}
	gone, err := d.Watch(t.Agent)
	if errors.Is(err, errAgentGone) {
		return notSent("この窓を開いた agent (%s) は、もう終わっています。%s", t.Name, reopen)
	}
	if err != nil {
		return notSent("agent (%s) が動いているかを確かめられません (%v)", t.Name, err)
	}
	ctx, stop := context.WithCancelCause(context.Background())
	defer stop(nil)
	ctx, cancel := context.WithTimeout(ctx, sendTimeout)
	defer cancel()
	// 見張りは、打ち込みが終わるまで続ける。hc は、端末に人の書きかけがあると 1 分ほど待ってから打つ。その間に agent が終わったら
	// コマンドを止める (待っている hc send を止めれば、hc は打たない)
	go func() {
		select {
		case <-gone:
			stop(errAgentGone)
		case <-ctx.Done():
		}
	}()

	err = d.typeInto(ctx, t, text)
	select {
	case <-gone:
		return notice(fmt.Sprintf("送っている間に、agent (%s) が終わりました。文が届いたかは、端末で確かめてください", t.Name))
	default:
	}
	var said notice
	switch {
	case err == nil:
		return nil
	case errors.As(err, &said):
		return said
	case errors.Is(err, errAgentGone):
		return notSent("agent (%s) が終わろうとしているので、打ち込みを止めました。%s", t.Name, reopen)
	case ctx.Err() != nil:
		return unsure(fmt.Sprintf("%s の端末が %d 秒答えない", t.Name, int(sendTimeout.Seconds())))
	case errors.Is(err, errDraft):
		return notSent("端末 (%s) の入力欄に書きかけがあります。送るか消してから、もう一度「送る」を押してください", t.Name)
	case errors.Is(err, errBlocked):
		return notSent("agent (%s) が確認の画面か問いで止まっています。端末で答えてから、もう一度「送る」を押してください", t.Name)
	case errors.Is(err, errMoved):
		return notSent("agent (%s) の状態が続けて変わり、打ち込めませんでした。少し待って、もう一度「送る」を押してください", t.Name)
	case errors.Is(err, errReplaced):
		return notSent("%s の端末は、中身が替わっています。%s", t.Name, reopen)
	}
	return notSent("%s の端末に打ち込めませんでした (%v)", t.Name, err)
}

// typeInto は、端末を見て、打ってよければ打つ。
func (d Deps) typeInto(ctx context.Context, t *Target, text string) error {
	term := terminals[t.Host]
	run := d.runnerOf(t.CLI)
	var err error
	for range maxLooks {
		var seen view
		if seen, err = lookWithin(ctx, term, run, t.Address); err != nil {
			return err
		}
		if seen.instance != t.Instance {
			return errReplaced
		}
		switch seen.status {
		case statusIdle, statusWorking, statusDone, statusError, statusReady:
		case statusBlocked:
			return errBlocked
		default:
			return fmt.Errorf("agent が文を受け取れる状態かを確かめられない: %s", cmp.Or(seen.status, "状態を報せていない"))
		}
		if err = term.checkInput(ctx, run, t.Address); err != nil {
			return err
		}
		if err = term.send(ctx, run, t.Address, seen, text); !errors.Is(err, errMoved) {
			return err
		}
		pause(ctx, lookPause)
	}
	return err
}

func lookWithin(ctx context.Context, term terminal, run runner, address string) (view, error) {
	ctx, cancel := context.WithTimeoutCause(ctx, lookTimeout, fmt.Errorf("%s が %d 秒で答えない", term.exe, int(lookTimeout.Seconds())))
	defer cancel()
	return term.look(ctx, run, address)
}
