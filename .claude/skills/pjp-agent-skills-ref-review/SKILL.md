---
name: pjp-agent-skills-ref-review
description: >-
  この repo で PR を出す前 (gh pr create・gh pr ready の前) と、review を頼まれたときに使う。diff で変えた名前の
  参照元 (呼ぶ側・指す側) と、文字で結ばれた所 (英語と日本語の README・plugin.json と marketplace.json・AGENTS.md と
  script の説明など) を rg で洗い、同じ diff で直したかを確かめ、終えたら HEAD に印を付ける
  (印の無い HEAD では hook が gh pr create・gh pr ready を止める)。
---

# pjp-agent-skills-ref-review

PR の diff が、参照元 (呼ぶ側・指す側) と文字で結ばれた所を置き去りにしていないかを確かめる。参照元はコメントの一覧に頼らず
(この repo は一覧を書かない)、その都度 rg で引く。決まりの正本は AGENTS.md の「変える前に参照元を洗う」「コメント」「review」の
段で、この skill は review のときの手順を持つ。

## どこを探すか

この repo の文字で結ばれた所と、その守り・探し方は、AGENTS.md の「変える前に参照元を洗う」の表が正 (この skill には写さない)。
3. と 6. の前に読む。

## 手順

repo の root で流す。比べる起点は、毎回 `origin/main` と書く (shell の変数は、コマンドを打つたびに消えることがある。空の
変数で比べると、何も見ずに通ってしまう)。

1. **範囲を決める。** commit していない変更があれば、先に commit する (印は commit に付く)。`origin/main` が古ければ、先に
   fetch する

   ```sh
   git diff --stat origin/main...HEAD
   ```

2. **変えた名前を拾う。** `git diff origin/main...HEAD` の `-` 行と `+` 行から、名前・意味・形を変えたものを並べる
   - script の関数・変数・環境変数・引数・ファイルのパス・skill の名前・frontmatter と `metadata` のキー・JSON の欄・
     人向けの文 (README・AGENTS.md・skill の文書の見出しと文)
   - 消したものと、同じ名前のまま意味 (既定値・順序・空の扱い・出す字) を変えたものも入れる
   - 足しただけのものは 3. と 4. を飛ばし、6. (新しい結合) だけを見る
3. **参照元を洗う。** 名前ごとに、次の 3 つで引く (どれか 1 つで済ませない)
   - rg: `rg -n --hidden -g '!.git' -F '<名前>'` (語の一部に当たりすぎるなら `-w`)
   - LSP の参照 (find references・呼び出し階層): この repo は bash・go・md で、LSP の道具は前提にしない。関数・変数は
     `rg -n -w` で定義と呼ぶ側の両方を引き、shellcheck と Go の静的解析 (`./scripts/lint.sh`) および試験 (`./scripts/test.sh`) で確かめる。
     skill の名前は 3 つの形 (`pjp-<名前>`・plugin の `pjp:<名前>`・README の `/pjp:<名前>`) で引く
   - 文字で結ばれた所は、名前でなく書き出す文字で引く (「どこを探すか」の表の探し方)
4. **同じ diff で直したかを見る。** 参照元ごとに「直した / 直さなくてよい (わけ) / 直していない」を付ける。直していないものは
   「直すべき所」に入れる
5. **参照元を並べたコメントが増えていないかを見る。** `+` 行で、呼ぶ側を並べたコメント (「〜から呼ばれる」「used by」
   「〜で使う」「〜が流す」と名前を並べたもの) を探す。あれば、消すか、呼ばれる側の事実 (契約・なぜこの形か・変えたら何が
   変わるか) に書き換えるよう「直すべき所」に入れる
6. **新しい結合が守られているかを見る。** この diff で新しく文字で結んだ所 (別の script・別の言語・別の文書が読む欄・キー・文、
   英語と日本語の対) があれば、1 つの源から生成 > 両方を読む test (見本の fixture) > 印 のどれかで守ったかを見る。守って
   いなければ「直すべき所」に入れる。印は `<name>.LINT.IfChange(<塊の名前>)` と `<name>.LINT.ThenChange(<パス>:<塊の名前>, …)`
   で、組の塊は互いを指す。`<name>` は `.claude/skills/pjp-agent-skills-ref-review/scripts/cmd/check_ifchange/main.go` の `Name`
   (空なら、この skill の名前)。文の中では `<name>` の置き字のまま書く。`skills/` の配る文書と雛形には印を置かず、skill の
   `tests/` の試験で守る (AGENTS.md の「コメント」)
7. **機械で確かめる。**

   ```sh
   ./scripts/lint.sh   # 印の書き方・hook の登録・review の skill の script が雛形と同じ字かも見る
   ./scripts/test.sh   # scripts/・skill の script・試験を直したとき (pjp-d3js を直したら --d3js も)
   mise exec -- go -C .claude/skills/pjp-agent-skills-ref-review/scripts tool check_ifchange --base origin/main
   ```

8. **出す。** 下の形の表と、直すべき所を返す
9. **印を付ける。** 直すべき所が無ければ付ける。直したら commit し、その HEAD で 1. から流し直してから付ける

   ```sh
   mise exec -- go -C .claude/skills/pjp-agent-skills-ref-review/scripts tool pr_gate mark --note "<確かめた結果を 1 行>"
   ```

## 出す形

| 変えた名前 | 種類 | 参照元 (引き方) | 同じ diff で | メモ |
| --- | --- | --- | --- | --- |
| `render_skill` の引数 | 関数 | `scripts/render-plugin.sh:237` (rg `-w`) | 直した | |
| README.md の「Requirements」の文 | 英語と日本語の対 | `README.ja.md` の「要る道具」(印) | 直していない | 日本語に足していない |

直すべき所:

- `README.ja.md`: 「要る道具」に、英語に足した道具が無い

## 印と hook

- 印は `pr_gate mark` が、git の中 (`git rev-parse --git-common-dir` の下の `ref-review/pjp-agent-skills-ref-review/`) に
  HEAD の SHA ごとに書く。repo には入らない。今の HEAD に印があるかは `pr_gate status` で見る
- 印の無い HEAD で `gh pr create`・`gh pr new`・`gh pr ready` を打つと、hook (`.claude/settings.json`・
  `.agents/hooks.json`・`.codex/hooks.json`) が止める (`--head <branch>`・`gh pr ready <branch>` は、その branch の commit の印を見る)
- 確かめの要らない PR (文書だけ・生成物だけなど) は、コマンドの頭に `REF_REVIEW_SKIP='<わけ>'` を付けて打ち、わけを PR の
  本文にも書く
- `scripts/` の Go モジュール (`go.mod`・`cmd/pr_gate/main.go`・`cmd/check_ifchange/main.go`) は雛形
  (`skills/pjp-ref-review-builder/assets/review-skill/scripts/`) の写しで、lint が同じ字かを見る。
  雛形を直したら、同じ PR でここへ写し直す
