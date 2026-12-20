# hook (手順 5)

PR を出すコマンドの前に、確かめる commit に review の skill の印があるかを見て、無ければ止める。本体は repo の skill の
`scripts/cmd/pr_gate` (純 Go) で、agent ごとに違うのは登録の書き方だけ (入力と出力の形の違いは `--agent` で `pr_gate` が吸収する)。

## 止めるもの・通すもの

- 止める: gh が `pr create`・`pr new`・`pr ready` として起こされるコマンド。`&&`・`;`・`|` の後ろ、`bash -c '…'` (ほかの shell・
  `pwsh -Command`・`cmd /c`・`eval` も)・`$(…)`・`` `…` ``・展開される heredoc (終わりの印を引用符で囲まないもの) の中、包むコマンドの
  後ろ、`gh -R <repo>` も。draft の PR も止める
  - 包むコマンド: `env`・`sudo`・`doas`・`timeout`・`nice`・`ionice`・`stdbuf`・`xargs`・`time`・`exec`・`nohup`・`command`・
    `builtin`・`caffeinate` はオプション (と値) を読み飛ばした次の語、`op run`・`mise exec` は `--` の後ろ、`nix develop` は `-c`・
    `--command` の後ろ、`nix-shell` は `--run`・`--command` の中、`direnv exec <dir>` はその後ろを、起こされるコマンドとして見る
    (この並びは `cmd/pr_gate/main.go` の `WrapperOptions` と同じにする。この skill を配る repo の試験
    `skills/pjp-ref-review-builder/tests/docs_test.go` が比べる)
- 見る commit: `gh pr create --head <branch>` と `gh pr ready <branch>` はその branch、ほかは HEAD。repo は、コマンドの中の
  `cd`・`pushd` の先で決める (`$(…)` は書いた所で効いている cwd で見て、`( … )` の中の `cd` は外に漏らさない)
- 通す:
  - 見る commit に印がある (`pr_gate mark` が付けたもの)
  - コマンドに `REF_REVIEW_SKIP='<わけ>'` がある (わけが空なら止める)。PowerShell では `$env:REF_REVIEW_SKIP='<わけ>'; gh …`
    (`=` の前後に空白を置かない。PowerShell の `$env:X = gh …` は gh を流して代入するので、空白のある形はわけと読まない)
  - `gh pr ready --undo`、`--help`・`-h`・`--dry-run` を付けたもの、`gh pr ready <番号か URL>` (手元の commit と結べない)、
    手元に無い branch
  - 引用符の中の字 (`git commit -m 'gh pr create …'`)・コメント・終わりの印を引用符で囲んだ heredoc の本文
  - その repo の外 (ほかの repo・git の repo の外・`cd "$X"` のように行き先が読めない) で打つもの
- 落ちても止めない: 入力や引数が読めない・git が無い・SKILL.md が無いときは通す。Claude Code には終了コード 1 (止めない失敗。画面に
  注意が出る) を返し、Codex には 0 (Codex の文書は 0 と 2 のほかの扱いを書いていないので、止めない側に倒す)、agy には allow を返す
- `go` が動かないホストでは黙って通す: 登録の command は、`go` が無い・`go version` が 0 で終わらない (未導入の shim など)
  ときは `pr_gate` を起こさず、Claude Code・Codex には終了コード 0 で何も出さず、agy には allow だけを出す。そのホストで門を効かせるのは、
  ホストの側の hook の役目
- 見ないもの: `gh api` で PR を作るコマンド、ブラウザで作る PR

## 登録する (`hook-config`)

```sh
go -C <skills>/<skill>/scripts tool pr_gate hook-config --agent claude --write .claude/settings.json
go -C <skills>/<skill>/scripts tool pr_gate hook-config --agent agy --write .agents/hooks.json    # Antigravity を使う repo
go -C <skills>/<skill>/scripts tool pr_gate hook-config --agent codex --write .codex/hooks.json   # Codex を使う repo
go -C <skills>/<skill>/scripts tool pr_gate hook-config --agent claude                           # 書かずに出すだけ
```

- `--write` は、ファイルの中のほかの設定 (permissions・ほかの hook・ほかの skill の `pr_gate`) を残して足す。前に足した同じ
  skill・同じ agent の hook (旧 Python 版の登録も含む) は差し替えるので、2 回流しても重ならない。JSON として読めないファイルには
  書かない。書くときは JSON として読み直して書く (字下げは 2 にそろう)
- パスは書くファイルの置き場所から数える: Claude Code は `.claude/settings.json` の 2 つ上 (project のディレクトリ。repo の中の
  別の project で Claude Code を起こすなら、その project の `.claude/settings.json` に書く)、agy は `.agents/hooks.json` の 1 つ上
  (hook を流すディレクトリ)、Codex は git の root。`--write` を付けずに出すときは git の root から数える
- Claude Code は project の `.claude/settings.json` (commit する設定) に書く。`.claude/settings.local.json` (人ごとの設定) には書かない
- 登録の command は手で書き直さない。Claude Code は hook の終了コード 2 を「止める」と読む。`go -C <dir> tool pr_gate hook` を素で書くと、
  script の無い commit (skill を足す前の commit への checkout・bisect・rebase の途中) では `go` が非 0 で落ちうる。出す command は、
  `cmd/pr_gate/main.go` が無い・`go` が動かないときは何もせずに通し、`pr_gate` が落ちたら 1 にする。`go` が動くかの確かめ
  (`go version`) は、hook の入力 (stdin) を読ませず、出力も捨てる
