# hook (手順 5)

PR を出すコマンドの前に、確かめる commit に review の skill の印があるかを見て、無ければ止める。本体は repo の skill の
`scripts/pr_gate.py` で、agent ごとに違うのは登録の書き方だけ (入力と出力の形の違いは `--agent` で `pr_gate.py` が吸収する)。

## 止めるもの・通すもの

- 止める: gh が `pr create`・`pr new`・`pr ready` として起こされるコマンド。`&&`・`;`・`|` の後ろ、`bash -c '…'` (ほかの shell・
  `pwsh -Command`・`cmd /c`・`eval` も)・`$(…)`・`` `…` ``・展開される heredoc (終わりの印を引用符で囲まないもの) の中、包むコマンドの
  後ろ、`gh -R <repo>` も。draft の PR も止める
  - 包むコマンド: `env`・`sudo`・`doas`・`timeout`・`nice`・`ionice`・`stdbuf`・`xargs`・`time`・`exec`・`nohup`・`command`・
    `builtin`・`caffeinate` はオプション (と値) を読み飛ばした次の語、`op run`・`mise exec` は `--` の後ろ、`nix develop` は `-c`・
    `--command` の後ろ、`nix-shell` は `--run`・`--command` の中、`direnv exec <dir>` はその後ろを、起こされるコマンドとして見る
    (この並びは `pr_gate.py` の `WRAPPER_OPTIONS` と同じにする。この skill を配る repo の試験
    `skills/pjp-ref-review-builder/tests/test_docs.py` が比べる)
- 見る commit: `gh pr create --head <branch>` と `gh pr ready <branch>` はその branch、ほかは HEAD。repo は、コマンドの中の
  `cd`・`pushd` の先で決める (`$(…)` は書いた所で効いている cwd で見て、`( … )` の中の `cd` は外に漏らさない)
- 通す:
  - 見る commit に印がある (`pr_gate.py mark` が付けたもの)
  - コマンドに `REF_REVIEW_SKIP='<わけ>'` がある (わけが空なら止める)。PowerShell では `$env:REF_REVIEW_SKIP='<わけ>'; gh …`
    (`=` の前後に空白を置かない。PowerShell の `$env:X = gh …` は gh を流して代入するので、空白のある形はわけと読まない)
  - `gh pr ready --undo`、`--help`・`-h`・`--dry-run` を付けたもの、`gh pr ready <番号か URL>` (手元の commit と結べない)、
    手元に無い branch
  - 引用符の中の字 (`git commit -m 'gh pr create …'`)・コメント・終わりの印を引用符で囲んだ heredoc の本文
  - その repo の外 (ほかの repo・git の repo の外・`cd "$X"` のように行き先が読めない) で打つもの
- 落ちても止めない: 入力や引数が読めない・git が無い・SKILL.md が無いときは通す。Claude Code には終了コード 1 (止めない失敗。画面に
  注意が出る) を返し、Codex には 0 (Codex の文書は 0 と 2 のほかの扱いを書いていないので、止めない側に倒す)、agy には allow を返す
- python3 が動かないホストでは黙って通す: 登録の command は、`python3` が無い・何もしない呼び出し (`python3 -c ''`) が 0 で終わらない
  ときは `pr_gate.py` を起こさず、Claude Code・Codex には終了コード 0 で何も出さず、agy には allow だけを出す (Windows の
  `python3` は、Python を入れていなければ Microsoft Store へ誘う stub で、0 でない値で終わる。止めない失敗にすると、Bash を
  打つたびに画面に失敗が出る)。そのホストで門を効かせるのは、ホストの側の hook の役目 (下の「Windows」)
- 見ないもの: `gh api` で PR を作るコマンド、ブラウザで作る PR

## 登録する (`hook-config`)

```sh
python3 <skills>/<skill>/scripts/pr_gate.py hook-config --agent claude --write .claude/settings.json
python3 <skills>/<skill>/scripts/pr_gate.py hook-config --agent agy --write .agents/hooks.json    # Antigravity を使う repo
python3 <skills>/<skill>/scripts/pr_gate.py hook-config --agent codex --write .codex/hooks.json   # Codex を使う repo
python3 <skills>/<skill>/scripts/pr_gate.py hook-config --agent claude                           # 書かずに出すだけ
```

- `--write` は、ファイルの中のほかの設定 (permissions・ほかの hook・ほかの skill の `pr_gate.py`) を残して足す。前に足した同じ
  skill・同じ agent の hook は差し替えるので、2 回流しても重ならない。JSON として読めないファイルには書かない。書くときは JSON として
  読み直して書く (字下げは 2 にそろう)
- パスは書くファイルの置き場所から数える: Claude Code は `.claude/settings.json` の 2 つ上 (project のディレクトリ。repo の中の
  別の project で Claude Code を起こすなら、その project の `.claude/settings.json` に書く)、agy は `.agents/hooks.json` の 1 つ上
  (hook を流すディレクトリ)、Codex は git の root。`--write` を付けずに出すときは git の root から数える
- Claude Code は project の `.claude/settings.json` (commit する設定) に書く。`.claude/settings.local.json` (人ごとの設定) には書かない
- 登録の command は手で書き直さない。Claude Code は hook の終了コード 2 を「止める」と読む。`python3 <script> hook` を素で書くと、
  script の無い commit (skill を足す前の commit への checkout・bisect・rebase の途中) では python が 2 で終わり、Bash が全部
  止まって、戻す `git switch` も打てなくなる。出す command は、script が無い・python3 が動かないときは何もせずに通し、python が
  落ちたら 1 にする。python3 が動くかの確かめ (`python3 -c ''`) は、hook の入力 (stdin) を読ませず、出力も捨てる
