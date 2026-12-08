# agent-skills

日本語版は [README.ja.md](README.ja.md) にあります。

pollenjp's agent skills (`pjp-*`) for Claude Code, Antigravity and Codex CLI. Install them in Claude Code as the plugin
`pjp`, or with [pollenjp/dotfiles](https://github.com/pollenjp/dotfiles). The skills are written in Japanese.

The skills that are not public live in the private counterpart of this repository, `pollenjp/agent-skills-private`.

## Skills

| Skill (in the plugin) | When it is used |
| --- | --- |
| `/pjp:d3js` | Draw charts and custom visualizations with D3.js / Observable Plot, and export them to SVG / PNG (needs Nix) |
| `/pjp:drawio` | Draw diagrams with draw.io, and export them to SVG / PNG without a display (needs Nix) |
| `/pjp:plantuml` | Draw diagrams with PlantUML, and export them to SVG / PNG (needs Nix) |
| `/pjp:nix-flake` | Provide the tools a repository or a script needs with a Nix flake, and update `flake.lock` with a minimum release age |
| `/pjp:dep-release-age` | Use only package versions published at least 7 days ago when adding or updating dependencies |
| `/pjp:gh-repo-create` | Turn on two pull request settings right after creating a GitHub repository |
| `/pjp:gh-pr-create` | Assign yourself to the pull requests you create with `gh` |
| `/pjp:repo-multi-agent` | Prepare a repository for Claude Code, Antigravity and Codex CLI (AGENTS.md, skills, rules, hooks) |

Claude also loads a skill by itself when the task matches its description, so you rarely type these names.

## Install as a Claude Code plugin

In Claude Code:

```text
/plugin marketplace add pollenjp/agent-skills
/plugin install pjp@pollenjp-agent-skills
```

Or from a shell:

```sh
claude plugin marketplace add pollenjp/agent-skills
claude plugin install pjp@pollenjp-agent-skills
```

Then run `/reload-plugins` in a running session, or start a new one. On Claude Code 2.1.275 or later,
`/plugin install pjp --marketplace pollenjp/agent-skills` does both steps at once.

- **Updates**: the plugin follows the `dist` branch, so every change on `main` reaches you as a new version.
  Marketplaces you add yourself do not update automatically by default. Run `claude plugin update pjp@pollenjp-agent-skills`,
  or turn on auto-update for `pollenjp-agent-skills` in `/plugin` → Marketplaces
- **Nix**: the export scripts of `d3js`, `drawio` and `plantuml` need [Nix](https://nixos.org/) with flakes
  (for example the [Determinate Nix installer](https://github.com/DeterminateSystems/nix-installer)). Each script enters the
  skill's own devShell by itself, and nothing is installed system-wide. The first run downloads the tools
- **With dotfiles**: on a machine where pollenjp/dotfiles installs these skills, do not install the plugin as well
  (each skill would appear twice, as `pjp-drawio` and `/pjp:drawio`)
- **Uninstall**: `claude plugin uninstall pjp@pollenjp-agent-skills`, then
  `claude plugin marketplace remove pollenjp-agent-skills`

## Install with dotfiles

[pollenjp/dotfiles](https://github.com/pollenjp/dotfiles) clones this repository and renders the same skills for Claude
Code, Antigravity and Codex CLI. It keeps the `pjp-` names and its own per-machine settings (which agents get a skill, and
packs that list some skills by name only). See the [dotfiles README](https://github.com/pollenjp/dotfiles#readme).

## How it is built

```mermaid
flowchart LR
  src["main: skills/pjp-*/<br>(the source)"]
  dist["dist branch<br>plugin pjp"]
  cc["Claude Code<br>/pjp:*"]
  dot["pollenjp/dotfiles"]
  agents["Claude Code / Antigravity / Codex CLI<br>pjp-*"]
  src -- "CI: scripts/render-plugin.sh" --> dist
  dist -- "/plugin install" --> cc
  src -- "clone and render per agent" --> dot
  dot --> agents
```

- `main` holds only the source of each skill in `skills/pjp-<name>/`. A skill may contain blocks for one agent
  (`<!-- @agent: claude -->`), the placeholder `@SKILL_DIR@` for its own directory, and `metadata` read only by dotfiles
  (`pjp-targets`, `pjp-pack`). [skills/README.md](skills/README.md) describes the format
- On every push to `main`, CI (`.github/workflows/dist.yml`) renders the plugin and adds a commit to the `dist` branch.
  The render keeps the Claude Code side of the blocks, writes `@SKILL_DIR@` as `${CLAUDE_SKILL_DIR}`, drops the `pjp-` prefix
  from the skill names (`/pjp:drawio`), turns references between the plugin's skills into `pjp:<name>`, and copies the
  scripts, assets and flake files. It leaves out the tests
- The plugin has no `version` in `plugin.json`, so its version is the commit of `dist`
- `.claude-plugin/marketplace.json` on `main` lists the plugin `pjp` with the source
  `{"source": "github", "repo": "pollenjp/agent-skills", "ref": "dist"}`

## Development

```sh
scripts/lint.sh              # frontmatter, names, links to files, shfmt, shellcheck, nixfmt, the rendered plugin
scripts/test.sh              # tests of the scripts in scripts/ and of the drawio export script
scripts/test.sh --d3js       # also the d3js export tests (slow on the first run)
scripts/render-plugin.sh     # render the plugin into dist/ (not tracked)
claude --plugin-dir ./dist   # try the rendered plugin in one session
```

The scripts enter the devShell in `nix/` by themselves when a tool is missing (`nix develop path:./nix` to enter it by
hand). [AGENTS.md](AGENTS.md) has the rules for editing, and [skills/README.md](skills/README.md) the format of a skill.

### Bump the dotfiles commit

The format of a skill is defined in pollenjp/dotfiles (`nix/scripts/agent-render.sh`, `check-claude-frontmatter.sh` and
`check-skill-dir-refs.sh`). This repository has no copy: the render and the lint run those scripts from the commit
written in `scripts/dotfiles-rev`, so a change on the dotfiles `main` does not change the plugin by itself. To follow
dotfiles:

```sh
git ls-remote https://github.com/pollenjp/dotfiles.git refs/heads/main | cut -f1 >scripts/dotfiles-rev
scripts/lint.sh && scripts/test.sh
```

Read the changes of the three scripts between the two commits before you open the pull request. To try a dotfiles
clone before it is pushed, set `AGENT_SKILLS_DOTFILES_DIR=<clone>` for `scripts/lint.sh` or `scripts/render-plugin.sh`.

### Bump the pinned dependencies

`flake.lock` files (`nix/` and the skills that have a flake) pin only nixpkgs revisions published at least 7 days ago.
Do not run a plain `nix flake update`. Use `flake-lock-age` from the same dotfiles commit; the `lock-age` workflow checks
every `flake.lock` in the repository:

```sh
nix run "github:pollenjp/dotfiles/$(cat scripts/dotfiles-rev)?dir=nix#flake-lock-age" -- update ./nix ./skills/pjp-plantuml
```

The npm packages of `pjp-d3js` follow the section 「版」 of `skills/pjp-d3js/SKILL.md`.

## License

[MIT](LICENSE)