- 前の版の `hook-config` で書いた登録 (`go` が動くかを確かめない形・旧 Python 版の形) は、`check-hook` が NG を出す。
  `hook-config --write` で書き直す

出す command の形 (`<path>` は、上の数え方で見た `<skills>/<skill>/scripts` のパス。timeout は 30 秒):

- Claude Code: `.claude/settings.json` の `hooks.PreToolUse` に、matcher `Bash|PowerShell` で (Windows の PowerShell tool で
  流すコマンドも見る。入力は Bash と同じ `tool_input.command`)

  ```sh
  d="$CLAUDE_PROJECT_DIR"/<path>; [ -f "$d/cmd/pr_gate/main.go" ] || exit 0; go version </dev/null >/dev/null 2>&1 || exit 0; go -C "$d" tool pr_gate hook --agent claude || exit 1
  ```

- Codex CLI: `.codex/hooks.json` の `hooks.PreToolUse` に、matcher `Bash|shell|exec_command|shell_command` で

  ```sh
  d="$(git rev-parse --show-toplevel 2>/dev/null)"/<path>; [ -f "$d/cmd/pr_gate/main.go" ] || exit 0; go version </dev/null >/dev/null 2>&1 || exit 0; go -C "$d" tool pr_gate hook --agent codex || exit 0
  ```

- Antigravity: `.agents/hooks.json` の `<skill>.PreToolUse` に、matcher `run_command` で。agy は `.agents/` を cwd にして hook を
  流すので、パスはそこから数える (`../.claude/skills/…` のように `../` で始まる)

  ```sh
  d=<path>; [ -f "$d/cmd/pr_gate/main.go" ] || { echo '{"decision":"allow"}'; exit 0; }; go version </dev/null >/dev/null 2>&1 || { echo '{"decision":"allow"}'; exit 0; }; go -C "$d" tool pr_gate hook --agent agy || echo '{"decision":"allow"}'
  ```

- hook の `if` (permission の書き方でコマンドを絞る欄) は使わない。版によっては無く、絞り方も `pr_gate` の見分け (引用符・heredoc・
  `bash -c`・`cd`) より粗い。`pr_gate` は gh pr でないコマンドをすぐ通す (2 回目以降は Go のビルドキャッシュで高速に起動する)
- `$CLAUDE_PROJECT_DIR` は Claude Code を起こした project のディレクトリ。会話が別の repo で gh を打っても、`pr_gate` はコマンドの
  cwd (と `cd` の先) の repo がこの repo でなければ通す
- Codex は、足した hook (と中身を変えた hook) を信頼するまで流さないことがある。`/hooks` で信頼する
- 3 つの agent の hook のほかの違い (入力の形・ツールの名前) は `pjp:repo-multi-agent` の hooks の節
- Windows: command は POSIX の shell の書き方。hook を PowerShell や `cmd /c` で流す agent では読めずに落ち、止めない (Claude Code
  は Git Bash があれば、PowerShell tool の呼び出しの hook も Git Bash で流す)。Go (`go.exe`) が PATH にあれば Windows でもそのまま門が
  効き、Go を入れていないホストでは command は黙って通す
- PowerShell tool のコマンドも sh の字句として読む (`;`・`|`・`&`・引用符はそのまま読める)。PowerShell にしか無い書き方 (行を
  継ぐ `` ` ``・here-string) では見誤ることがある
- matcher の当たり方は agent の決まりに従う。Claude Code は、`*`・空・省略は全部、英数字・`_`・`-`・空白・`,`・`|` だけなら
  `|` か `,` で区切った名前の完全一致、ほかは JavaScript の正規表現で名前のどこかに当てる。Codex は shell のコマンドも
  `exec_command` も `Bash` として当てる (hook-config が並べるほかの名前は、前の版の名前)

## 確かめる

`check-hook` は、登録の matcher が、その agent のコマンドを流すツール (上の「出す command の形」の matcher に並ぶもの。空と `*`
は全部に当たる) のどれにも当たるかを見て、登録した command をそのまま (`sh -c` で、agent と同じ cwd と `$CLAUDE_PROJECT_DIR` で)
流し、`gh pr create` を止め、`REF_REVIEW_SKIP='…' gh pr create` と `ls` を通すかを見る。印のある HEAD でも、止める側を確かめる
(印を見ないで流す)。matcher が当たらないと hook が起きず、登録のパスが違うとファイルが見つからず、どちらも黙って通るので、
ここで見つける。続けて、PATH の頭に 0 でない値で終わる `go` (と `python3`) の stub を置いて流し、`gh pr create` を黙って通すか
(Claude Code・Codex は終了コード 0 で何も出さない、agy は allow だけ) を見る。

```sh
scripts_dir=<skills>/<skill>/scripts
go -C "$scripts_dir" tool pr_gate check-hook --agent claude --settings .claude/settings.json
go -C "$scripts_dir" tool pr_gate check-hook --agent agy --settings .agents/hooks.json     # 登録したなら
go -C "$scripts_dir" tool pr_gate check-hook --agent codex --settings .codex/hooks.json    # 登録したなら
go -C "$scripts_dir" tool pr_gate status                                                   # 今の HEAD に印があるか (あれば 0)
```

- 本物の gh pr create で試さない (hook が効いていなければ PR ができる)。Claude Code では `/hooks` で登録が読み込まれたかを見る
  (設定を変えたら、会話を始め直すか `/hooks` で読み込ませる)
