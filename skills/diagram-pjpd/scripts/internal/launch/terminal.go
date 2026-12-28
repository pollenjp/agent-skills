package launch

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

// view は、端末の道具から見た端末の今。
type view struct {
	instance string
	// 端末の道具が見た agent の状態。空なら、道具から agent が見えていない (報せていない)。blocked は、確認の画面か問いで止まっている
	status string
	since  int64  // その状態に変わった時刻 (1970 年からのミリ秒。分からなければ 0)
	turn   uint64 // 答え終えるたびに増える数 (herdr だけ)
}

const (
	statusIdle    = "idle"
	statusWorking = "working"
	statusDone    = "done"  // ターンを終えて待っている (idle とは別の語)
	statusError   = "error" // 誤りで止まって待っている
	statusBlocked = "blocked"
	statusReady   = "ready" // Orca。agent がいて、確認の画面でない (動いているかは分けて見ない)
)

// 何も打たずに終わったわけ。
var (
	errMoved   = errors.New("見てから打つまでに、端末の状態が変わった")
	errBlocked = errors.New("agent が確認の画面か問いで止まっている")
	errDraft   = errors.New("端末の入力欄に書きかけがある")
)

// unsure は、打つ口が、打ったかどうかの分からない終わり方をした。
func unsure(why any) error {
	return notice(fmt.Sprintf("文が端末に届いたかが分かりません (%v)。端末で確かめてから、送り直してください", why))
}

const (
	hostHerdr = "herdr"
	hostOrca  = "orca"
)

// terminal は、端末の道具 1 つ分の口。
type terminal struct {
	exe string // CLI の実行ファイル名
	// 端末の今を見る。読むだけで、端末には何も打たない
	look func(ctx context.Context, run runner, address string) (view, error)
	// 入力欄に、文をその続きに打ってはいけない書きかけがあれば errDraft
	checkInput func(ctx context.Context, run runner, address string) error
	// 文を打ち込んで Enter を押す。seen は直前に見たもの。届いたかが分からない誤りは notice で返し、ほかの誤りは、何も打っていない
	send func(ctx context.Context, run runner, address string, seen view, text string) error
}

var terminals = map[string]terminal{
	hostHerdr: {exe: "hc.exe", look: lookHerdr, checkInput: checkInputHerdr, send: sendHerdr},
	hostOrca:  {exe: "orca.exe", look: lookOrca, checkInput: checkInputOrca, send: sendOrca},
}

// output は、CLI が終わったときの出力と終了コード。
type output struct {
	stdout, stderr []byte
	code           int
}

// runner は、端末の道具の CLI をシェルを通さずに起こして、終わるのを待つ。誤りは、起こせなかったとき (startError) と、ctx で止めたとき
// (context.Cause)。
type runner func(ctx context.Context, args ...string) (output, error)

type startError struct{ error }

func (e *startError) Unwrap() error { return e.error }

// herdr の `hc get --json` の答えのうち、使う欄。
type hcTerminal struct {
	PID      uint32 `json:"pid"`
	State    string `json:"state"`
	Turn     uint64 `json:"turn"`
	StatusMS int64  `json:"status_ms"`
	Status   *struct {
		State string `json:"state"`
	} `json:"status"`
}

func lookHerdr(ctx context.Context, run runner, address string) (view, error) {
	out, err := run(ctx, "get", "--json", "--", address)
	if err != nil {
		return view{}, err
	}
	if out.code != 0 {
		_, err := hcError(out)
		return view{}, err
	}
	var t hcTerminal
	if err := json.Unmarshal(out.stdout, &t); err != nil {
		return view{}, fmt.Errorf("hc get の答えを読めない: %w", err)
	}
	if t.State != "live" || t.PID == 0 {
		return view{}, fmt.Errorf("端末 %s は終わっている", address)
	}
	v := view{instance: fmt.Sprint(t.PID), turn: t.Turn}
	if t.Status != nil {
		v.status, v.since = t.Status.State, t.StatusMS
	}
	return v, nil
}

func checkInputHerdr(ctx context.Context, run runner, address string) error {
	out, err := run(ctx, "read", "--lines", "0", "--", address)
	if err != nil {
		return err
	}
	if out.code != 0 {
		_, err := hcError(out)
		return err
	}
	if holdsCommand(string(out.stdout)) {
		return errDraft
	}
	return nil
}

