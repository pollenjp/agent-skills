# このリポジトリで作業するときの指示

3 エージェント (`claude`・`agy`・`codex`) 向けの **public な** skill の公開・配布リポジトリ (`pollenjp/agent-skills`)。
`skills/pjp-<名前>/` (全 16 skill) はすべて作り手の private な正本 (`pollenjp/agent-skills-private`) から
`pjp render export-public` (`export-public.sh`) で書き出した写しであり、**この repo 側で `skills/` を直接編集しない**
(直すと次の書き出しで上書きされる。この repo が直接の正本として持つのは `skills/*/tests/` の公開 CI 用の試験・`scripts/`・
`plugin/`・`.claude-plugin/`・README など)。repo を直す人 (エージェント) への決まりと手順は、このファイルに書く。

## 配り方

書き出した `skills/pjp-<名前>/` から、2 通りに配る。

| 配り方 | 作るもの | 置き場所 | skill の名前 |
| --- | --- | --- | --- |
| Claude Code の plugin `pjp` | CI (`.github/workflows/dist.yml`) が `main` への push のたびに `scripts/render-plugin.sh` で render し、`dist` branch に commit を積む | plugin の cache (`~/.claude/plugins/cache/pollenjp-agent-skills/pjp/<版>/skills/<名前>/`) | `/pjp:<名前>` |
| pollenjp/dotfiles | dotfiles の `setup` / `dotfiles apply` が、この repo の clone から 3 エージェント別に render する | `~/.claude/skills/pjp-<名前>/`・`~/.gemini/config/skills/pjp-<名前>/`・`~/.codex/skills/pjp-<名前>/` | `pjp-<名前>` |

- `main` は書き出した `skills/` と配布・検査の仕組みを持つ (`skills/` の編集の正本は private な `pollenjp/agent-skills-private`)。
  `dist` は CI だけが書く生成物の branch で、手で push しない・直さない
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
- repo を直す人の手順と決まり (編集の流れ・skill の書き方・dotfiles の commit や依存の版の上げ方) は、README ではなくこのファイルに書く。
  skill を書くときだけ要る節は `CONTRIBUTING.md` に分ける (Antigravity はこのファイルを 24,000 bytes までしか読まず、超えた分を
  黙って切る。lint が大きさを見る)

## 編集したら

`skills/` の中身を変えるときは、ここで直接直さず private な正本を直して `export-public.sh` で書き出し直す
(`CONTRIBUTING.md` の「書き出した skill」)。書き出しを反映したとき・この repo の `scripts/` や試験・文書を直したときは、次を流す。

1. `./scripts/lint.sh` を流す。frontmatter が YAML として読めなくても Claude Code はエラーを出さず、description が効かなくなる。
   lint が見るものは `scripts/lint.sh` の頭に並べてある (ここには写さない)
2. `./scripts/test.sh` を流す (`scripts/` か skill の script・試験を直したとき)。`pjp-d3js` を直したら `--d3js`、
   `pjp-diagram-diff-anim` を直したら `--diff-anim` も付ける (初回は flake の道具とフォントを取るので時間がかかる)
3. plugin の出力を見るなら `./scripts/render-plugin.sh` (出力は git が追わない `dist/`)。`claude --plugin-dir ./dist` で
   1 つの会話だけ試せる。確かめは `./scripts/check-plugin.sh dist --src skills`
4. commit する
5. PR を出す前に、下の「review」の手順を流す

