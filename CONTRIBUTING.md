# skill の書き方

`skills/pjp-<名前>/` の skill の形と、この repo へ書き出して配るときの決まり。この repo の `skills/pjp-<名前>/` (全 16 skill) は
すべて作り手の private な正本 (`pollenjp/agent-skills-private`) から `pjp render export-public` (`export-public.sh`) で書き出した
写しであり、**この repo 側で `skills/` を直接編集しない** (下の「書き出した skill」)。repo を直す人の決まりと手順の正本は
`AGENTS.md` で、このファイルはそこから分けた、skill の形と plugin の変換にかかわる節 (`AGENTS.md` を Antigravity が読める
大きさに収めるため)。

決まり (条件ブロック・`@SKILL_DIR@`・`metadata`・frontmatter) の正は dotfiles の `nix/scripts/agent-render.sh` と
`check-claude-frontmatter.sh`・`check-skill-dir-refs.sh` で、lint はその commit のものを流す (`AGENTS.md` の「決まりの正は dotfiles」)。
下はその要約と、この repo と plugin の足し分。

## 名前と frontmatter

- **名前は `pjp-` で始める** (ディレクトリ名と `name` の両方。小文字ケバブケース)。配信物やほかの plugin の skill と同じ一覧に
  並ぶので、prefix が無いと自分のものを見分けられず、一般名詞は将来ぶつかる。plugin では render が外す (`/pjp:drawio`)
- 複数行の `description` は `>-` の block scalar で書く。素の複数行の文字列は、値に「: 」が入ると YAML として読めなくなり、
  「 #」から先はコメントとして黙って消える。frontmatter の中には `---` を書かない (Claude Code は値の途中の `---` でも、そこで
  frontmatter が終わったと読む)

  ```markdown
  ---
  name: pjp-my-skill
  description: >-
    いつ使うかを書く。「何をするか」より「どういう時に使うか」を具体的に書く
  ---

  # pjp-my-skill
  ```

- 公開する skill を正本から新しく書き出したら、`README.md` と `README.ja.md` の skill の表に `/pjp:<名前>` の行を足す (lint が見る)

## エージェントごとの差分と skill のディレクトリ

1. **対象のエージェント (`metadata.pjp-targets`)**: 省けば `claude agy codex` の全部に配る。特定のエージェントだけにするなら、
   `metadata:` の下に字下げした 1 行で `pjp-targets: claude` のように書く (空白で区切る)。**`claude` を含まない skill は
   plugin に入らない**
2. **条件ブロック**: `SKILL.md` と `references/**/*.md` の、fenced code block の外に `<!-- @agent: claude -->`・
   `<!-- @elif-agent: agy codex -->`・`<!-- @else -->`・`<!-- @end -->` を書いて、エージェントごとに文を出し分ける。fenced code
   block の中は字のまま残る。plugin には `claude` の側だけが残る。ホストの値で分ける `<!-- @host: <条件> -->`・private な正本
   だけの文 `<!-- @private -->`・ほかのファイルを入れる `<!-- @include: <相対パス> -->` も書ける (書き方は dotfiles)。この repo の
   配り方は public で、`@private` は `@else` の側になる
3. **`@SKILL_DIR@`**: `SKILL.md` と `references/**/*.md` の `@SKILL_DIR@` (fenced code block の中も) は、配るときに skill の
   ディレクトリに置き換わる。dotfiles では clone の中の正本の絶対パス、plugin では `${CLAUDE_SKILL_DIR}` (Claude Code が
   `SKILL.md` の本文で cache のパスに置き換える) になる。`~/.claude/skills/<名前>` を直書きしない
   - skill の `scripts/`・`assets/`・`flake.nix` などは `@SKILL_DIR@/…` で指す。`references/` でない直下のディレクトリの中を
     `scripts/x.sh` のような相対パスで書かない (dotfiles の配り先には写らない。lint の `check-skill-dir-refs.sh` が落とす)
   - `tests/` は plugin に写さないので、`SKILL.md`・`references/` から `@SKILL_DIR@/tests/…` を指さない。試験の場所は repo の
     パス (`skills/pjp-<名前>/tests/…`) で書く (`check-plugin.sh` が、plugin に無いパスを指す所を落とす)