// holdsCommand は、画面の入力欄に、/ か ! で始まる書きかけがあるか。
//
// hc は人の書きかけを待つが、最後の打鍵から 1 分たてば、その続きに打つ。ふつうの書きかけなら文の頭に付くだけだが、/ や ! で始まる書きかけに
// 続けると、文ごとコマンドとして動く。入力欄は、プロンプトの字 (❯ Claude Code・> Antigravity・› Codex・! シェルの入力) で始まる行のうち、
// 画面のいちばん下のものとみる。ふつうの書きかけは、何も書いていないときの案内の字と見分けられないので、見ない。
func holdsCommand(screen string) bool {
	lines := strings.Split(screen, "\n")
	for i := len(lines) - 1; i >= 0; i-- {
		// 頭か、枠の罫線の次にある字だけを見る。2 行目から後の字下げした行は、文の中の ! や > でありうる
		line := strings.TrimLeftFunc(lines[i], func(r rune) bool { return '\u2500' <= r && r <= '\u259F' })
		line = strings.TrimPrefix(line, " ")
		prompt, size := utf8.DecodeRuneInString(line)
		rest := line[size:]
		if !strings.ContainsRune("❯>›!", prompt) || rest != "" && rest == strings.TrimLeftFunc(rest, unicode.IsSpace) {
			continue
		}
		rest = strings.TrimSpace(rest)
		return prompt == '!' || strings.HasPrefix(rest, "/") || strings.HasPrefix(rest, "!")
	}
	return false
}

// startWait は、打ち込んだ後に agent が動き出すのを待つ長さ。hc send も、その前に数秒待っている。
var startWait = 6 * time.Second

func sendHerdr(ctx context.Context, run runner, address string, seen view, text string) error {
	args := []string{"send", "--json"}
	// 見た状態のままのときだけ打たせる。--if が受けるのはこの 2 つだけで、done・error には付けられない (blocked は --if が無くても断る)
	if seen.status == statusIdle || seen.status == statusWorking {
		args = append(args, "--if", seen.status)
	}
	sending, stop := context.WithCancelCause(ctx)
	defer stop(nil)
	go keepLooking(sending, run, address, seen, stop)
	out, err := run(sending, append(args, "--", address, text)...)
	if err != nil {
		return err
	}
	if out.code != 0 {
		kind, err := hcError(out)
		if errors.Is(err, errMoved) || errors.Is(err, errBlocked) || slices.Contains(hcRefusals, kind) {
			return err
		}
		return unsure(err)
	}
	var sent struct {
		Started *bool  `json:"started"`
		Turn    uint64 `json:"turn"`
	}
	if err := json.Unmarshal(out.stdout, &sent); err != nil {
		return unsure(fmt.Sprintf("hc send の答えを読めない: %v", err))
	}
	if seen.status == statusWorking || sent.Started == nil || *sent.Started {
		return nil
	}
	return waitStart(ctx, run, address, view{status: seen.status, turn: sent.Turn})
}

// lookAgain は、打ち込みを待つ間に見直す間隔。
var lookAgain = 500 * time.Millisecond

// keepLooking は、hc send が人の書きかけを待つ間、端末を見直し、打ってはいけなくなったら stop で止める (待っている hc send を止めれば、hc は
// 打たない)。hc 自身も打つ直前に状態を見直すが、done・error から報せが消えた (agent が終わりかけている) ときと、入力欄の中身は見ない。
func keepLooking(ctx context.Context, run runner, address string, before view, stop context.CancelCauseFunc) {
	for {
		if pause(ctx, lookAgain); ctx.Err() != nil {
			return
		}
		now, err := lookHerdr(ctx, run, address)
		switch {
		case err != nil: // 見直せないだけでは止めない。hc も自分で見ている
		case before.status != statusWorking && (now.status == statusWorking || now.turn != before.turn):
			return // もう打ち込んで、agent が動き出した
		case now.status == "" || now.instance != before.instance:
			stop(errAgentGone)
		case errors.Is(checkInputHerdr(ctx, run, address), errDraft):
			stop(errDraft)
		}
	}
}

// waitStart は、待っていた agent が、打ち込んだ文で動き出すのを見届ける。Windows の Codex は、続けて届いた長い文の終わりの Enter を
// 改行と読むことがあり、文が入力欄に残る。
func waitStart(ctx context.Context, run runner, address string, before view) error {
	end := time.Now().Add(startWait)
	for {
		now, err := lookHerdr(ctx, run, address)
		if err != nil {
			return unsure(err)
		}
		if now.status != before.status || now.turn != before.turn {
			return nil
		}
		if time.Now().After(end) {
			return notice("文を端末に打ち込みましたが、agent が動き出していません。端末の入力欄に文が残っていたら、そこで Enter を押してください (もう一度「送る」を押すと、文が二重に入ります)")
		}
		pause(ctx, 300*time.Millisecond)
	}
}

func pause(ctx context.Context, d time.Duration) {
	select {
	case <-time.After(d):
	case <-ctx.Done():
	}
}

// hcRefusals は、hc が何も打たずに断る kind (errMoved・errBlocked のほか)。ほかの kind (unavailable など) は、打った後に途切れたのかもしれない。
var hcRefusals = []string{"not_found", "machine_unknown", "finished", "invalid_params", "config"}

