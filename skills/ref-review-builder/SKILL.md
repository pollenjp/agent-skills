---
name: ref-review-builder
description: >-
  repo に、PR の diff で変えた名前の参照元 (呼ぶ側) と文字で結ばれた所を review で確かめる repo の skill を作るときに使う。
  「この repo に参照元と結合を review で確かめる skill を作って」「変える前に参照元を洗う決まりを入れたい」
  「参照元を並べたコメントをやめたい」「LINT.IfChange の型の印を入れたい」「PR を出す前に参照元の確かめを流したい」と
  言われたとき。AGENTS.md の段・gh pr create の前に止める hook・片方だけの変更を止める印の検査も一緒に入れる
metadata:
  pjp-pack: repo
---

# pjp:ref-review-builder

対象の repo に、PR の diff が参照元 (呼ぶ側) と文字で結ばれた所を置き去りにしていないかを確かめる **repo の skill** を作る。
review への流し方は 2 つで入れる: AGENTS.md の決まり (どの agent も読む) と、確かめた印の無い HEAD で PR を出すのを止める hook。

## 入れる決まり

- 参照元の一覧をコメントに書かない。参照元は増えるたびに古くなり、機械で確かめられず、古い一覧は一覧の外を見落とさせる
  (無いより悪い)。参照元は、変える前に rg と LSP の参照 (find references) でその都度引く
- コメントには呼ばれる側の事実を書く: 契約 (入力・出力・不変条件)・なぜこの形か・変えたら何が変わるか
- 文字で結ばれた所は名前で探しても出ないので、文字でも探す: serde などで書き出す名前・ログや記録の JSON の type と欄・CSV の列・
  設定のキーとプリセットの名前・環境変数と port・別の program が正規表現で読む人向けの文・別の言語で持つ同じ表・同じことを書いた
  文書 (翻訳の対・md と HTML 版・README や AGENTS.md に書き写した script の使い方・2 つの manifest の同じ欄)
- grep で見えない結合は、コメントでなく機械で守る。選ぶ順: 1 つの源から生成 > 両方を読む test (見本の fixture) > 印
  (`<name>.LINT.IfChange` / `<name>.LINT.ThenChange`。片方だけを変えた PR を CI が止める)
- 外とのつながり (通信・ファイル・環境変数) は、宣言のファイルに部品の粒度で書いて CI がコードと照合し、通信してよいモジュールは
  architecture の test で閉じ込める。この skill では作らず、無ければ報告に書く
- 決まりの正本は AGENTS.md (CLAUDE.md は `@AGENTS.md`)。どの agent も読む

## 作るもの

`<skills>` は repo の skill の置き場 (`.claude/skills` など)、`<skill>` は作る review の skill の名前。

| ファイル | 役目 | 雛形・書き方 |
| --- | --- | --- |
| `<skills>/<skill>/SKILL.md` | review の手順 | `${CLAUDE_SKILL_DIR}/assets/review-skill/SKILL.md.tmpl` |
| `<skills>/<skill>/scripts/go.mod` | review の skill 専用の独立 Go モジュール (`tool` 宣言つき) | `${CLAUDE_SKILL_DIR}/assets/review-skill/scripts/go.mod` |
| `<skills>/<skill>/scripts/cmd/pr_gate/main.go` | hook の本体・登録 (`hook-config`・`check-hook`)・確かめ終えた印 (`mark`・`status`) | `${CLAUDE_SKILL_DIR}/assets/review-skill/scripts/cmd/pr_gate/main.go` |
| `<skills>/<skill>/scripts/cmd/check_ifchange/main.go` | 印の書き方と、片方だけの変更の検査 (印を入れるときだけ) | `${CLAUDE_SKILL_DIR}/assets/review-skill/scripts/cmd/check_ifchange/main.go` |
| `AGENTS.md` | 「変える前に参照元を洗う」「コメント」「review」の段 | references/agents-md.md |
| `.claude/settings.json` (使っていれば `.agents/hooks.json`・`.codex/hooks.json`) | PR を出すコマンドを止める hook | references/hook.md |
| CI の workflow | 印の検査 (印を入れるときだけ) | references/ifchange.md |

ツールは純 Go (`CGO_ENABLED=0`、標準ライブラリのみ) と git だけで動き、独立した `go.mod` を持つので配布先の repo root の `go.mod` と干渉せず、skill の名前も置き場所から自動で決める (写したあとに埋める定数は無い)。

