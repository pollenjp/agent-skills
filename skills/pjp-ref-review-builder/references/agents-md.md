# AGENTS.md に足す段 (手順 4)

対象の repo の AGENTS.md に、下の 3 つの段を足す。見出しと文は、その repo の文書の言語と書き方に合わせてよい。`<skills>`・`<skill>` は
手順 2 で決めたもの、`<name>` は置き字のまま残す (印の頭の名前は `cmd/check_ifchange/main.go` の `Name` の 1 か所で決め、ここに書き写さない)。

- 「どこを探すか」の表は、正を AGENTS.md に置くときだけ書く。正を skill の `references/where-to-look.md` に置くなら、表の代わりに
  「どこを探すかは `<skills>/<skill>/references/where-to-look.md` (変える前にも読む)」と書く
- 印の検査を入れない repo は、印の文を外し、「生成か、両方を読む test で守る」にする
- 足したら大きさを測る (`wc -c AGENTS.md`)。Antigravity は 24,000 bytes・Codex は 32,768 bytes まで読む。迫るなら「どこを探すか」の
  表を skill の側へ移す

## 雛形

```markdown
## 変える前に参照元を洗う

- 名前 (関数・型・定数・欄・キー・パス・環境変数・人向けの文) を変える・消す・意味を変える前に、参照元 (呼ぶ側) をその都度引く。
  rg と LSP の参照 (find references) の両方で引き、コメントの一覧は当てにしない (この repo は一覧を書かない)
- 文字で結ばれた所は、名前で探しても出ないので、書き出す文字でも引く。どこを探すか:

  | 結合 | この repo の例 (書く側 → 読む側) | 守り・探し方 |
  | --- | --- | --- |
  | 記録の JSON の欄 | `src/log.rs` → `cmd/read/main.go` | 欄の名前を `rg -n -F '"<欄>"'` |
  | 環境変数 | `src/config.rs` → `deploy/app.service` | `rg -n -F '<名前>'` (CI・deploy の設定も) |
  | 英語と日本語の文書 | `README.md` ↔ `README.ja.md` | 印 (片方だけの変更を CI が止める) |

- 見つけた参照元は同じ PR で直す。直さないなら、わけを PR の本文に書く

## コメント

- 参照元 (呼ぶ側) の一覧をコメントに書かない。参照元は増えるたびに古くなり、機械で確かめられず、古い一覧は一覧の外を見落とさせる
  (無いより悪い)
- コメントには、呼ばれる側の事実を書く: 契約 (入力・出力・不変条件)・なぜこの形か・変えたら何が変わるか
- grep で見えない結合は、コメントでなく機械で守る。選ぶ順: 1 つの源から生成 > 両方を読む test (見本の fixture) > 印
  (`<name>.LINT.IfChange(<塊の名前>)` と `<name>.LINT.ThenChange(<パス>:<塊の名前>, …)`。`<name>` は
  `<skills>/<skill>/scripts/cmd/check_ifchange/main.go` の `Name`、空なら `<skill>`)
- 印は行の頭のコメントに書き、塊の名前を必ず付け、組の塊は互いを指す。印を説明する文と例では、頭の名前を `<name>` の置き字のまま
  書く (本当の名前で書くと、検査が印として読む)

## review

- PR を出す前 (`gh pr create`・`gh pr ready` の前) に、repo の skill `<skill>` の手順 (`<skills>/<skill>/SKILL.md`) を流す。skill を
  読み込めない agent も、そのファイルを読んで同じ手順を流す
- 手順の最後に、確かめた HEAD に印を付ける (`go -C <skills>/<skill>/scripts tool pr_gate mark`)。印の無い HEAD で `gh pr create`・
  `gh pr ready` を打つと、hook が止める
- 確かめの要らない PR (文書だけなど) は、コマンドの頭に `REF_REVIEW_SKIP='<わけ>'` を付けて打ち、わけを PR の本文に書く
- 印の塊の片方だけを変えた PR は、CI が止める。片方だけでよいわけがあれば、commit の message の行の頭に `NO_IFTTT=<わけ>` を書く
```

## 書くときの目安

- 段は「何をするか」と「なぜか」を短く書く。手順の細部 (diff の取り方・出す表の形) は skill に置き、AGENTS.md には書き写さない
- 既に近い段 (参照元の引き方・コメントの書き方) があれば、まとめて 1 つにする。同じ決まりを 2 か所に書かない
- hook を入れない agent (Codex で hook を使わないなど) も、AGENTS.md の「review」の段で同じ手順を流す
- skill や雛形を配る repo では、「コメント」の段に、配る文書と雛形には印を置かず、写らない所の test で守ることを書き足す
  (references/ifchange.md の「印を置かない所」)
- AGENTS.md の中で script の段・道具・引数の並びを書き写していたら、写しをやめて script や設定のファイルを指す (書き写した並びは、
  それ自体が守るべき結合になる)
