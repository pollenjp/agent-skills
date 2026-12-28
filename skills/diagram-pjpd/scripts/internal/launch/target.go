package launch

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"
)

// Proc は 1 つのプロセス。pid は終わると使い回されるので、起動の時刻と組で同じものかを見る。
type Proc struct {
	PID   uint32
	Start uint64 // 起動の時刻 (Windows の FILETIME の値のまま。比べるだけで、時刻には直さない)
	Name  string // 実行ファイル名 (claude.exe)。控えと橋の引数には書かない
}

func (p Proc) same(q Proc) bool {
	return p.PID == q.PID && p.Start == q.Start
}

// String は、橋の引数と控えに書く形 (<pid>@<起動>)。
func (p Proc) String() string {
	return fmt.Sprintf("%d@%d", p.PID, p.Start)
}

// MarshalText と UnmarshalText で、控えの JSON にも String の形で書く。
func (p Proc) MarshalText() ([]byte, error) {
	return []byte(p.String()), nil
}

// UnmarshalText は String の形を読む。
func (p *Proc) UnmarshalText(text []byte) error {
	pid, start, ok := strings.Cut(string(text), "@")
	n, err := strconv.ParseUint(pid, 10, 32)
	if !ok || err != nil || n == 0 {
		return fmt.Errorf("<pid>@<起動> の形ではありません: %q", text)
	}
	s, err := strconv.ParseUint(start, 10, 64)
	if err != nil {
		return fmt.Errorf("<pid>@<起動> の形ではありません: %q", text)
	}
	*p = Proc{PID: uint32(n), Start: s}
	return nil
}

func sameProcs(a, b []Proc) bool {
	return slices.EqualFunc(a, b, Proc.same)
}

// startMillis は、起動の時刻を 1970 年からのミリ秒で返す (FILETIME は 1601 年からの 100 ナノ秒)。
func (p Proc) startMillis() int64 {
	return int64(p.Start/10_000) - 11_644_473_600_000
}

// stem は、実行ファイル名から .exe を除いた小文字。
func stem(name string) string {
	return strings.TrimSuffix(strings.ToLower(name), ".exe")
}

// agentName は、対話の agent の実行ファイルなら、人に見せる名前を返す。包む起動役 (dotfiles の claude-….exe など) は含めない。
func agentName(p Proc) (string, bool) {
	switch s := stem(p.Name); {
	case s == "claude":
		return "Claude Code", true
	case s == "agy":
		return "Antigravity", true
	case s == "codex" || strings.HasPrefix(s, "codex-x86_64-") || strings.HasPrefix(s, "codex-aarch64-"):
		return "Codex", true
	}
	return "", false
}

// agentUnder は、launcher から端末の根まで並べた親子 inside (根が最後) から、launcher を打った agent を選び、その名前と、端末の根から
// agent までのプロセスを返す。間には、agent を起こしたシェルと起動役が入る。どれか 1 つでも終われば、端末はシェルのプロンプトに戻って
// いるか、もう無い。
func agentUnder(inside []Proc) (name string, procs []Proc, ok bool) {
	// 根に近い側から探す。agent が別の agent を中で起こしていても、端末の入力欄を持つのは外側の agent
	for i := len(inside) - 1; i > 0; i-- {
		if name, ok := agentName(inside[i]); ok {
			procs := slices.Clone(inside[i:])
			slices.Reverse(procs)
			return name, procs, true
		}
	}
	return "", nil, false
}

// Target は、窓の「送る」の文を打ち込む先。橋の引数になり、控えにも写す。
type Target struct {
	Host    string `json:"host"`    // 端末の道具 (herdr・orca)
	Address string `json:"address"` // 端末の住所 (herdr は t1b、Orca は term_…)
	// 端末の中身の印 (herdr は根のプロセスの pid、Orca は incarnationId)。住所が同じでも、これが違えば中身の替わった端末
	Instance string `json:"instance"`
	Agent    []Proc `json:"agent"` // 端末の根から agent まで (agentUnder)
	Name     string `json:"name"`  // 人に見せる名前 (Claude Code (t1b))
	CLI      string `json:"-"`     // hc.exe か orca.exe の絶対パス
}

func (t *Target) same(u *Target) bool {
	if t == nil || u == nil {
		return t == u
	}
	return t.Host == u.Host && t.Address == u.Address && t.Instance == u.Instance && sameProcs(t.Agent, u.Agent)
}