- 前の版の `hook-config` で書いた登録 (python3 が動くかを確かめない形) は、`check-hook` が NG を出す。`hook-config --write` で
  書き直す

出す command の形 (`<path>` は、上の数え方で見た `pr_gate.py` のパス。timeout は 30 秒):

- Claude Code: `.claude/settings.json` の `hooks.PreToolUse` に、matcher `Bash|PowerShell` で (Windows の PowerShell tool で
  流すコマンドも見る。入力は Bash と同じ `tool_input.command`)

  ```sh
  f="$CLAUDE_PROJECT_DIR"/<path>; [ -f "$f" ] || exit 0; python3 -c '' </dev/null >/dev/null 2>&1 || exit 0; python3 "$f" hook --agent claude || exit 1
  ```

- Codex CLI: `.codex/hooks.json` の `hooks.PreToolUse` に、matcher `Bash|shell|exec_command|shell_command` で

  ```sh
  f="$(git rev-parse --show-toplevel 2>/dev/null)"/<path>; [ -f "$f" ] || exit 0; python3 -c '' </dev/null >/dev/null 2>&1 || exit 0; python3 "$f" hook --agent codex || exit 0
  ```

- Antigravity: `.agents/hooks.json` の `<skill>.PreToolUse` に、matcher `run_command` で。agy は `.agents/` を cwd にして hook を
  流すので、パスはそこから数える (`../.claude/skills/…` のように `../` で始まる)

  ```sh
  f=<path>; [ -f "$f" ] || { echo '{"decision":"allow"}'; exit 0; }; python3 -c '' </dev/null >/dev/null 2>&1 || { echo '{"decision":"allow"}'; exit 0; }; python3 "$f" hook --agent agy || echo '{"decision":"allow"}'
  ```

- hook の `if` (permission の書き方でコマンドを絞る欄) は使わない。版によっては無く、絞り方も script の見分け (引用符・heredoc・
  `bash -c`・`cd`) より粗い。script は gh pr でないコマンドをすぐ通す
- `$CLAUDE_PROJECT_DIR` は Claude Code を起こした project のディレクトリ。会話が別の repo で gh を打っても、script はコマンドの
  cwd (と `cd` の先) の repo がこの repo でなければ通す
- Codex は、足した hook (と中身を変えた hook) を信頼するまで流さないことがある。`/hooks` で信頼する
- 3 つの agent の hook のほかの違い (入力の形・ツールの名前) は `pjp-repo-multi-agent` の hooks の節
- Windows: command は POSIX の shell の書き方。hook を PowerShell や `cmd /c` で流す agent では読めずに落ち、止めない (Claude Code
  は Git Bash があれば、PowerShell tool の呼び出しの hook も Git Bash で流す)。Python を入れていない Windows では `python3` が
  WindowsApps の stub なので、command は黙って通し、門は効かない。`python`・`py` は探さない (stub の見分けと版の確かめが
  名前ごとに要る)。Python を入れないホストで門を効かせるなら、ホストの側 (ユーザーの設定の hook など) に、同じ見分けと印の読み方を
  写した hook を置く (印の形は `pr_gate.py` の頭の文書。止める・通すの見分けは上の「止めるもの・通すもの」)
- PowerShell tool のコマンドも sh の字句として読む (`;`・`|`・`&`・引用符はそのまま読める)。PowerShell にしか無い書き方 (行を
  継ぐ `` ` ``・here-string) では見誤ることがある
- matcher の当たり方は agent の決まりに従う。Claude Code は、`*`・空・省略は全部、英数字・`_`・`-`・空白・`,`・`|` だけなら
  `|` か `,` で区切った名前の完全一致、ほかは JavaScript の正規表現で名前のどこかに当てる。Codex は shell のコマンドも
  `exec_command` も `Bash` として当てる (hook-config が並べるほかの名前は、前の版の名前)

## 確かめる

`check-hook` は、登録の matcher が、その agent のコマンドを流すツール (上の「出す command の形」の matcher に並ぶもの。空と `*`
は全部に当たる) のどれにも当たるかを見て、登録した command をそのまま (`sh -c` で、agent と同じ cwd と `$CLAUDE_PROJECT_DIR` で)
流し、`gh pr create` を止め、`REF_REVIEW_SKIP='…' gh pr create` と `ls` を通すかを見る。印のある HEAD でも、止める側を確かめる
(印を見ないで流す)。matcher が当たらないと hook が起きず、登録のパスが違うと script が見つからず、どちらも黙って通るので、
ここで見つける。続けて、PATH の頭に 0 でない値で終わる `python3` (WindowsApps の stub の形) を置いて流し、`gh pr create` を
黙って通すか (Claude Code・Codex は終了コード 0 で何も出さない、agy は allow だけ) を見る。

```sh
gate=<skills>/<skill>/scripts/pr_gate.py
python3 "$gate" check-hook --agent claude --settings .claude/settings.json
python3 "$gate" check-hook --agent agy --settings .agents/hooks.json     # 登録したなら
python3 "$gate" check-hook --agent codex --settings .codex/hooks.json    # 登録したなら
python3 "$gate" status                                                   # 今の HEAD に印があるか (あれば 0)
```

- 本物の gh pr create で試さない (hook が効いていなければ PR ができる)。Claude Code では `/hooks` で登録が読み込まれたかを見る
  (設定を変えたら、会話を始め直すか `/hooks` で読み込ませる)