4. **skill どうしの参照**: `pjp-<名前>` と書く。plugin では render が、plugin に入る skill の名前だけを `pjp:<名前>` に替える
   (前後が名前やパスの続きのもの `skills/pjp-drawio/`・`%LOCALAPPDATA%\pjp-drawio\`・`pjp-drawio-export` と、plugin に入らない
   skill の名前は替えない)

## plugin での形

`scripts/render-plugin.sh` は 1 つの skill を次のようにする。

- `SKILL.md` と `references/**/*.md` の条件ブロックを claude の側だけにし、`@SKILL_DIR@` を `${CLAUDE_SKILL_DIR}` にする
  (dotfiles の `agent-render.sh build-skill`)。`@host` は条件を全部 off (`--host ''`。誰のマシンか分からない)、`@private` は
  public の側 (`--visibility public`) で決め、`@include` は中身を入れる
- `SKILL.md`・`references/`・`tests/` のほか (`scripts/`・`assets/`・`flake.nix`・`flake.lock`・`package.json` など) を、実行の
  bit ごと写す。手元の生成物 (`result`・`node_modules`・`.direnv`) は写さない
- frontmatter の `name` から `pjp-` を外し、参照を `pjp:<名前>` にする (上の 4.)
- `references/` の文書は Read で読まれ、Claude Code が `${CLAUDE_SKILL_DIR}` を置き換えない。残っていれば、`SKILL.md` の末尾に、
  それがこの skill のディレクトリを指すことを書いた 1 行を足す (Claude Code は `SKILL.md` の本文の `${CLAUDE_SKILL_DIR}` をどこでも
  置き換え、escape も無いので、変数を指す前半は字の並びを崩して書いてある)
- `metadata` (`pjp-pack`・`pjp-targets`) は残る (Claude Code は読まない)。dist の root には `.claude-plugin/plugin.json`・
  `skills/`・`LICENSE`・`README.md` (`plugin/README.md` から印の行を除いたもの) を置く

## pack (`metadata.pjp-pack`)

話題に入ったときだけ使う skill は、`metadata:` の下に字下げした 1 行 `pjp-pack: diagram` で話題ごとの組 (pack) に入れる。

- 効くのは dotfiles で配ったときだけ。dotfiles の setup が、pack の入口の skill (`pjp-pack-<pack>`。private な repo にある目録)
  があるマシンで、その skill を Claude Code の一覧で名前だけにする (`skillOverrides` の `name-only`)。plugin では効かない
- 書ける pack の名前は dotfiles の `check-claude-frontmatter.sh` の `packs` (lint が見る)。pack に足したら入口の目録にも載せる
- どの会話でも要る skill と、入口を通らずに効く必要がある skill (依存を入れる前に読む `pjp-dep-release-age`、PR を作る前に
  読む `pjp-gh-pr-create` など) には書かない

## skill に flake を持たせる

skill の `scripts/` の script が手元に無いツールを要求するなら、**mise → nix flake → system** の順に用意の手段を考える
(`pip install`・`npm install -g`・`apt install` で入れない)。mise で入る道具だけなら、skill のディレクトリに `mise.toml`
(版を全部の桁まで固定) と `mise.lock` を置き、script から `mise exec -C <skill のディレクトリ> -- …` で起こす (skill
`pjp-dep-tools` の `references/mise.md`)。mise で用意できないもの (Chromium・フォントなど) を要る skill は、skill のディレクトリに
`flake.nix` と **`flake.lock`** を置く (`pjp-d3js`・`pjp-drawio`・`pjp-plantuml` の形。細部は skill `pjp-dep-tools`)。下は flake の形。

- script は、PATH に道具が無ければ skill のディレクトリを `path:` で読んで devShell に入り直す (素のパスは、nix によっては
  repo 全体を `/nix/store` へ写す)。`readlink -f "$0"` で実体まで解いてから skill のディレクトリを取り、印を付けて 1 回だけにする

  ```bash
  if ! command -v <tool> &>/dev/null; then
    if [[ -z ${MY_SKILL_REEXEC:-} ]] && command -v nix &>/dev/null; then
      export MY_SKILL_REEXEC=1
      skill_dir=$(cd -- "$(dirname -- "$(readlink -f -- "$0")")/.." && pwd -P)
      exec nix develop "path:${skill_dir}" --command "$0" "$@"
    fi
    echo "<tool> が見つかりません。nix があれば devShell へ入り直します。" >&2
    exit 1
  fi
  ```

- **`flake.lock` を必ず commit する。** lock が無いと nix がその場で lock を書こうとする (plugin の cache では先端の nixpkgs を
  掴み、store に写す配り方では読み取り専用で落ちる)。作る・上げるのは `AGENTS.md` の「依存の版を上げる」の手順で
- `node_modules` のような作り物は skill の中に作らない。flake で store に作り、環境変数で渡す (`pjp-d3js` の `PJP_D3JS_NODE_MODULES`)

## 書き出した skill

この repo の `skills/pjp-*/` (全 16 skill) は、すべて作り手の private な正本 (`pollenjp/agent-skills-private`) から
`pjp render export-public` (`export-public.sh`) で書き出した写しで、`SKILL.md` と `references/**/*.md` の先頭 (frontmatter があれば
その直後) に `<!-- Generated by pjp render export-public; do not edit directly. -->` の印が入る。

- **この repo 側で `skills/` を直接編集しない** (次の書き出しで上書きされ、正本側の `export-public.sh --check` も落ちる)。
  直すところ・新しく足す skill・skill の `flake.lock` や依存の更新は、すべて private な正本を直して `export-public.sh` で
  書き出し直し、出た差分をこの repo に commit する
- `pjp render export-public` は `@private` と `@host` の `privateSkills`・`devTracker` を public の側へ畳み、`@agent`・
  `@host: onePassword`・`@SKILL_DIR@` は残し、frontmatter の `metadata.pjp-public-export` を外す
- 書き出しは skill の一番上の `tests/` を消さない。この repo の公開 CI で維持する試験は、`skills/pjp-<名前>/tests/` に置く
  (`pjp-d3js`・`pjp-diagram-diff-anim`・`pjp-drawio`・`pjp-ref-review-builder`・`pjp-release`)

## 試験

- skill の試験は skill の `tests/` に置く (plugin にも dotfiles の配り先にも写らない)。軽いものは `scripts/test.sh` に足し
  (CI の `test.yml` の `test` が流す)、重いもの (flake を組むもの) は `test.yml` に job を足す (`pjp-d3js` の形)。独立 `go.mod` を
  持つモジュールは `scripts/test.sh` が自動で探して `go test ./...` を流す
- 試験の script は、渡された相対パスでも動くように絶対パスに直してから使う
