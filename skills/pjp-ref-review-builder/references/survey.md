# 調べ方 (手順 1)

ファイルは変えずに読む。結果は、手順 2 でユーザーに見せる表 (この文書の最後) にまとめる。rg の例は手がかりで、当たったものは
開いて確かめてから数える。

## 言語と LSP

- 言語: build の設定 (`Cargo.toml`・`pyproject.toml`・`package.json`・`go.mod` など) と、拡張子の数
  (`git ls-files | sed -n 's/.*\.//p' | sort | uniq -c | sort -rn | head -20`)
- LSP: 言語ごとの language server (rust-analyzer・pyright・typescript-language-server・gopls・clangd など) が使えるか
<!-- @agent: claude -->
  - Claude Code は、LSP の道具 (code intelligence の plugin) があれば findReferences・incomingCalls で参照を引ける。無ければ、
    その旨と代わり (rg と型検査・build) を review の skill の `{{LSP}}` に書く
<!-- @else -->
  - agent から LSP の参照を引けなければ、その旨と代わり (rg と型検査・build) を review の skill の `{{LSP}}` に書く
<!-- @end -->
- 型検査・build・test のコマンド: README・CI・`Makefile`・`justfile`・`mise.toml` から拾う。review の skill の `{{CHECKS}}` になる

## agent の決まりのファイルと skill の置き場

- 決まりのファイル: `git ls-files '*AGENTS.md' '*CLAUDE.md' '*GEMINI.md'` (サブディレクトリのものも)。AGENTS.md が正本で
  CLAUDE.md が `@AGENTS.md` か。そうでなければ、先に `pjp-repo-multi-agent` で整える (手順 2 で確かめる)
- repo の skill の置き場: `.claude/skills/`・`.agents/skills.json`・`.agents/skills/`・`.codex/skills/`。無ければ `.claude/skills/`
  に置き、Antigravity も使うなら `.agents/skills.json` で読ませる (`pjp-repo-multi-agent`)
- 使っている agent: `.claude/`・`.agents/`・`.codex/` の有無と、README・AGENTS.md の記述。hook を入れる agent が決まる
- 既にある hook: `.claude/settings.json` の `hooks`・`.agents/hooks.json`・`.codex/hooks.json`。足すときに壊さずまとめる
- 既にある、参照元を洗う決まり: AGENTS.md の中の「参照元」「呼び出し元」「callers」「grep」など。書き足すか、まとめ直す

## 文字で結ばれた所

名前で探しても出ない結合。種類ごとに、その repo の実例 (書く側と読む側のファイル) と探し方を拾う。これが「どこを探すか」の
表になる。

- **serde などで書き出す名前**: 型の名前と、外に出る名前が違う所
  - `rg -n 'serde\((rename|rename_all|alias|tag)'` (Rust)・`rg -n 'json:"'` (Go)・`rg -n 'alias=|Field\('` (pydantic)
- **ログや記録の JSON の type と欄**: 書く側と読む側が、欄の名前と値の字だけで結ばれている所
  - 書く側: `rg -n 'json\.dumps|serde_json::(json!|to_string)|JSON\.stringify'`、読む側: `rg -n 'json\.loads|from_str|JSON\.parse'`
  - `rg -n '"type"\s*:'`・`rg -n "\[['\"]type['\"]\]"` で、種類を表す欄の値を並べる
- **CSV の列**: 見出しの行と、列の名前・位置で読む所
  - `rg -n 'csv\.(DictReader|DictWriter|writer|reader)|fieldnames|has_headers'`
- **設定のキーとプリセットの名前**: 設定のファイル (`*.toml`・`*.yaml`・`*.json`・`*.ini`) のキーを、コードが文字で引く所
  - キーごとに `rg -n -F '"<キー>"'`。プリセット・profile の名前も同じ
- **環境変数と port**: コード・CI・compose・systemd・Dockerfile にまたがる所
  - `rg -n 'getenv|environ|env::var|process\.env|os\.Getenv'`・`rg -n -i 'port'`
- **別の program が正規表現で読む人向けの文**: ログの文・画面の文を、別の program や script が正規表現で拾う所
  - 読む側: `rg -n 're\.(compile|search|match|findall)|Regex::new|new RegExp|regexp\.MustCompile'`。拾っている文を、書く側で引く
- **別の言語で持つ同じ表**: enum・定数の値の並びを、別の言語でも持つ所
  - 値を 1 つ選び、`rg -n -F '<値>'` で言語をまたいで引く

外とつながる所 (通信・ファイル・環境変数) が宣言のファイルに書いてあるか、それをコードと照合する test・CI があるかも見る。

## 今ある守り

- **1 つの源から生成**: `rg -n -i 'generated|do not edit|自動生成'`・schema のファイル (`*.schema.json`・`*.proto`・`openapi.*`)・
  `build.rs`・生成の script と、その生成物が古くないかを見る CI
- **両方を読む test (見本の fixture)**: `tests/` の見本を、2 つ以上の言語・program の test が読んでいるか
- **印**: `rg -n 'LINT\.(IfChange|ThenChange)'` (頭の名前の無いものも)・その検査の script と CI
- **architecture の test**: import-linter・dependency-cruiser・ArchUnit・module の依存を見る自作の test
- **外とのつながりの宣言**: 宣言のファイルと、コードと照合する test
- **CI**: `.github/workflows/`・`.gitlab-ci.yml` などで、上のどれが PR で流れているか

文字で結ばれた所のうち、どの守りも無いものが、手順 2 で「印の検査を入れるか」を決める材料になる (生成か test で守れるなら、
そちらを勧める)。

## 参照元を並べたコメント

呼ぶ側の一覧を書いたコメント。数と場所を拾い、手順 2 で扱いを決める。

```sh
rg -n -i '(used|called|referenced|invoked) (by|from)|callers?:'
rg -n '(から|で)(呼ばれ|呼ぶ|使われ|使う|参照され)|参照元|呼び出し元|利用箇所|利用元'
```

- 当たったもののうち、呼ぶ側の名前を並べたものだけを数える (呼ばれる側の契約を書いたものは残す)
- 書き換えるときは、呼ぶ側の一覧を消し、呼ばれる側の事実 (契約・なぜこの形か・変えたら何が変わるか) にする

## まとめる形

手順 2 で、この表と案 (skill の名前・「どこを探すか」の正・hook を入れる agent・印を入れるか・一覧のコメントの扱い) を見せる。

| 項目 | 調べた結果 |
| --- | --- |
| 言語・LSP・確かめのコマンド | |
| 決まりのファイル・skill の置き場・使っている agent・既にある hook | |
| 文字で結ばれた所 (種類ごとの数と例) | |
| 今ある守り・CI | |
| どの守りも無い結合 | |
| 参照元を並べたコメント | |
