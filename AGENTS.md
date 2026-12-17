# このリポジトリで作業するときの指示

3 エージェント (`claude`・`agy`・`codex`) 向けの **public な** skill の正本置き場 (`pollenjp/agent-skills`)。repo を直す人
(エージェント) への決まりと手順は、このファイルに書く。

## 配り方

`skills/pjp-<名前>/` が正本で、2 通りに配る。

| 配り方 | 作るもの | 置き場所 | skill の名前 |
| --- | --- | --- | --- |
| Claude Code の plugin `pjp` | CI (`.github/workflows/dist.yml`) が `main` への push のたびに `scripts/render-plugin.sh` で render し、`dist` branch に commit を積む | plugin の cache (`~/.claude/plugins/cache/pollenjp-agent-skills/pjp/<版>/skills/<名前>/`) | `/pjp:<名前>` |
| pollenjp/dotfiles | dotfiles の `setup` / `dotfiles apply` が、この repo の clone から 3 エージェント別に render する | `~/.claude/skills/pjp-<名前>/`・`~/.gemini/config/skills/pjp-<名前>/`・`~/.codex/skills/pjp-<名前>/` | `pjp-<名前>` |

- `main` は正本だけを持つ。`dist` は CI だけが書く生成物の branch で、手で push しない・直さない
- `.claude-plugin/marketplace.json` (marketplace `pollenjp-agent-skills`) は、plugin `pjp` の source を
  `{"source": "github", "repo": "pollenjp/agent-skills", "ref": "dist"}` にしている
- `plugin/plugin.json` (dist の `.claude-plugin/plugin.json` になる) に `version` を書かない。版は `dist` の commit で決まり、
  commit を積めば入れた人に届く
- dotfiles の配り方は `pjp-` の名前と `metadata.pjp-targets`・`metadata.pjp-pack` をそのまま効かせる。plugin では効かない

## この repo に置く文書

- **文書は、入れる人・使う人に向けたものだけにする** (`README.md`・`README.ja.md`・dist の README になる `plugin/README.md`)。
  README には入れ方・使い方・要る道具だけを書く
- **spec・ADR・実装計画などの作り手の文書は、ここに置かず、private な `pollenjp/agent-skills-private` の `docs/` に置く**
  (pollenjp/dotfiles が設計の文書を dotfiles-private に置くのと同じ形)。この repo は public で、push した時点で公開されるので、
  書く前に置き場所を決める。`docs/` は作らない
- repo を直す人の手順と決まり (編集の流れ・skill の書き方・dotfiles の commit や依存の版の上げ方) は、README ではなくこのファイルに書く

## 編集したら

1. `./scripts/lint.sh` を流す。frontmatter が YAML として読めなくても Claude Code はエラーを出さず、description が効かなくなる。
   lint が見るものは `scripts/lint.sh` の頭に並べてある (ここには写さない)
2. `./scripts/test.sh` を流す (`scripts/` か skill の script・試験を直したとき)。`pjp-d3js` を直したら `--d3js`、
   `pjp-diagram-diff-anim` を直したら `--diff-anim` も付ける (初回は flake の道具とフォントを取るので時間がかかる)
3. plugin の出力を見るなら `./scripts/render-plugin.sh` (出力は git が追わない `dist/`)。`claude --plugin-dir ./dist` で
   1 つの会話だけ試せる。確かめは `./scripts/check-plugin.sh dist --src skills`
4. commit する
5. PR を出す前に、下の「review」の手順を流す

道具は `nix/flake.nix` の devShell に並べてあり、script は PATH に無ければ自分で `nix develop path:./nix` に入り直す。手で入るなら
repo の root で `nix develop path:./nix` (素の `nix develop` は repo 全体を `/nix/store` へ写す。`nix/` には `flake.nix` と
`flake.lock` のほかを置かない)。

## 変える前に参照元を洗う

- 名前 (script の関数・変数・環境変数・引数・ファイルのパス・skill の名前・frontmatter と `metadata` のキー・JSON の欄・文書の
  見出し) を変える・消す・意味を変える前に、参照元 (呼ぶ側・指す側) をその都度 rg で引く (`rg -n --hidden -g '!.git' -F '<名前>'`)。
  コメントの一覧は当てにしない (この repo は一覧を書かない)