// findTarget は、この launcher を打った agent の端末を返す。決まらなければ nil と、そのわけ。
//
// env の住所だけでは決めない。端末の道具を別の端末の中から起こすと、外の端末の env が中の端末へ漏れる。いちばん近い端末の道具を親子で
// 決め、その道具の env の住所を使う。
func (d Deps) findTarget() (*Target, string) {
	chain, err := d.Ancestors()
	if err != nil {
		return nil, fmt.Sprintf("プロセスの親子を辿れない: %v", err)
	}
	// Orca は、端末の根のプロセスを答えない。端末の中のプログラムを起こす Orca のプロセスのすぐ下を、根とみる
	orca := slices.IndexFunc(chain, func(p Proc) bool { s := stem(p.Name); return s == "orca" || s == "orca-terminal-host" })
	why := "herdr (hc) か Orca の端末の中で動いていない"

	// hc は、端末の根の pid を答える。それが Orca より近い親にあれば、hc の端末の中 (hc のプロセスの名前は、起こし方で変わる)
	if address := strings.TrimSpace(d.getenv("HC_TERMINAL_ID")); address != "" {
		t, seen, err := d.lookAt(hostHerdr, address)
		if err != nil {
			why = err.Error()
		} else {
			root := slices.IndexFunc(chain, func(p Proc) bool { return fmt.Sprint(p.PID) == t.Instance })
			if root > 0 && (orca < 0 || root < orca) {
				return d.seat(t, seen, chain[:root+1], address)
			}
			why = fmt.Sprintf("この launcher が、HC_TERMINAL_ID の端末 %s の中で打たれたことを確かめられない", address)
		}
	}
	if orca < 0 || slices.ContainsFunc(chain[:orca], func(p Proc) bool { s := stem(p.Name); return s == "hc" || s == "herdr-core" }) {
		return nil, why
	}
	address := strings.TrimSpace(d.getenv("ORCA_TERMINAL_HANDLE"))
	if address == "" {
		return nil, "Orca の端末の中だが、ORCA_TERMINAL_HANDLE がない"
	}
	t, seen, err := d.lookAt(hostOrca, address)
	if err != nil {
		return nil, err.Error()
	}
	return d.seat(t, seen, chain[:orca], "Orca") // Orca の住所は長く、人が見ても分からない
}

// lookAt は、host の端末 address を見て、送り先の、agent のほかの欄を埋める。
func (d Deps) lookAt(host, address string) (*Target, view, error) {
	term := terminals[host]
	cli, err := d.LookPath(term.exe)
	if err != nil {
		return nil, view{}, fmt.Errorf("%s が PATH にない", term.exe)
	}
	var seen view
	for range 3 { // Orca は、確かめが間に合わないと、止まっているかを答えない
		seen, err = lookWithin(context.Background(), term, d.runnerOf(cli), address)
		if err != nil || seen.status != "" {
			break
		}
		time.Sleep(lookPause)
	}
	if err == nil && seen.instance == "" {
		err = errors.New("中身の印がない")
	}
	if err != nil {
		return nil, view{}, fmt.Errorf("端末 %s の様子を見られない: %w", address, err)
	}
	return &Target{Host: host, Address: address, Instance: seen.instance, CLI: cli}, seen, nil
}

// seat は、端末の中の親子 inside (根が最後) から agent を選び、窓の文を受け取れるなら、送り先の agent の欄を埋める。
func (d Deps) seat(t *Target, seen view, inside []Proc, where string) (*Target, string) {
	name, procs, ok := agentUnder(inside)
	if !ok {
		return nil, "この端末で、知っている agent (claude・agy・codex) が動いていない"
	}
	// 端末から別の窓 (Start-Process・エディタの中の端末など) を起こすと、親子も env も元の端末につながったまま、入力欄だけが別になる
	agent := procs[len(procs)-1]
	home, err := d.Console(procs[0])
	at, atErr := d.Console(agent)
	if err := errors.Join(err, atErr); err != nil {
		return nil, fmt.Sprintf("agent がどの窓にいるかを確かめられない: %v", err)
	}
	if at == 0 || at != home {
		return nil, fmt.Sprintf("agent は、端末 %s から起こした別の窓にいる", t.Address)
	}
	// agent の起動より前の報せは、同じ端末で落ちた前の agent のもの
	if seen.status == "" || seen.since != 0 && seen.since < agent.startMillis() {
		return nil, fmt.Sprintf("端末 %s の agent が状態を報せていないので、確認の画面で止まっていても見分けられない", t.Address)
	}
	t.Agent, t.Name = procs, fmt.Sprintf("%s (%s)", name, where)
	return t, ""
}
