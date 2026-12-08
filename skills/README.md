# skill の書き方

ここに置いたディレクトリ (`skills/pjp-<名前>/`) を正本として、2 通りに配る。

| 配り方 | 出すもの | 置き場所 | skill の名前 |
| --- | --- | --- | --- |
| Claude Code の plugin `pjp` | `scripts/render-plugin.sh` (CI が `dist` branch に積む) | plugin の cache (`~/.claude/plugins/cache/pollenjp-agent-skills/pjp/<版>/skills/<名前>/`) | `/pjp:<名前>` |
| pollenjp/dotfiles | dotfiles の render (agent-render) | `~/.claude/skills/pjp-<名前>/`・`~/.gemini/config/skills/pjp-<名前>/`・`~/.codex/skills/pjp-<名前>/` | `pjp-<名前>` |

> ⚠️ **この repo は public。** 業務固有の手順・社内の名前・個人的な文脈を含む skill は、ここではなく対になる private な
> repo (`pollenjp/agent-skills-private`) に置く。作り手の環境 (dotfiles の道具・`~/ghq` のパス・`pjp` コマンド) に強く頼る
> skill も、ここには置かない (dotfiles の `nix/files/claude/skills/` に置く)。

決まり (条件ブロック・`@SKILL_DIR@`・`metadata`・frontmatter) の正は dotfiles の `nix/scripts/agent-render.sh` と
`check-claude-frontmatter.sh`・`check-skill-dir-refs.sh` で、lint (`scripts/lint.sh`) は `scripts/dotfiles-rev` の commit の
それらを流す。下はその要約と、この repo と plugin の足し分。

## 命名: `pjp-` で始める

ディレクトリ名と `SKILL.md` の `name` の両方を `pjp-<名前>` にする (小文字ケバブケース)。配信物やほかの plugin の skill と
同じ一覧に並ぶので、prefix が無いと自分のものを見分けられず、一般名詞は将来ぶつかる。plugin では render が `pjp-` を外し、
plugin の名前 `pjp` の下に入る (`/pjp:<名前>`)。

## skill を足す

```
skills/pjp-<名前>/SKILL.md
```

```markdown
---
name: pjp-my-skill
description: >-
  いつ使うかを書く。エージェントはここを読んで起動を判断するので、
  「何をするか」より「どういう時に使うか」を具体的に書く
---

# pjp-my-skill

本文。手順や規約をここに書く。
```

- 複数行の `description` は `>-` の block scalar で書く。素の複数行の文字列は、値に「: 」が入ると YAML として読めなくなり、
  「 #」から先はコメントとして黙って消える。frontmatter の中には `---` を書かない (Claude Code は値の途中の `---` でも、
  そこで frontmatter が終わったと読む)
- 足したら `README.md` と `README.ja.md` の skill の表に `/pjp:<名前>` の行を足す (lint が見る)
- 足したら・frontmatter を直したら `scripts/lint.sh` を流す

## 3 エージェント向けの条件分岐と対象指定

1. **対象のエージェント (`metadata.pjp-targets`)**: 省けば `claude agy codex` の全部に配る。特定のエージェントだけにするなら、
   `metadata:` の下に字下げした 1 行で `pjp-targets: claude` のように書く (空白で区切る)。**`claude` を含まない skill は
   plugin に入らない**
2. **条件ブロック (`<!-- @agent: … -->`)**: `SKILL.md` と `references/**/*.md` の、fenced code block の外に
   `<!-- @agent: claude -->`・`<!-- @elif-agent: agy codex -->`・`<!-- @else -->`・`<!-- @end -->` を書いて、エージェントごとに
   文を出し分ける。fenced code block の中は字のまま残る。plugin には `claude` の側だけが残る
3. **skill のディレクトリ (`@SKILL_DIR@`)**: `SKILL.md` と `references/**/*.md` の `@SKILL_DIR@` (fenced code block の中も) は、
   配るときに skill のディレクトリに置き換わる。dotfiles では clone の中の正本の絶対パス、plugin では `${CLAUDE_SKILL_DIR}`
   (Claude Code が `SKILL.md` の本文で cache のパスに置き換える) になる。`~/.claude/skills/<名前>` を直書きしない
   - `scripts/`・`assets/` など、`references/` でない直下のディレクトリの中を `scripts/x.sh` のような相対パスで書かない
     (dotfiles の配り先には写らないので、エージェントが開けない)。文の中で名前を出すだけの所も `@SKILL_DIR@/scripts/x.sh` と書く
     (lint の `check-skill-dir-refs.sh` が落とす)
   - `tests/` は plugin に写さないので、`@SKILL_DIR@/tests/…` を指さない。試験の場所は repo のパス
     (`skills/pjp-<名前>/tests/…`) で書く (plugin の検査 `scripts/check-plugin.sh` が、plugin に無いパスを指す所を落とす)

