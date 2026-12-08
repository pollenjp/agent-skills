# agent-skills

English: [README.md](README.md)

pollenjp の agent skill (`pjp-*`) の public な置き場。Claude Code・Antigravity・Codex CLI 向けで、Claude Code には plugin
`pjp` として入れられる。[pollenjp/dotfiles](https://github.com/pollenjp/dotfiles) でも入れられる。skill は日本語で書いてある。

公開しない skill は、対になる private な repo `pollenjp/agent-skills-private` に置いている。

## skill

| skill (plugin での名前) | 使うとき |
| --- | --- |
| `/pjp:d3js` | D3.js / Observable Plot でグラフや独自の可視化を描き、SVG / PNG に書き出す (Nix が要る) |
| `/pjp:drawio` | draw.io で図を描き、画面の無い所でも SVG / PNG に書き出す (Nix が要る) |
| `/pjp:plantuml` | PlantUML で図を描き、SVG / PNG に書き出す (Nix が要る) |
| `/pjp:nix-flake` | repo や script が要る道具を Nix flake で用意し、`flake.lock` を公開から 7 日の猶予つきで上げる |
| `/pjp:dep-release-age` | 依存を足す・上げるときに、公開から 7 日以上たった版だけを使う |
| `/pjp:gh-repo-create` | GitHub に repo を作った直後に、PR の設定を 2 つ on にする |
| `/pjp:gh-pr-create` | `gh` で作った PR の Assignees に自分を付ける |
| `/pjp:repo-multi-agent` | repo を Claude Code・Antigravity・Codex CLI の 3 つで使える形に整える (AGENTS.md・skill・rule・hook) |

Claude は、作業が description に合えば自分で skill を読むので、名前を打つことはあまり無い。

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

- **更新**: plugin は `dist` branch を指すので、`main` の変更は新しい版として届く。自分で足した marketplace は、既定では
  自動で更新されない。`claude plugin update pjp@pollenjp-agent-skills` を打つか、`/plugin` の Marketplaces で
  `pollenjp-agent-skills` の auto-update を on にする
- **Nix**: `d3js`・`drawio`・`plantuml` の書き出しの script は、flake の使える [Nix](https://nixos.org/) が要る
  (たとえば [Determinate Nix installer](https://github.com/DeterminateSystems/nix-installer))。script は skill ごとの
  devShell に自分で入り直し、system には何も入れない。初めて流すときに道具を取ってくる
- **dotfiles と一緒に**: pollenjp/dotfiles でこの skill を入れているマシンには、plugin を入れない (`pjp-drawio` と
  `/pjp:drawio` のように、同じ skill が 2 つ並ぶ)
- **外す**: `claude plugin uninstall pjp@pollenjp-agent-skills` のあと `claude plugin marketplace remove pollenjp-agent-skills`

## dotfiles で入れる

[pollenjp/dotfiles](https://github.com/pollenjp/dotfiles) は、この repo を clone し、同じ skill を Claude Code・Antigravity・
Codex CLI 向けに render して配る。名前は `pjp-` のまま、マシンごとの設定 (どのエージェントに配るか・pack で一覧に名前だけ
出す skill) もそのまま効く。入れ方は [dotfiles の README](https://github.com/pollenjp/dotfiles#readme)。

## 作り

```mermaid
flowchart LR
  src["main: skills/pjp-*/<br>(正本)"]
  dist["dist branch<br>plugin pjp"]
  cc["Claude Code<br>/pjp:*"]
  dot["pollenjp/dotfiles"]
  agents["Claude Code / Antigravity / Codex CLI<br>pjp-*"]
  src -- "CI: scripts/render-plugin.sh" --> dist
  dist -- "/plugin install" --> cc
  src -- "clone してエージェントごとに render" --> dot
  dot --> agents
```

- `main` は、skill の正本 (`skills/pjp-<名前>/`) だけを持つ。skill には、エージェントごとの条件ブロック
  (`<!-- @agent: claude -->`)・skill のディレクトリを指す `@SKILL_DIR@`・dotfiles だけが読む `metadata`
  (`pjp-targets`・`pjp-pack`) を書ける。書き方は [skills/README.md](skills/README.md)
- `main` への push のたびに、CI (`.github/workflows/dist.yml`) が plugin を render して `dist` branch に commit を積む。
  render は、条件ブロックの Claude Code の側を残し、`@SKILL_DIR@` を `${CLAUDE_SKILL_DIR}` にし、skill の名前から `pjp-` を
  外し (`/pjp:drawio`)、plugin に入る skill どうしの参照を `pjp:<名前>` にし、script・assets・flake のファイルを写す。
  試験 (tests/) は写さない
- `plugin.json` に `version` を書かないので、plugin の版は `dist` の commit で決まる
- `main` の `.claude-plugin/marketplace.json` が、plugin `pjp` の source を
  `{"source": "github", "repo": "pollenjp/agent-skills", "ref": "dist"}` にしている

## 手元で直す

```sh
scripts/lint.sh              # frontmatter・名前・ファイルへの参照・shfmt・shellcheck・nixfmt・render した plugin
scripts/test.sh              # scripts/ の script の試験と、drawio の書き出しの script の試験
scripts/test.sh --d3js       # d3js の書き出しの試験も (初回は時間がかかる)
scripts/render-plugin.sh     # plugin を dist/ に render する (git は追わない)
claude --plugin-dir ./dist   # render した plugin を 1 つの会話で試す
```

script は、道具が無ければ `nix/` の devShell に自分で入り直す (手で入るなら `nix develop path:./nix`)。直すときの決まりは
[AGENTS.md](AGENTS.md)、skill の書き方は [skills/README.md](skills/README.md)。

### dotfiles の commit を上げる

skill の書き方の決まりの正は pollenjp/dotfiles にある (`nix/scripts/agent-render.sh`・`check-claude-frontmatter.sh`・
`check-skill-dir-refs.sh`)。この repo は写しを持たず、render と lint は `scripts/dotfiles-rev` に書いた commit のそれらを
使う。dotfiles の `main` が変わっても、plugin は勝手に変わらない。dotfiles に追いつくときは:

```sh
git ls-remote https://github.com/pollenjp/dotfiles.git refs/heads/main | cut -f1 >scripts/dotfiles-rev
scripts/lint.sh && scripts/test.sh
```

PR を出す前に、2 つの commit の間の 3 つの script の変更を読む。push する前の dotfiles の clone で試すなら、
`scripts/lint.sh`・`scripts/render-plugin.sh` に `AGENT_SKILLS_DOTFILES_DIR=<clone>` を付ける。

### 依存の版を上げる

`flake.lock` (`nix/` と、flake を持つ skill) は、公開から 7 日以上たった nixpkgs だけを pin する。素の `nix flake update` は
使わず、同じ dotfiles の commit の `flake-lock-age` で上げる。workflow の `lock-age` が repo の中の `flake.lock` を全部見る:

```sh
nix run "github:pollenjp/dotfiles/$(cat scripts/dotfiles-rev)?dir=nix#flake-lock-age" -- update ./nix ./skills/pjp-plantuml
```

`pjp-d3js` の npm のパッケージは、`skills/pjp-d3js/SKILL.md` の「版」に従う。

## License

[MIT](LICENSE)