道具は `nix/flake.nix` の devShell と `mise.toml` (`mise.lock`) に並べてあり、script は PATH に無ければ自分で `nix develop path:./nix` と `mise exec` に入り直す。手で入るなら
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
  | plugin の形 | `scripts/render-plugin.sh` ↔ `scripts/check-plugin.sh` ↔ `CONTRIBUTING.md` の「plugin での形」。plugin の dir の名前 (`pjp-` を外す) ↔ `pjp-diagram-diff-anim` の `scripts/lib/native.mjs` (隣の `drawio/` を探す) | 作り物で両方を流す試験 (`scripts/test-render-plugin.sh`)。dir の名前は、plugin を render して探させる試験 (`skills/pjp-diagram-diff-anim/tests/run.sh`)。文書は目で |
  | 道具・lint・test の中身 | `nix/flake.nix`・`mise.toml`・`scripts/lint.sh`・`scripts/test.sh` ↔ この文書・workflow のコメント | この文書と workflow は flake・`mise.toml`・script を指すだけにし、並びを写さない |
  | repo の道具と写しの script | `mise.toml` の go・`nix/` の devShell の jq・mise ↔ `pjp-diagram-pjpd` の `scripts/open.sh` (go も jq も無いと 3 つ上の `mise.toml` か `nix/` に入り直す) | PATH から go・jq・mise を外して open.sh を打つ試験 (`skills/pjp-diagram-pjpd/scripts/open_test.go`) |
  | review の skill | `.claude/settings.json`・`.agents/hooks.json`・`.codex/hooks.json` の hook ↔ `.claude/skills/pjp-agent-skills-ref-review/scripts/` ↔ 雛形 `skills/pjp-ref-review-builder/assets/review-skill/scripts/` | lint が 3 つの hook (matcher と command) を流して確かめ、script が雛形と同じ字かを見る (雛形を直したら写し直す。登録は `mise exec -- go -C .claude/skills/pjp-agent-skills-ref-review/scripts tool pr_gate hook-config --agent <agent> --write <ファイル>` で書き直す) |
  | repo の skill の置き場 | `.claude/skills/` ↔ `.agents/skills.json` の `entries` (Antigravity は `.claude/skills/` を探さない) | lint が `entries` に `.claude/skills` があるかを見る |
  | review の skill の手順 | `.claude/skills/pjp-agent-skills-ref-review/SKILL.md` ↔ 雛形の `SKILL.md.tmpl` | 目で (置き字を埋め、この repo の言葉に直した写し。雛形の手順を変えたら写しも見る) |
  | 印の行の決まり | `scripts/lib/common.sh` の `marker_line_re` (plugin に印を残さない) ↔ 雛形の `cmd/check_ifchange/main.go` の `CommentStyles` | 試験 (`scripts/test-render-plugin.sh`) が開きごとに比べる |
  | builder の文書と雛形 | `skills/pjp-ref-review-builder/` の `SKILL.md`・`references/` ↔ 雛形の script と `SKILL.md.tmpl` | builder の試験 (`skills/pjp-ref-review-builder/tests/docs_test.go`) が並び・command・置き字を比べる。終了コードなどの説明の文は目で |
  | skill どうしの節の参照 | `pjp-merge-pr` の「6. merge の後」↔ `pjp-release` の「1.」「3.」(と逆向きの参照) | 試験 (`skills/pjp-release/tests/test_docs.sh`) が見出しと指す字を比べる |
  | 配り方の決まり | skill の置き方・`metadata` のキー・`@SKILL_DIR@`・条件ブロック ↔ dotfiles の render と lint の script | 別の repo。`scripts/dotfiles-rev` の commit の script を読む |
  | pack の目録 | skill の名前・`metadata.pjp-pack` ↔ pack の入口の skill (private な repo の目録) | 別の repo。名前を変えたら目録も直す (PR の本文に書く) |
  | 書き出した skill | `skills/pjp-*/` (全 16 skill。頭に `Generated by pjp render export-public` の印がある) ↔ 作り手の private な正本 | 別の repo (`export-public.sh --check` が照合)。`skills/` はここで直接直さない (`CONTRIBUTING.md` の「書き出した skill」) |

- 見つけた参照元は同じ PR で直す。直さない (別の repo にある) なら、わけを PR の本文に書く

## コメント

- 参照元 (呼ぶ側) の一覧をコメントに書かない。参照元は増えるたびに古くなり、機械で確かめられず、古い一覧は一覧の外を見落とさせる
  (無いより悪い)
- コメントには、呼ばれる側の事実を書く: 契約 (入力・出力・不変条件)・なぜこの形か・変えたら何が変わるか
- grep で見えない結合は、コメントでなく機械で守る。選ぶ順: 1 つの源から生成 > 両方を読む test (見本の fixture) > 印
  (`<name>.LINT.IfChange(<塊の名前>)` と `<name>.LINT.ThenChange(<パス>:<塊の名前>, …)`。`<name>` は
  `.claude/skills/pjp-agent-skills-ref-review/scripts/cmd/check_ifchange/main.go` の `Name`、空なら `pjp-agent-skills-ref-review`)
- 印は行の頭のコメントに書き (md は `<!-- … -->`)、塊の名前を必ず付け、組の塊は互いを指す。印を説明する文と例では、頭の名前を
  `<name>` の置き字のまま書く (本当の名前で書くと、検査が印として読む)
- `skills/` の配る文書 (`SKILL.md`・`references/`) と雛形 (`assets/`) には印を置かない。plugin と dotfiles で配られてほかの人の
  agent が読む文に混ざり、雛形はほかの repo へ写る。skill の中の結合は、その skill の `tests/` (どちらにも写らない) の試験で守る。
  plugin に印の行が残っていれば `scripts/check-plugin.sh` が落とす

## review

- PR を出す前 (`gh pr create`・`gh pr ready` の前) に、repo の skill `pjp-agent-skills-ref-review` の手順
  (`.claude/skills/pjp-agent-skills-ref-review/SKILL.md`) を流す。skill を読み込めない agent も、そのファイルを読んで同じ手順を流す
- 手順の最後に、確かめた HEAD に印を付ける (`mise exec -- go -C .claude/skills/pjp-agent-skills-ref-review/scripts tool pr_gate mark`)。
  印の無い HEAD で `gh pr create`・`gh pr ready` を打つと、hook (Claude Code は `.claude/settings.json`、Antigravity は
  `.agents/hooks.json`、Codex CLI は `.codex/hooks.json`) が止める。Codex CLI は足した・変えた hook を信頼するまで流さないことがあるので、
  `/hooks` で信頼する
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

`skills/pjp-*/` (全 16 skill) はすべて作り手の private な正本から `pjp render export-public` (`export-public.sh`) で書き出した写しで、
この repo 側で直接編集しない。正本から書き出される skill の契約と、この repo の plugin render・試験の決まりは `CONTRIBUTING.md` を読む
(名前と frontmatter・エージェントごとの差分と skill のディレクトリ・plugin での形・pack・skill に flake を持たせる・書き出した skill・試験)。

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
nix run "github:pollenjp/dotfiles/$(cat scripts/dotfiles-rev)?dir=nix#flake-lock-age" -- update ./nix
```

- skill の `flake.lock` と `pjp-d3js` の npm のパッケージは、private な正本の側で上げて `export-public.sh` で書き出す
- workflow の `lock-age` が、repo の中の `flake.lock` を全部見る (`git ls-files` で探すので、flake を足しても workflow は直さない)