## plugin での形

`scripts/render-plugin.sh` は 1 つの skill を次のようにする (CI が `main` への push のたびに流す)。

- `SKILL.md` と `references/**/*.md` の条件ブロックを claude の側だけにし、`@SKILL_DIR@` を `${CLAUDE_SKILL_DIR}` にする
- `SKILL.md`・`references/`・`tests/` のほか (`scripts/`・`assets/`・`flake.nix`・`flake.lock`・`package.json` など) を写す。
  実行の bit も残る
- frontmatter の `name` から `pjp-` を外す。`SKILL.md` と `references/**/*.md` の、plugin に入る skill の名前 `pjp-<名前>` を
  `pjp:<名前>` にする (前後が名前やパスの続きのもの (`skills/pjp-drawio/`・`pjp-drawio-export`) は替えない)
- `references/` の文書は Read で読まれ、Claude Code が `${CLAUDE_SKILL_DIR}` を置き換えない。残っていれば、`SKILL.md` の
  末尾に、それがこの skill のディレクトリを指すことを書いた 1 行を足す
- `metadata` (`pjp-pack`・`pjp-targets`) は残る (Claude Code は読まない)

## pack に入れる (`metadata.pjp-pack`)

話題に入ったときだけ使う skill は、話題ごとの組 (pack) に入れる。`metadata:` の下に字下げした 1 行で書く。

```yaml
metadata:
  pjp-pack: diagram
```

- 効くのは dotfiles で配ったときだけ。dotfiles の setup が、pack の入口の skill (`pjp-pack-<pack>`。private な repo にある目録)
  があるマシンで、その skill を Claude Code の一覧で名前だけにする (`skillOverrides` の `name-only`)。plugin では効かない
- 書ける pack の名前は dotfiles の `check-claude-frontmatter.sh` の `packs` (lint が見る)
- どの会話でも要る skill と、入口を通らずに効く必要がある skill (依存を入れる前に読む `pjp-dep-release-age`、PR を作る前に
  読む `pjp-gh-pr-create` など) には書かない
- pack に skill を足したら、入口の目録にも載せる (入口は private な repo の側)

## script が外部ツールを要求するとき

skill の `scripts/` に置く script が手元に無いツールを要求するなら、**nix flake → mise → system** の順に用意の手段を考える
(`pip install`・`npm install -g`・`apt install` で入れない)。skill に閉じた道具は、skill のディレクトリに `flake.nix` と
**`flake.lock`** を置く (`pjp-d3js`・`pjp-drawio`・`pjp-plantuml` の形)。細部は skill `pjp-nix-flake`。

### skill に flake を持たせる

- script は、PATH に道具が無ければ skill のディレクトリを `path:` で読んで devShell に入り直す。`path:` で読むのは、git の
  repo の中の flake を素のパスで読むと、nix によっては repo 全体を `/nix/store` へ写すから (写るのは skill のディレクトリだけになる)
- 入り直すときは `readlink -f "$0"` で実体まで解いてから skill のディレクトリを取る (store に写して symlink で配る形でも
  flake を見失わない。symlink でなければ何も変わらない)。印を付けて 1 回だけにする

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
  掴み、store に写す配り方では読み取り専用で落ちる)
- lock は素の `nix flake update` で作らない・上げない。公開から 7 日以上たった nixpkgs に限る (`README.md` の「依存の版を上げる」)。
  workflow の `lock-age` は `git ls-files` で `skills/*/flake.nix` を探すので、flake を足しても workflow は直さなくてよい
- `node_modules` のような作り物は skill の中に作らない (plugin の cache は版ごとに作り直され、store の写しは読み取り専用)。
  flake で store に作り、環境変数で渡す (`pjp-d3js` の `PJP_D3JS_NODE_MODULES`)

## 試験

- skill の試験は skill の `tests/` に置く (plugin にも dotfiles の配り先にも写らない)。軽いものは `scripts/test.sh` に足し
  (CI の `test.yml` の `test` が流す)、重いもの (flake を組むもの) は `test.yml` に job を足す (`pjp-d3js` の形)
- 試験の script は、渡された相対パスでも動くように絶対パスに直してから使う