- 文字で結ばれた所は、名前で探しても出ないので、次の表で引く:

  | 結合 | この repo の例 | 守り・探し方 |
  | --- | --- | --- |
  | 英語と日本語の文書 | `README.md` ↔ `README.ja.md`、`plugin/README.md` の英語と日本語 | 印。片方だけの変更は PR の CI の lint が止める (手元は `AGENT_SKILLS_IFCHANGE_BASE=origin/main ./scripts/lint.sh`)。`plugin/README.md` の印は render が dist に写さない |
  | skill の名前 | `skills/pjp-<名前>/` ↔ README の `/pjp:<名前>` ↔ 文書の `pjp-<名前>` (render が `pjp:<名前>` にする) | 3 つの形で rg。README の表は lint が両向きに見る |
  | skill の説明と要る道具 | skill の `description`・flake・script ↔ README の skill の表と「要る道具」・`plugin/plugin.json` の説明 | 目で揃える (lint は表の名前だけを見る) |
  | plugin の説明 | `plugin/plugin.json` ↔ `.claude-plugin/marketplace.json` の `plugins[0]` | lint が同じかを見る |
  | plugin の形 | `scripts/render-plugin.sh` ↔ `scripts/check-plugin.sh` ↔ この文書の「plugin での形」。plugin の dir の名前 (`pjp-` を外す) ↔ `pjp-diagram-diff-anim` の `scripts/lib/native.mjs` (隣の `drawio/` を探す) | 作り物で両方を流す試験 (`scripts/test-render-plugin.sh`)。dir の名前は、plugin を render して探させる試験 (`skills/pjp-diagram-diff-anim/tests/run.sh`)。この文書は目で |
  | 道具・lint・test の中身 | `nix/flake.nix`・`scripts/lint.sh`・`scripts/test.sh` ↔ この文書・workflow のコメント | この文書と workflow は flake と script を指すだけにし、並びを写さない |
  | repo の道具と写しの script | `nix/` の devShell の python3・jq ↔ `pjp-diagram-architecture-editor` の `scripts/open.sh` (python3 も jq も無いと 3 つ上の `nix/` に入り直す) | PATH から python3 と jq を外して open.sh を打つ試験 (`skills/pjp-diagram-architecture-editor/tests/run.sh`) |
  | review の skill | `.claude/settings.json` の hook ↔ `.claude/skills/pjp-agent-skills-ref-review/scripts/` ↔ 雛形 `skills/pjp-ref-review-builder/assets/review-skill/scripts/` | lint が hook (matcher と command) を流して確かめ、script が雛形と同じ字かを見る (雛形を直したら写し直す) |
  | review の skill の手順 | `.claude/skills/pjp-agent-skills-ref-review/SKILL.md` ↔ 雛形の `SKILL.md.tmpl` | 目で (置き字を埋め、この repo の言葉に直した写し。雛形の手順を変えたら写しも見る) |
  | 印の行の決まり | `scripts/lib/common.sh` の `marker_line_re` (plugin に印を残さない) ↔ 雛形の `check_ifchange.py` の `COMMENT_STYLES` | 試験 (`scripts/test-render-plugin.sh`) が開きごとに比べる |
  | builder の文書と雛形 | `skills/pjp-ref-review-builder/` の `SKILL.md`・`references/` ↔ 雛形の script と `SKILL.md.tmpl` | builder の試験 (`skills/pjp-ref-review-builder/tests/test_docs.py`) が並び・command・置き字を比べる。終了コードなどの説明の文は目で |
  | skill どうしの節の参照 | `pjp-merge-pr` の「6. merge の後」↔ `pjp-release` の「1.」「3.」(と逆向きの参照) | 試験 (`skills/pjp-release/tests/test_docs.sh`) が見出しと指す字を比べる |
  | 配り方の決まり | skill の置き方・`metadata` のキー・`@SKILL_DIR@`・条件ブロック ↔ dotfiles の render と lint の script | 別の repo。`scripts/dotfiles-rev` の commit の script を読む |
  | pack の目録 | skill の名前・`metadata.pjp-pack` ↔ pack の入口の skill (private な repo の目録) | 別の repo。名前を変えたら目録も直す (PR の本文に書く) |
  | 書き出した skill | 頭に `Generated by pjp render export-public` の印がある skill ↔ 作り手の private な正本 | 別の repo。ここで直さない (「書き出した skill」) |

- 見つけた参照元は同じ PR で直す。直さない (別の repo にある) なら、わけを PR の本文に書く

## コメント

- 参照元 (呼ぶ側) の一覧をコメントに書かない。参照元は増えるたびに古くなり、機械で確かめられず、古い一覧は一覧の外を見落とさせる
  (無いより悪い)