## 手順

### 1. 調べる (読むだけ)

references/survey.md に沿って、ファイルを変えずに次を調べ、短い表にまとめる。

- 言語と、使える LSP (find references)・型検査・build・test のコマンド
- agent の決まりのファイル (AGENTS.md・CLAUDE.md・GEMINI.md)・repo の skill の置き場・使っている agent・既にある hook
- 文字で結ばれた所 (上の種類ごとに、その repo の実例と探し方)
- 今ある守り (生成・両方を読む test・印・architecture の test・外とのつながりの宣言) と CI
- 参照元を並べたコメントがあるか (数と場所)

### 2. 決めて、確かめる

調べた結果と次の案を短く示し、ユーザーに確かめる (確かめを省くと言われていれば、そのまま進む)。

- review の skill の名前: その repo とユーザーの命名の決まりに合わせる。無ければ `<repo の短い名前>-ref-review`。印の頭の名前
  `<name>` は既定でこの名前になる (印から決まりの skill を引ける)。長すぎるなら `cmd/check_ifchange/main.go` の `Name` で短くする
  (repo の中で決めるのは、その 1 か所)
- 「どこを探すか」の正をどちらに置くか (下の「どこを探すか」の正)
- hook を入れる agent: Claude Code と、その repo が使っていれば Antigravity・Codex
- 印の検査を入れるか: 生成も両方を読む test もできない結合が残るときだけ
- 今ある参照元の一覧のコメントを、この PR で書き換えるか、数が多ければ別の PR にするか

AGENTS.md が無い・CLAUDE.md に本文がある repo は、先に `pjp:repo-multi-agent` で AGENTS.md を正本にする。

### 3. review の skill を書く

雛形のディレクトリを repo の skill の置き場へ写し、`SKILL.md.tmpl` を `SKILL.md` にして、置き字 `{{…}}` を埋める。

```sh
mkdir -p <repo>/<skills>
test ! -e <repo>/<skills>/<skill> && cp -R ${CLAUDE_SKILL_DIR}/assets/review-skill <repo>/<skills>/<skill>
mv <repo>/<skills>/<skill>/SKILL.md.tmpl <repo>/<skills>/<skill>/SKILL.md
```

`<skill>` が既にあれば、そのまま `cp -R` すると中に入れ子で写る。既にある skill を作り直すなら、要るファイルだけを写す。

| 置き字 | 埋めるもの |
| --- | --- |
| `{{SKILL}}` | skill の名前 (ディレクトリの名前と同じ) |
| `{{SKILLS_DIR}}` | repo の skill の置き場 (`.claude/skills` など。repo の root から) |
| `{{BASE_REF}}` | PR の base を指す ref (`origin/main` など。remote と branch の名前はその repo に合わせる) |
| `{{WHERE_TO_LOOK}}` | 正を AGENTS.md に置くなら、その段を指す 1 文。skill に置くなら「どこを探すか」の表 |
| `{{LSP}}` | その repo で参照を引く道具と、使えない agent での代わり (rg と型検査・build) |
| `{{CHECKS}}` | build・型検査・test と、印の検査 `go -C <skills>/<skill>/scripts tool check_ifchange --base <BASE_REF と同じ ref>` |

- 文は repo の文書の言語と書き方に合わせて直してよい。手順の 9 つの段 (範囲 → 変えた名前 → 参照元 → 同じ diff で直したか →
  一覧のコメント → 新しい結合 → 機械の確かめ → 表と直すべき所 → 印) は残す
- 印の検査を入れないなら `scripts/cmd/check_ifchange` と `scripts/go.mod` の `check_ifchange` の行を消し、6. の印の文を外す
- skill・AGENTS.md・コメントの中で印の形を書くときは、頭の名前を `<name>` の置き字のまま書く (本当の名前で書くと、検査が印として
  読んで落とす)
- 写した `scripts/` は、雛形が直っても古いまま残る。新しくするときは雛形の `scripts/` から写し直す (`Name`・`CommentStyles` を
  直していれば、その行を戻す)。雛形を持つ repo (この skill を配る repo) に入れるなら、写しと雛形が同じ字かを lint で比べる

### 4. AGENTS.md に段を書く

references/agents-md.md の 3 つの段 (「変える前に参照元を洗う」「コメント」「review」) を、その repo の言葉で足す。既に近い段が
あれば、まとめて 1 つにする。

### 5. hook を足す

