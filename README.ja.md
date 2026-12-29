# agent-skills

English: [README.md](README.md)

<!-- pjp-agent-skills-ref-review.LINT.IfChange(intro) -->

pollenjp の agent skill (`pjp-*`)。Claude Code・Antigravity・Codex CLI 向けで、Claude Code には plugin `pjp` として入れられる。
[pollenjp/dotfiles](https://github.com/pollenjp/dotfiles) でも入れられる。skill は日本語で書いてある。

<!-- pjp-agent-skills-ref-review.LINT.ThenChange(README.md:intro) -->
<!-- pjp-agent-skills-ref-review.LINT.IfChange(skills) -->

## skill

| skill (plugin での名前) | 使うとき |
| --- | --- |
| `/pjp:d3js` | D3.js / Observable Plot でグラフや独自の可視化を描き、SVG / PNG に書き出す (Nix が要る) |
| `/pjp:drawio` | draw.io で図を描き、画面の無い所でも SVG / PNG に書き出す (Nix が要る) |
| `/pjp:plantuml` | PlantUML で図を描き、SVG / PNG に書き出す (Nix が要る) |
| `/pjp:diagram-diff-anim` | PlantUML・Graphviz (DOT)・draw.io の図の変更を、before-after のアニメ (GIF とシークバー付きの HTML) にし、素の書き出しと並べて確かめる (Nix が要る) |
| `/pjp:diagram-motion` | HTML の図に、雛形から動きを付ける (線に沿って流れる点・変わった所の点滅・タブと自動再生で案を切り替える・箱の詳細のポップアップ)。README に置く動く SVG も作る |
| `/pjp:diagram-pjpd` | 構成図を JSON で書き、エディタ pJPD (pollenJP Diagram) に読み込んでマウスで組み替えてもらい、貼ってもらった変更点や、デスクトップアプリの窓から送られた文をもとに次の構成を相談する。Windows ではアプリで開き、アプリで開けない所では、JSON のファイルと、ブラウザで開くコマンドを渡す。クラウドのアカウントやネットワークを入れ子の境界で、IAM の権限と policy も描け、各社の配布ページから落とした公式のクラウドのアイコンも埋められる。SVG / PNG にも書き出し、before と after は同じ箱が同じ画素に重なる |
| `/pjp:cc-page` | 長い答え・比較・調べた結果を、ローカルの web ビューア cc-pages のページに書き出し、ターミナルには短い要点とリンクだけを残す (`cc-pages` が要る) |
| `/pjp:cc-pages-tracker` | 外部のタスク管理が無い環境で、会話の進捗・決定事項・調査結果・設計メモ・関連リンク (PR・issue・セッション) を `cc-pages` に残して管理する (`cc-pages` が要る) |
| `/pjp:dep-tools` | repo や script が要る道具を用意する。ランタイム・CLI は mise (`mise.toml` に版を固定し `mise.lock` を置く) で、mise で用意できないもの (Chromium・フォントなど) だけを極小の Nix flake で用意し、`flake.lock` を公開から 7 日の猶予つきで上げる。CI の例と、既存の flake のランタイムを mise へ移す決め方も持つ |
| `/pjp:dep-release-age` | 依存を足す・上げるときに、公開から 7 日以上たった版だけを使う |
| `/pjp:gh-repo-create` | GitHub に repo を作った直後に、PR の設定 2 つと GitHub Actions で action のフル長 commit SHA 固定を必須にする設定を on にする |
| `/pjp:gh-pr-create` | `gh` で作った PR の Assignees に既定のユーザー (環境変数 `PJP_PR_ASSIGNEE`、未設定なら自分 `@me`) を付ける |
| `/pjp:merge-pr` | GitHub の PR・GitLab の MR を、CI・衝突・必須のレビューを確かめてから merge してもらうときに打つ。release の要る repo なら、release するかも一緒に書ける (書かなければ、merge の後に 1 回だけ聞く)。返答は会話の言語のまま (打ったときだけ動く) |
| `/pjp:release` | PR を merge してよいかと release するかを 1 つの問いで聞き、merge の後の release (版・CHANGELOG・tag・GitHub の Release) を repo の形に合わせて進め、出す前に tag を打つ commit・tag の保護・workflow の権限と secret・依存の猶予を、出した後に成果物と sha256 を確かめる |
| `/pjp:repo-multi-agent` | repo を Claude Code・Antigravity・Codex CLI の 3 つで使える形に整える (AGENTS.md・skill・rule・hook) |
| `/pjp:ref-review-builder` | repo に、PR の前に参照元と文字で結ばれた所を確かめる review の skill を作る (AGENTS.md の決まり・`gh pr create` の前の hook・LINT.IfChange 型の印の検査) |

Claude は、作業が description に合えば自分で skill を読むので、名前を打つことはあまり無い。`merge-pr` だけは例外で、
`/pjp:merge-pr` と打ったときだけ動く (後ろに PR の URL や番号と、release するかを付けられる)。

<!-- pjp-agent-skills-ref-review.LINT.ThenChange(README.md:skills) -->
<!-- pjp-agent-skills-ref-review.LINT.IfChange(install) -->

## Claude Code の plugin として入れる

Claude Code の中で:

```text
/plugin marketplace add pollenjp/agent-skills
/plugin install pjp@pollenjp-agent-skills
```

shell からなら:

```sh
claude plugin marketplace add pollenjp/agent-skills
claude plugin install pjp@pollenjp-agent-skills
```

入れたら、動いている会話で `/reload-plugins` を打つか、会話を始め直す。Claude Code 2.1.275 以降なら
`/plugin install pjp --marketplace pollenjp/agent-skills` の 1 つで済む。

- **更新**: skill を直すたびに、plugin の新しい版として届く。自分で足した marketplace は、既定では自動で更新されない。
  `claude plugin update pjp@pollenjp-agent-skills` を打つか、`/plugin` の Marketplaces で `pollenjp-agent-skills` の
  auto-update を on にする
- **外す**: `claude plugin uninstall pjp@pollenjp-agent-skills` のあと `claude plugin marketplace remove pollenjp-agent-skills`
- **dotfiles と一緒に**: pollenjp/dotfiles でこの skill を入れているマシンには、plugin を入れない (`pjp-drawio` と
  `/pjp:drawio` のように、同じ skill が 2 つ並ぶ)

<!-- pjp-agent-skills-ref-review.LINT.ThenChange(README.md:install) -->
<!-- pjp-agent-skills-ref-review.LINT.IfChange(requirements) -->

## 要る道具

- **Nix** (`d3js`・`drawio`・`plantuml`・`diagram-diff-anim`): script は、flake の使える [Nix](https://nixos.org/) が要る
  (たとえば [Determinate Nix installer](https://github.com/DeterminateSystems/nix-installer))。script は skill ごとの devShell に
  自分で入り直すので、system には何も入れない。初めて流すときに道具 (PlantUML・draw.io・Graphviz・Node.js・ffmpeg・フォント) を
  取ってくる
- **cc-pages** (`cc-page`・`cc-pages-tracker`): [`cc-pages`](https://github.com/pollenjp/cc-pages) のコマンドが `PATH` にあり、
  ページを読むにはそのサーバ (`cc-pages serve`) が動いていること。コマンドが無い (または `CC_PAGES_DISABLE` が設定されている)
  ときは skill は何もせず、通常どおりターミナルで進める。cc-pages の repo にも、同じ役目の `cc-page` skill を持つ plugin が
  ある。どちらか 1 つだけを入れる
- **headless の Chrome か Chromium** (と、確かめの script の Node.js 22 以降) (`diagram-motion`): 作ったページを確かめるのに、
  あれば使う。雛形そのものは何も要らない
- **ブラウザ** と **Go** (1.24 以降。標準ライブラリだけ) (`diagram-pjpd`): agent が、図の JSON のファイルと、打つコマンド
  (同梱の `open` ツール。`go -C <skill>/scripts tool open`。Linux・macOS・WSL・Windows 共通) を渡す。打つと、図を読み込んだ
  公開のエディタ [pJPD](https://github.com/pollenjp/pjpd) (GitHub Pages) がブラウザで開く。agent が自分で打つのは、頼まれた
  ときと、図の手順を 1 つ指して見せるときだけ。控えの `recover_from_chrome` ツールも同じ形で動かす。SVG / PNG の書き出し
  (agent が図を渡す前の確かめにも使う) とオフラインの 1 ファイルの HTML は、pJPD の clone の Go ツール (`go tool export`・
  `go tool build`) を使う。書き出しには Chrome・Chromium・Edge のどれかが要る
- **pJPD のデスクトップアプリ** (0.3.0 以降。[Releases](https://github.com/pollenjp/pjpd/releases) から入れる)
  (Windows の `diagram-pjpd`): あれば、コマンドを渡す代わりに、agent が同梱の `launch` ツールで図をアプリで開く。Claude Code・
  Antigravity・Codex CLI が [herdr](https://herdr.dev) か [Orca](https://orca.dev) の端末で動いていれば、アプリの
  「agent に送る」に書いた文が、その端末に打ち込まれる。ほかの端末では文がコピーされるので、会話に貼る
- **GitHub CLI** (`gh`) (`gh-repo-create`・`gh-pr-create`・`merge-pr`・`release`)
- **GitLab CLI** (`glab`) (`merge-pr` で GitLab の MR を merge するとき)
- **Go** (1.24 以降。標準ライブラリだけ) と **git** (`ref-review-builder`): repo に入れる hook と印の検査が使う。`go` が
  動かないホストでは、hook は止めずに黙って通す
- ほかの skill は、道具を足さなくてよい

<!-- pjp-agent-skills-ref-review.LINT.ThenChange(README.md:requirements) -->
<!-- pjp-agent-skills-ref-review.LINT.IfChange(dotfiles) -->

## dotfiles で入れる

[pollenjp/dotfiles](https://github.com/pollenjp/dotfiles) は、この repo を clone し、同じ skill を Claude Code・Antigravity・
Codex CLI に入れる。名前は `pjp-` のまま (`pjp-drawio`) で、マシンごとの設定もそのまま効く。入れ方は
[dotfiles の README](https://github.com/pollenjp/dotfiles#readme)。

<!-- pjp-agent-skills-ref-review.LINT.ThenChange(README.md:dotfiles) -->

## License

[MIT](LICENSE)