- コメントには、呼ばれる側の事実を書く: 契約 (入力・出力・不変条件)・なぜこの形か・変えたら何が変わるか
- grep で見えない結合は、コメントでなく機械で守る。選ぶ順: 1 つの源から生成 > 両方を読む test (見本の fixture) > 印
  (`<name>.LINT.IfChange(<塊の名前>)` と `<name>.LINT.ThenChange(<パス>:<塊の名前>, …)`。`<name>` は
  `.claude/skills/pjp-agent-skills-ref-review/scripts/check_ifchange.py` の `NAME`、空なら `pjp-agent-skills-ref-review`)
- 印は行の頭のコメントに書き (md は `<!-- … -->`)、塊の名前を必ず付け、組の塊は互いを指す。印を説明する文と例では、頭の名前を
  `<name>` の置き字のまま書く (本当の名前で書くと、検査が印として読む)
- `skills/` の配る文書 (`SKILL.md`・`references/`) と雛形 (`assets/`) には印を置かない。plugin と dotfiles で配られてほかの人の
  agent が読む文に混ざり、雛形はほかの repo へ写る。skill の中の結合は、その skill の `tests/` (どちらにも写らない) の試験で守る。
  plugin に印の行が残っていれば `scripts/check-plugin.sh` が落とす

## review

- PR を出す前 (`gh pr create`・`gh pr ready` の前) に、repo の skill `pjp-agent-skills-ref-review` の手順
  (`.claude/skills/pjp-agent-skills-ref-review/SKILL.md`) を流す。skill を読み込めない agent も、そのファイルを読んで同じ手順を流す
- 手順の最後に、確かめた HEAD に印を付ける (`python3 .claude/skills/pjp-agent-skills-ref-review/scripts/pr_gate.py mark`)。
  印の無い HEAD で `gh pr create`・`gh pr ready` を打つと、hook (Claude Code。`.claude/settings.json`) が止める
- 確かめの要らない PR (文書だけなど) は、コマンドの頭に `REF_REVIEW_SKIP='<わけ>'` を付けて打ち、わけを PR の本文に書く
- 印の塊の片方だけを変えた PR は、lint (CI) が止める。片方だけでよいわけがあれば、commit の message の行の頭に
  `NO_IFTTT=<わけ>` を書く

## 書くときの原則

- **public な repo。** 業務固有の手順・社内の名前・個人的な文脈を書かない。private な repo の issue・PR・commit・文書と、
  チケットの ID・URL を指さない。commit の message と PR のタイトルに、ほかの repo への参照 (`owner/repo#番号`・URL) を書かない
- **plugin で入れた人にも読める文にする。** 作り手の環境 (dotfiles の道具・`~/ghq` のパス・`pjp` コマンド・特定の hook) を
  前提にしない。入っているとは限らない道具・skill は「あれば」で書く。作り手の環境に強く頼る skill はここに置かず、
  dotfiles の `nix/files/claude/skills/` に置く。業務・個人の文脈を含む skill は private な repo に置く
- `description` は「何をするか」ではなく **「どういう時に使うか」** を書く (エージェントはここだけを見て読むかを決める)
- `SKILL.md` は短く保ち、長い手順やリファレンスは `references/` へ分ける

## skill の書き方

決まり (条件ブロック・`@SKILL_DIR@`・`metadata`・frontmatter) の正は dotfiles の `nix/scripts/agent-render.sh` と
`check-claude-frontmatter.sh`・`check-skill-dir-refs.sh` で、lint はその commit のものを流す (下の「決まりの正は dotfiles」)。
下はその要約と、この repo と plugin の足し分。

### 名前と frontmatter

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

- skill を足したら、`README.md` と `README.ja.md` の skill の表に `/pjp:<名前>` の行を足す (lint が見る)

### エージェントごとの差分と skill のディレクトリ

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

### plugin での形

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

### pack (`metadata.pjp-pack`)

話題に入ったときだけ使う skill は、`metadata:` の下に字下げした 1 行 `pjp-pack: diagram` で話題ごとの組 (pack) に入れる。

- 効くのは dotfiles で配ったときだけ。dotfiles の setup が、pack の入口の skill (`pjp-pack-<pack>`。private な repo にある目録)
  があるマシンで、その skill を Claude Code の一覧で名前だけにする (`skillOverrides` の `name-only`)。plugin では効かない
- 書ける pack の名前は dotfiles の `check-claude-frontmatter.sh` の `packs` (lint が見る)。pack に足したら入口の目録にも載せる
- どの会話でも要る skill と、入口を通らずに効く必要がある skill (依存を入れる前に読む `pjp-dep-release-age`、PR を作る前に
  読む `pjp-gh-pr-create` など) には書かない