references/hook.md に沿って、`pr_gate hook-config` で登録する。既にある設定は残してまとめ、2 回流しても重ねない。

```sh
go -C <skills>/<skill>/scripts tool pr_gate hook-config --agent claude --write .claude/settings.json
go -C <skills>/<skill>/scripts tool pr_gate hook-config --agent agy --write .agents/hooks.json    # Antigravity を使う repo
go -C <skills>/<skill>/scripts tool pr_gate hook-config --agent codex --write .codex/hooks.json   # Codex を使う repo
```

登録の command は、script の無い commit に戻ったとき・go が落ちたときも止めない形にしてある (Claude Code は終了コード 2 を
「止める」と読むので、`go -C … tool pr_gate …` を素で書くと、script の無い所で Bash が全部止まる)。`go` が動かないホスト (Go を
入れていない環境や壊れた shim) では黙って通し、門はホストの側の hook に任せる。手で書き直さない。パスは書く
ファイルの置き場所から数えるので、repo の中の別の project で Claude Code を起こすなら、その project の `.claude/settings.json` に書く。

### 6. 要れば印の検査を入れる

references/ifchange.md に沿って、残った結合に印を付け、CI に `go -C <skills>/<skill>/scripts tool check_ifchange --base <PR の base>` を足す (CI での base の
取り方は references/ifchange.md の「CI」。`github.event.pull_request.base.sha` は古いまま残ることがあるので使わない)。頭の名前の無い
`LINT.IfChange` が既にあれば、`<name>.LINT.IfChange(<塊の名前>)` の形へ移し、前の検査と 2 つ並べない。

### 7. 確かめる

```sh
go -C <skills>/<skill>/scripts tool pr_gate check-hook --agent claude --settings .claude/settings.json  # 登録した agent ごとに
go -C <skills>/<skill>/scripts tool check_ifchange --list
```

- `check-hook` は、登録の matcher がコマンドを流すツールに当たるかを見て、登録した command をそのまま流し、`gh pr create` を
  止めて `REF_REVIEW_SKIP='…' gh pr create` を通すかを見る (matcher が当たらない・登録のパスが違うと黙って通るので、ツールを
  直に呼ぶだけでは見つからない)。`go` が動かないホストの形でも流し、黙って通すかを見る (前の版の登録はここで NG になるので、
  `hook-config --write` で書き直す)
- AGENTS.md の大きさ (Antigravity は 24,000 bytes・Codex は 32,768 bytes まで)
- repo の lint と test
- 最後に、作った skill の手順を今の branch の diff に流して印を付ける (この変更自身が最初の review になる)。印が付けば、
  `gh pr create` は hook を通る

### 8. 報告する

- 作った・直したファイル
- 決めたこと: skill の名前と `<name>`・「どこを探すか」の正・hook を入れた agent・印を入れたか
- 確かめた結果
- 残したこと: 今ある参照元の一覧のコメント・外とのつながりの宣言と照合・architecture の test が無いこと

## 「どこを探すか」の正

「どこを探すか」(その repo の、文字で結ばれた所と探し方の表) は、AGENTS.md と skill の 2 か所に写さない。片方を正にし、
もう片方からはその場所を指すだけにする。

- 既定は AGENTS.md の「変える前に参照元を洗う」の段。どの agent も常に読むので、review のときだけでなく、変える前にも効く
- 表が長くて AGENTS.md の上限に迫るなら、skill の `references/where-to-look.md` を正にし、AGENTS.md からは「変える前にこの
  ファイルを読む」とパスで指す

## 印の形

```text
// <name>.LINT.IfChange(<塊の名前>)
… ほかの所と揃えて変える行 …
// <name>.LINT.ThenChange(<repo の root からのパス>:<塊の名前>, …)
```

- 行の頭のコメントにだけ、印だけを書く (`//`・`#`・`--`・`;`・`/* … */`・`<!-- … -->`。足し引きは `cmd/check_ifchange/main.go` の
  `CommentStyles`)。md・html も読む
- 検査は `<name>` の付いた印だけを数える。文書や例では `<name>` を置き字のまま書く
- 塊の名前は必ず付け、組の塊は互いを指す (相手の塊の ThenChange にも、こちらを書く)
- 塊の中を変えたのに相手の塊を変えていない PR は CI が止め、わけがあれば commit の message の行の頭の `NO_IFTTT=<わけ>` で逃がす
- 詳しくは references/ifchange.md
