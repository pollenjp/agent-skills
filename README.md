# agent-skills

日本語版は [README.ja.md](README.ja.md) にあります。

<!-- pjp-agent-skills-ref-review.LINT.IfChange(intro) -->

pollenjp's agent skills (`pjp-*`) for Claude Code, Antigravity and Codex CLI. Install them in Claude Code as the plugin
`pjp`, or with [pollenjp/dotfiles](https://github.com/pollenjp/dotfiles). The skills are written in Japanese.

<!-- pjp-agent-skills-ref-review.LINT.ThenChange(README.ja.md:intro) -->
<!-- pjp-agent-skills-ref-review.LINT.IfChange(skills) -->

## Skills

| Skill (in the plugin) | When it is used |
| --- | --- |
| `/pjp:d3js` | Draw charts and custom visualizations with D3.js / Observable Plot, and export them to SVG / PNG (needs Nix) |
| `/pjp:drawio` | Draw diagrams with draw.io, and export them to SVG / PNG without a display (needs Nix) |
| `/pjp:plantuml` | Draw diagrams with PlantUML, and export them to SVG / PNG (needs Nix) |
| `/pjp:diagram-diff-anim` | Turn a change to a PlantUML, Graphviz (DOT) or draw.io diagram into a before-after animation (a GIF and an HTML page with a seek bar), and check it side by side with the plain export (needs Nix) |
| `/pjp:diagram-motion` | Add motion to HTML diagrams (dots flowing along lines, flashing what changed, switching options with tabs and autoplay, details in a popup) from templates, and make animated SVGs for READMEs |
| `/pjp:diagram-pjpd` | Write an architecture diagram as JSON for you to rearrange with the mouse in the editor pJPD (pollenJP Diagram), then plan the next design from the changes you paste back or the messages you send from the window of its desktop app. On Windows, the diagram opens in the app. Where the app cannot open it, you get the JSON file and a command that opens it in your browser. It also draws cloud accounts and networks as nested boundaries and IAM permissions and policies, can embed the official cloud icons downloaded from the vendors' pages, and exports SVG / PNG, with before and after images that line up |
| `/pjp:cc-page` | Write long answers, comparisons and findings as pages of the local web viewer cc-pages, leaving a short summary and the link in the terminal (needs `cc-pages`) |
| `/pjp:cc-pages-tracker` | Track conversation status, decisions, investigation notes, design memos and related links (PRs, issues, sessions) in `cc-pages` when no external task tracker is configured (needs `cc-pages`) |
| `/pjp:dep-tools` | Provide the tools a repository or a script needs: runtimes and CLIs with mise (exact versions in `mise.toml`, `mise.lock`), and only what mise cannot provide (Chromium, fonts) with a minimal Nix flake whose `flake.lock` is updated with a minimum release age. Includes a CI example and when to move runtimes out of an existing flake |
| `/pjp:dep-release-age` | Use only package versions published at least 7 days ago when adding or updating dependencies |
| `/pjp:gh-repo-create` | Turn on two pull request settings and require GitHub Actions to be pinned to a full-length commit SHA right after creating a GitHub repository |
| `/pjp:gh-pr-create` | Assign the default user (`PJP_PR_ASSIGNEE`, or yourself via `@me` when unset) to the pull requests you create with `gh` |
| `/pjp:merge-pr` | Type it to have a GitHub pull request or a GitLab merge request merged, after checking CI, conflicts and required reviews. In a repository that makes releases, you can also say whether to release; if you do not, it asks once after the merge. Replies stay in the language of the conversation (only runs when you type it) |
| `/pjp:release` | Ask whether to merge a pull request and whether to release it in one question, then make the release after the merge (version, changelog, tag, GitHub Release) the way the repository does it, checking the commit to tag, tag protection, the release workflow's permissions and secrets and the dependencies' release age before publishing, and the assets and their SHA-256 after |
| `/pjp:repo-multi-agent` | Prepare a repository for Claude Code, Antigravity and Codex CLI (AGENTS.md, skills, rules, hooks) |
| `/pjp:ref-review-builder` | Add a review skill to a repository that checks callers and string-coupled code before a pull request (AGENTS.md rules, a hook before `gh pr create`, an optional `LINT.IfChange`-style check) |

Claude also loads a skill by itself when the task matches its description, so you rarely type these names. `merge-pr` is the
exception: it runs only when you type `/pjp:merge-pr` (optionally followed by the pull request's URL or number, and whether
to release).

<!-- pjp-agent-skills-ref-review.LINT.ThenChange(README.ja.md:skills) -->
<!-- pjp-agent-skills-ref-review.LINT.IfChange(install) -->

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

- **Update**: every change to the skills reaches you as a new version of the plugin. Marketplaces you add yourself do not
  update automatically by default. Run `claude plugin update pjp@pollenjp-agent-skills`, or turn on auto-update for
  `pollenjp-agent-skills` in `/plugin` → Marketplaces
- **Uninstall**: `claude plugin uninstall pjp@pollenjp-agent-skills`, then
  `claude plugin marketplace remove pollenjp-agent-skills`
- **With dotfiles**: on a machine where pollenjp/dotfiles installs these skills, do not install the plugin as well
  (each skill would appear twice, as `pjp-drawio` and `/pjp:drawio`)

<!-- pjp-agent-skills-ref-review.LINT.ThenChange(README.ja.md:install) -->
<!-- pjp-agent-skills-ref-review.LINT.IfChange(requirements) -->

## Requirements

- **Nix** for `d3js`, `drawio`, `plantuml` and `diagram-diff-anim`: their scripts need [Nix](https://nixos.org/) with flakes
  (for example the [Determinate Nix installer](https://github.com/DeterminateSystems/nix-installer)). Each script enters the
  skill's own devShell by itself, so nothing is installed system-wide. The first run downloads the tools (PlantUML, draw.io,
  Graphviz, Node.js, ffmpeg and fonts)
- **cc-pages** for `cc-page` and `cc-pages-tracker`: the [`cc-pages`](https://github.com/pollenjp/cc-pages) command on
  `PATH`, and its server (`cc-pages serve`) to read the pages. Without the command (or when `CC_PAGES_DISABLE` is set), the
  skills stay inactive and the agent works normally in the terminal. The cc-pages repository has its own plugin with a
  `cc-page` skill for the same job: install only one of them
- **A headless Chrome or Chromium** (and Node.js 22 or later for its check script) for `diagram-motion` to check the pages
  it makes, if you have them. The templates themselves need nothing
- **A web browser** and **Go** (1.24 or later, standard library only) for `diagram-pjpd`: the agent hands you the
  diagram's JSON file and a command to run, the bundled `open` tool (`go -C <skill>/scripts tool open`, on Linux, macOS,
  WSL and Windows). It opens the public editor [pJPD](https://github.com/pollenjp/pjpd) (GitHub Pages) in your browser
  with the diagram loaded. The agent runs it itself only when you ask it to, or to show you one step of the diagram. The
  fallback `recover_from_chrome` tool runs the same way. SVG / PNG exports, which the agent also uses to check a diagram
  before handing it to you, and offline single-file HTML builds use the Go tools (`go tool export`, `go tool build`) in a
  clone of pJPD. The exports need Chrome, Chromium or Edge
- **The pJPD desktop app** (0.3.0 or later, from its [releases](https://github.com/pollenjp/pjpd/releases)) for
  `diagram-pjpd` on Windows, if you have it: the agent opens the diagram in the app with the bundled `launch` tool,
  instead of handing you the command. When Claude Code, Antigravity or Codex CLI runs in a terminal of
  [herdr](https://herdr.dev) or [Orca](https://orca.dev), the app's **Send to agent** box types your message into that
  terminal. Elsewhere the box copies the message for you to paste
- **GitHub CLI** (`gh`) for `gh-repo-create`, `gh-pr-create`, `merge-pr` and `release`
- **GitLab CLI** (`glab`) for `merge-pr` on GitLab merge requests
- **Go** (1.24 or later, standard library only) and **git** for `ref-review-builder`: the hook and the check it adds to a
  repository run with them. On a host where `go` does not run, the hook lets every command through silently
- The other skills need no extra tools

<!-- pjp-agent-skills-ref-review.LINT.ThenChange(README.ja.md:requirements) -->
<!-- pjp-agent-skills-ref-review.LINT.IfChange(dotfiles) -->

## Install with dotfiles

[pollenjp/dotfiles](https://github.com/pollenjp/dotfiles) clones this repository and installs the same skills for Claude
Code, Antigravity and Codex CLI, with the `pjp-` names (`pjp-drawio`) and its own per-machine settings. See the
[dotfiles README](https://github.com/pollenjp/dotfiles#readme).

<!-- pjp-agent-skills-ref-review.LINT.ThenChange(README.ja.md:dotfiles) -->

## License

[MIT](LICENSE)