### skill に flake を持たせる

skill の `scripts/` の script が手元に無いツールを要求するなら、**mise → nix flake → system** の順に用意の手段を考える
(`pip install`・`npm install -g`・`apt install` で入れない)。mise で入る道具だけなら、skill のディレクトリに `mise.toml`
(版を全部の桁まで固定) と `mise.lock` を置き、script から `mise exec -C <skill のディレクトリ> -- …` で起こす (skill
`pjp-nix-flake` の `references/mise.md`)。mise で用意できないもの (Chromium・フォントなど) を要る skill は、skill のディレクトリに
`flake.nix` と **`flake.lock`** を置く (`pjp-d3js`・`pjp-drawio`・`pjp-plantuml` の形。細部は skill `pjp-nix-flake`)。下は flake の形。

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
  掴み、store に写す配り方では読み取り専用で落ちる)。作る・上げるのは下の「依存の版を上げる」の手順で
- `node_modules` のような作り物は skill の中に作らない。flake で store に作り、環境変数で渡す (`pjp-d3js` の `PJP_D3JS_NODE_MODULES`)

### 書き出した skill

frontmatter の直後に `<!-- Generated by pjp render export-public; do not edit directly. -->` がある skill は、作り手の private な
正本から `pjp render export-public` で書き出した写し (`rg -l 'Generated by pjp render export-public' skills/` で引く)。

- ここで直さない (次の書き出しで上書きされる)。直すところは正本を直して書き出し直し、出た差分をこの repo に commit する
- 書き出しは skill の一番上の `tests/` を消さない。写しの試験は、この repo の `tests/` に置く (`pjp-diagram-diff-anim`)

### 試験

- skill の試験は skill の `tests/` に置く (plugin にも dotfiles の配り先にも写らない)。軽いものは `scripts/test.sh` に足し
  (CI の `test.yml` の `test` が流す)、重いもの (flake を組むもの) は `test.yml` に job を足す (`pjp-d3js` の形)
- 試験の script は、渡された相対パスでも動くように絶対パスに直してから使う

## 決まりの正は dotfiles

条件ブロック・`@SKILL_DIR@`・`metadata`・frontmatter の決まりの正は pollenjp/dotfiles の `nix/scripts/agent-render.sh`・
`check-claude-frontmatter.sh`・`check-skill-dir-refs.sh`。この repo は写しを持たず、render と lint は `scripts/dotfiles-rev` に
書いた commit のそれらを、sparse checkout で取り出して使う (`scripts/lib/common.sh` の `dotfiles_dir`。
`${XDG_CACHE_HOME:-~/.cache}/agent-skills/` に置く)。`agent-render.sh` は、同じ commit の `pjp-render` (Rust。
`nix/pkgs/pjp-tools/crates/pjp-render`) を nix で作って使う (手元の exe を使うなら `PJP_RENDER=<exe>`)。dotfiles の `main` が
変わっても、plugin は勝手に変わらない。決まりを変えるのは dotfiles の側で、ここは commit を上げる。

### dotfiles の commit を上げる

```sh
git ls-remote https://github.com/pollenjp/dotfiles.git refs/heads/main | cut -f1 >scripts/dotfiles-rev
./scripts/lint.sh && ./scripts/test.sh
```

- PR を出す前に、2 つの commit の間の 3 つの script と `nix/pkgs/pjp-tools/crates/pjp-render` の変更を読む
- push する前の dotfiles の clone で試すなら、`./scripts/lint.sh`・`./scripts/render-plugin.sh` に
  `AGENT_SKILLS_DOTFILES_DIR=<clone>` を付ける

## 依存の版を上げる

`flake.lock` (`nix/` と、flake を持つ skill) は、公開から 7 日以上たった nixpkgs だけを pin する。素の `nix flake update` は使わず、
dotfiles の同じ commit の `flake-lock-age` で上げる (lock がまだ無い flake も、これで作る)。

```sh
nix run "github:pollenjp/dotfiles/$(cat scripts/dotfiles-rev)?dir=nix#flake-lock-age" -- update ./nix ./skills/pjp-plantuml
```

- workflow の `lock-age` が、repo の中の `flake.lock` を全部見る (`git ls-files` で探すので、flake を足しても workflow は直さない)
- `pjp-d3js` の npm のパッケージは、`skills/pjp-d3js/SKILL.md` の「版」に従う
