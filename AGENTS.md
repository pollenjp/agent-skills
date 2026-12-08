# このリポジトリで作業するときの指示

3 エージェント (`claude`・`agy`・`codex`) 向けの **public な** skill の正本置き場 (`pollenjp/agent-skills`)。

`skills/pjp-<名前>/` が正本で、2 通りに配る (詳しくは `README.md` の「作り」)。

- **Claude Code の plugin `pjp`**: CI (`.github/workflows/dist.yml`) が `main` への push のたびに `scripts/render-plugin.sh` で
  render し、`dist` branch に commit を積む。`.claude-plugin/marketplace.json` (marketplace `pollenjp-agent-skills`) が `dist` を指す
- **dotfiles**: pollenjp/dotfiles の `setup` / `dotfiles apply` が、この repo の clone から 3 エージェント別に render して配る
  (`pjp-` の名前・`metadata.pjp-targets`・`metadata.pjp-pack` をそのまま効かせる)

## 編集したら

1. `./scripts/lint.sh` を流す。frontmatter が YAML として読めなくても Claude Code はエラーを出さず、description が効かなくなる。
   lint は frontmatter・名前・metadata・条件ブロック・写さないディレクトリへの参照・shfmt・shellcheck・nixfmt・
   marketplace.json と plugin.json・render した plugin・README の skill の一覧を見る
2. `./scripts/test.sh` を流す (`scripts/` か skill の script・試験を直したとき)。`pjp-d3js` を直したら `--d3js` も付ける
3. plugin の出力を見るなら `./scripts/render-plugin.sh` (出力は git が追わない `dist/`)。`claude --plugin-dir ./dist` で
   1 つの会話だけ試せる
4. commit する。`dist` branch は CI だけが書く (手で push しない・直さない)

道具 (shfmt・shellcheck・nixfmt・yq・jq) は `nix/flake.nix` の devShell にあり、script は PATH に無ければ自分で
`nix develop path:./nix` に入り直す。手で入るなら repo の root で `nix develop path:./nix` (素の `nix develop` は repo 全体を
`/nix/store` へ写す。`nix/` には `flake.nix` と `flake.lock` のほかを置かない)。

## 書くときの原則

- **public な repo。** 業務固有の手順・社内の名前・個人的な文脈を書かない。private な repo の issue・PR・commit・文書と、
  チケットの ID・URL を指さない。commit の message と PR のタイトルに、ほかの repo への参照 (`owner/repo#番号`・URL) を書かない
- **plugin で入れた人にも読める文にする。** 作り手の環境 (dotfiles の道具・`~/ghq` のパス・`pjp` コマンド・特定の hook) を
  前提にしない。入っているとは限らない道具・skill は「あれば」で書く。作り手の環境に強く頼る skill はここに置かない
- `description` は「何をするか」ではなく **「どういう時に使うか」** を書く (エージェントはここだけを見て読むかを決める)
- `SKILL.md` は短く保ち、長い手順やリファレンスは `references/` へ分ける
- **名前は `pjp-` で始める** (ディレクトリ名と `name` の両方)。plugin では render が外す (`/pjp:drawio`)
- **skill どうしの参照は `pjp-<名前>` と書く。** plugin では render が、plugin に入る skill の名前だけを `pjp:<名前>` に替える
  (パスの一部 `skills/pjp-<名前>/` と、plugin に入らない skill の名前は替えない)
- skill の `scripts/`・`assets/`・`flake.nix` などは `@SKILL_DIR@/…` で指す (dotfiles では clone の絶対パス、plugin では
  `${CLAUDE_SKILL_DIR}` になる)。`tests/` は plugin に写さないので、`SKILL.md`・`references/` から `@SKILL_DIR@/tests/…` を
  指さない (試験の場所は repo のパス `skills/pjp-<名前>/tests/…` で書く)
- エージェントごとの差分 (条件ブロック)・対象のエージェント (`metadata.pjp-targets`)・pack (`metadata.pjp-pack`)・
  skill に flake を持たせる形は `skills/README.md`

## 決まりの正は dotfiles

条件ブロック・`@SKILL_DIR@`・`metadata`・frontmatter の決まりの正は pollenjp/dotfiles の `nix/scripts/agent-render.sh`・
`check-claude-frontmatter.sh`・`check-skill-dir-refs.sh`。この repo は写しを持たず、render と lint は `scripts/dotfiles-rev` に
書いた commit のそれらを使う (`scripts/lib/common.sh` の `dotfiles_dir`)。決まりを変えるのは dotfiles の側で、ここは
commit を上げる (`README.md` の「dotfiles の commit を上げる」)。