// hcError は、hc が標準エラーに出す {"error":{"kind","message"}} から誤りを作る。
func hcError(out output) (kind string, err error) {
	var e struct {
		Error struct {
			Kind    string `json:"kind"`
			Message string `json:"message"`
		} `json:"error"`
	}
	if json.Unmarshal(out.stderr, &e) != nil || e.Error.Kind == "" {
		return "", fmt.Errorf("hc が終了コード %d で終わった: %s", out.code, lastLine(out))
	}
	switch e.Error.Kind {
	case "blocked":
		err = errBlocked
	case "status_mismatch":
		err = errMoved
	default:
		err = fmt.Errorf("hc: %s", e.Error.Message)
	}
	return e.Error.Kind, err
}

// orca の --json の答えの包み。
type orcaReply struct {
	OK    bool `json:"ok"`
	Error struct {
		Code    string `json:"code"`
		Message string `json:"message"`
	} `json:"error"`
	Result struct {
		Terminal struct {
			IncarnationID string `json:"incarnationId"`
			AgentIdentity string `json:"agentIdentity"`
			// object は、確認の画面か問いで止まっている。null は、見て、止まっていなかった。欄が無ければ、Orca は見ていない
			AgentWait json.RawMessage `json:"agentWait"`
			Connected bool            `json:"connected"`
			Writable  bool            `json:"writable"`
			Orphaned  bool            `json:"orphaned"`
			Draft     string          `json:"draft"` // 入力欄の書きかけ (terminal read だけ)
		} `json:"terminal"`
		Send struct {
			Accepted      bool   `json:"accepted"`
			RefusedReason string `json:"refusedReason"`
		} `json:"send"`
	} `json:"result"`
}

func askOrca(ctx context.Context, run runner, args ...string) (orcaReply, error) {
	out, err := run(ctx, append(args, "--json")...)
	if err != nil {
		return orcaReply{}, err
	}
	var r orcaReply
	if json.Unmarshal(out.stdout, &r) != nil {
		return orcaReply{}, fmt.Errorf("orca が終了コード %d で終わった: %s", out.code, lastLine(out))
	}
	if !r.OK {
		if r.Error.Code == "agent_prompt_blocked" {
			return orcaReply{}, errBlocked
		}
		return r, fmt.Errorf("orca: %s (%s)", r.Error.Message, r.Error.Code)
	}
	return r, nil
}

func lookOrca(ctx context.Context, run runner, address string) (view, error) {
	r, err := askOrca(ctx, run, "terminal", "show", "--terminal", address)
	if err != nil {
		return view{}, err
	}
	t := r.Result.Terminal
	if !t.Connected || !t.Writable || t.Orphaned {
		return view{}, fmt.Errorf("端末 %s は閉じているか、書き込めない", address)
	}
	v := view{instance: t.IncarnationID}
	switch {
	case strings.HasPrefix(string(t.AgentWait), "{"):
		v.status = statusBlocked
	case t.AgentIdentity != "" && string(t.AgentWait) == "null":
		v.status = statusReady
	}
	return v, nil
}

// checkInputOrca は、どんな書きかけでも断る。orca は書きかけを待たず、その続きに打つ。
func checkInputOrca(ctx context.Context, run runner, address string) error {
	r, err := askOrca(ctx, run, "terminal", "read", "--terminal", address, "--screen", "--limit", "1")
	if err == nil && r.Result.Terminal.Draft != "" {
		err = errDraft
	}
	return err
}

// orcaRefusals は、orca が何も打たずに断る誤りの code (agent_prompt_blocked のほか)。
var orcaRefusals = []string{"terminal_handle_stale", "terminal_not_writable", "terminal_gone", "terminal_exited"}

func sendOrca(ctx context.Context, run runner, address string, _ view, text string) error {
	// agent が見えない端末では、orca はシェルへ打つのと同じに文を打つ。断らせる引数は無いので、守りは呼ぶ前に見たものだけ
	r, err := askOrca(ctx, run, "terminal", "send", "--terminal", address, "--text", text, "--enter")
	if err != nil {
		var notRun *startError
		if errors.Is(err, errBlocked) || slices.Contains(orcaRefusals, r.Error.Code) || errors.As(err, &notRun) || ctx.Err() != nil {
			return err
		}
		return unsure(err)
	}
	if s := r.Result.Send; !s.Accepted {
		if slices.Contains([]string{"permission", "approval-unseen"}, s.RefusedReason) {
			return errBlocked
		}
		return fmt.Errorf("orca が断った: %s", cmp.Or(s.RefusedReason, "わけは不明"))
	}
	return nil
}

func lastLine(out output) string {
	for _, b := range [][]byte{out.stderr, out.stdout} {
		if s := strings.TrimSpace(string(b)); s != "" {
			return s[strings.LastIndexByte(s, '\n')+1:]
		}
	}
	return "(出力なし)"
}
