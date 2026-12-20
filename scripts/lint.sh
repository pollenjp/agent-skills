#!/usr/bin/env bash
# shellcheck shell=bash
#
# この repo の lint。CI (.github/workflows/lint.yml) と同じものを手元で流す。
#
#   scripts/lint.sh
#
# 見るもの:
#
#   1. skill の frontmatter・名前 (pjp- で始まる)・metadata (pjp-pack・pjp-targets)・条件ブロックの構文
#      dotfiles の nix/scripts/check-claude-frontmatter.sh を、scripts/dotfiles-rev の commit で流す (決まりの正は dotfiles。
#      写しを持たない)。あの script は <nix>/files/claude/skills/ と <nix> の親の .claude/skills/ を見るので、一時ディレクトリに
#      その形を作り、skills/ と repo の .claude/skills/ (この repo の会話だけが読む skill) を指す
#   2. skill の文書が、配り先に写さないディレクトリ (scripts/・assets/ など) を相対パスで指していないか
#      dotfiles の nix/scripts/check-skill-dir-refs.sh を skills/ に流す
#   3. *.sh の shfmt (.editorconfig の節に従う。flag は渡さない) と shellcheck、*.nix の nixfmt、
#      各独立 Go モジュール (go.mod) の gofmt・go vet・golangci-lint (v2)・govulncheck・Windows クロスビルド (CGO_ENABLED=0)
#   4. .claude-plugin/marketplace.json と plugin/plugin.json の中身と、plugin/plugin.json の欄が marketplace.json の
#      plugins[0] にも同じ値で書いてあること (plugin の説明を 2 か所に持つ)
#   5. plugin を一時ディレクトリへ render して scripts/check-plugin.sh で確かめる
#   6. README.md と README.ja.md が、plugin に入る skill を全部 (/pjp:<名前>) 載せ、plugin に無い /pjp:<名前> を載せていない
#   7. docs/ を置いていない (この repo の文書は入れる人・使う人向けだけ。spec・ADR・実装計画などの作り手の文書は
#      private な repo の docs/ に置く。AGENTS.md の「この repo に置く文書」)
#   8. claude (Claude Code) が PATH にあれば、claude plugin validate --strict で marketplace.json も確かめる
#   9. repo の review の skill (.claude/skills/pjp-agent-skills-ref-review/)
#      - scripts/ の go.mod・cmd/pr_gate/main.go・cmd/check_ifchange/main.go が、雛形
#        (skills/pjp-ref-review-builder/assets/review-skill/scripts/) と同じ字 (雛形を直したら写し直す)
#      - .claude/settings.json (Claude Code)・.agents/hooks.json (Antigravity)・.codex/hooks.json (Codex CLI) の hook の matcher が
#        コマンドのツールに当たり、gh pr create を止め、REF_REVIEW_SKIP='…' を付けたものを通す (pr_gate check-hook)
#      - .agents/skills.json の entries に .claude/skills がある (Antigravity が repo の skill を読む)
#      - AGENTS.md が 24,000 bytes 以下 (Antigravity はそこまでしか読まず、超えた分を黙って切る。どこを探すかの表を置いている)
#      - 印 (<name>.LINT.IfChange / ThenChange) の書き方 (check_ifchange)。環境変数 AGENT_SKILLS_IFCHANGE_BASE に ref が
#        あれば (CI の PR では origin/<base の branch>。手元では AGENT_SKILLS_IFCHANGE_BASE=origin/main で流す)、
#        そこからの片方だけの変更も見る (check_ifchange --base)。PR の CI (GITHUB_EVENT_NAME が pull_request) でそれが空なら落とす
#
# 1 つ落ちても残りを流し、最後にまとめて exit 1。道具が PATH に無ければ nix/ の devShell と mise.toml に入り直す。

set -eu -o pipefail

# shellcheck source=lib/common.sh
source "$(dirname -- "${BASH_SOURCE[0]}")/lib/common.sh"

if [[ ${1:-} == -h || ${1:-} == --help ]]; then
  sed -n '2,/^$/s/^# \{0,1\}//p' "$0"
  exit 0
fi

reexec_in_devshell shfmt shellcheck nixfmt yq jq git -- "$@"

if [[ -z ${AGENT_SKILLS_LINT_MISE_REEXEC:-} ]] && have mise; then
  export AGENT_SKILLS_LINT_MISE_REEXEC=1
  exec mise exec -C "${repo_root}" -- "$0" "$@"
fi
if ! have go || ! have golangci-lint || ! have govulncheck; then
  reexec_in_devshell mise -- "$@"
  if [[ -z ${AGENT_SKILLS_LINT_MISE_REEXEC:-} ]] && have mise; then
    export AGENT_SKILLS_LINT_MISE_REEXEC=1
    exec mise exec -C "${repo_root}" -- "$0" "$@"
  fi
  die "!! Go 静的解析ツール (go・golangci-lint・govulncheck) が見つかりません (mise install を流してください)。"
fi

cd -- "${repo_root}"

rc=0
fail() {
  rc=1
  printf '!! %s\n' "$*" >&2
}
step() {
  printf '==> %s\n' "$*"
}

dotfiles=$(dotfiles_dir)

work=$(mktemp -d "${TMPDIR:-/tmp}/agent-skills-lint.XXXXXX")
trap 'rm -rf -- "${work}"' EXIT

# git が追う (追っていない新しいファイルも。.gitignore で外したものは除く) ファイルを、パターンで並べる
tracked() {
  git ls-files -z --cached --others --exclude-standard -- "$@" | sort -z
}

######################
# 1. frontmatter など #
######################

step "skill の frontmatter・名前・metadata・条件ブロック (dotfiles の check-claude-frontmatter.sh)"
mkdir -p "${work}/layout/nix/files/claude"
ln -s "${repo_root}/skills" "${work}/layout/nix/files/claude/skills"
if [[ -d ${repo_root}/.claude/skills ]]; then
  mkdir -p "${work}/layout/.claude"
  ln -s "${repo_root}/.claude/skills" "${work}/layout/.claude/skills"
fi
if ! fm_log=$(bash "${dotfiles}/nix/scripts/check-claude-frontmatter.sh" "${work}/layout/nix" 2>&1); then
  fail "skill の frontmatter に直すところがあります"
fi
# dotfiles の置き場所の名前を、この repo の名前に読み替えて出す
printf '%s\n' "${fm_log//nix\/files\/claude\/skills\//skills/}"

###############################
# 2. 写さないディレクトリへの参照 #
###############################

step "skill の文書の、写さないディレクトリへの参照 (dotfiles の check-skill-dir-refs.sh)"
if ! refs_log=$(bash "${dotfiles}/nix/scripts/check-skill-dir-refs.sh" "${repo_root}/skills" 2>&1); then
  fail "skill の文書に、写さないディレクトリを相対パスで指す所があります"
fi
printf '%s\n' "${refs_log//"${repo_root}/"/}"

############################################
# 3. shfmt・shellcheck・nixfmt・Go 静的解析 #
############################################

mapfile -d '' -t sh_files < <(tracked '*.sh')
step "shfmt・shellcheck (${#sh_files[@]} 本)"
if ((${#sh_files[@]} > 0)); then
  shfmt -d "${sh_files[@]}" || fail "shfmt の差分があります (shfmt -w で直す)"
  shellcheck -x "${sh_files[@]}" || fail "shellcheck の指摘があります"
fi

mapfile -d '' -t nix_files < <(tracked '*.nix')
step "nixfmt (${#nix_files[@]} 本)"
if ((${#nix_files[@]} > 0)); then
  nixfmt --check "${nix_files[@]}" || fail "nixfmt の差分があります (nixfmt で直す)"
fi

mapfile -d '' -t go_files < <(tracked '*.go')
step "gofmt (${#go_files[@]} 本)"
if ((${#go_files[@]} > 0)); then
  unformatted=$(gofmt -l "${go_files[@]}")
  if [[ -n ${unformatted} ]]; then
    printf '%s\n' "${unformatted}" >&2
    fail "gofmt の差分があります (gofmt -w で直す)"
  fi
fi

mapfile -d '' -t gomod_files < <(tracked 'go.mod' '**/go.mod')
step "Go 静的解析・脆弱性検査・Windows クロスビルド (${#gomod_files[@]} モジュール)"
for gomod in ${gomod_files[@]+"${gomod_files[@]}"}; do
  mod_dir=$(dirname -- "${gomod}")
  printf '  -- %s\n' "${mod_dir}"
  CGO_ENABLED=0 go -C "${mod_dir}" vet ./... || fail "${mod_dir}: go vet の指摘があります"
  (cd -- "${mod_dir}" && golangci-lint run --config "${repo_root}/.golangci.yml") || fail "${mod_dir}: golangci-lint の指摘があります"
  (cd -- "${mod_dir}" && govulncheck ./...) || fail "${mod_dir}: govulncheck の指摘があります"
  GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go -C "${mod_dir}" build ./... || fail "${mod_dir}: Windows クロスビルド (CGO_ENABLED=0) が通りません"
done

##########################
# 4. marketplace と plugin.json #
##########################

step "marketplace.json と plugin/plugin.json"
marketplace=.claude-plugin/marketplace.json
# shellcheck disable=SC2016 # jq の式
if ! jq -e '
  .name == "pollenjp-agent-skills"
  and (.owner.name | type) == "string"
  and (.plugins | length) == 1
  and .plugins[0].name == "pjp"
  and .plugins[0].source == {"source": "github", "repo": "pollenjp/agent-skills", "ref": "dist"}
  and (.plugins[0] | has("version") | not)
' "${marketplace}" >/dev/null; then
  fail "${marketplace}: name が pollenjp-agent-skills で、plugin pjp の source が {source: github, repo: pollenjp/agent-skills, ref: dist} の 1 つだけで、version を書かない形にします"
fi
if ! jq -e '.name == "pjp" and (has("version") | not)' plugin/plugin.json >/dev/null; then
  fail "plugin/plugin.json: name を pjp にし、version を書かない (dist の commit の SHA で版が決まる)"
fi
# plugin の説明は、marketplace の一覧に出るもの (marketplace.json) と、入れた plugin が持つもの (plugin.json) の 2 か所に書く。
# plugin.json の欄は全部、marketplace.json の plugins[0] にも同じ値で書く (marketplace にだけある欄 (source など) はよい)
# shellcheck disable=SC2016 # jq の式
if ! plugin_diff=$(jq -r --slurpfile p plugin/plugin.json \
  '.plugins[0] as $m | $p[0] | to_entries[] | select(.value != $m[.key]) | .key' "${marketplace}"); then
  fail "${marketplace} と plugin/plugin.json を読めません"
elif [[ -n ${plugin_diff} ]]; then
  fail "plugin/plugin.json と ${marketplace} の plugins[0] で値が違う欄があります: ${plugin_diff//$'\n'/ } (同じ値にそろえる)"
fi

##########################
# 5. render して確かめる #
##########################

step "plugin を render して確かめる (scripts/render-plugin.sh・check-plugin.sh)"
if ! render_log=$(bash scripts/render-plugin.sh --out "${work}/dist" 2>&1); then
  printf '%s\n' "${render_log}" >&2
  fail "plugin を render できません"
elif ! bash scripts/check-plugin.sh "${work}/dist" --src skills; then
  fail "render した plugin に直すところがあります"
fi

##############################
# 6. README の skill の一覧 #
##############################

step "README.md・README.ja.md の skill の一覧"
if [[ -d ${work}/dist/skills ]]; then
  for d in "${work}"/dist/skills/*/; do
    d=${d%/}
    for readme in README.md README.ja.md; do
      if ! grep -qF -- "/pjp:${d##*/}" "${readme}"; then
        fail "${readme} に /pjp:${d##*/} がありません (plugin に入る skill を全部載せる)"
      fi
    done
  done
  # 逆向き: README の /pjp:<名前> は、plugin に入る skill を指す (消した・名前を変えた skill の行を残さない)
  for readme in README.md README.ja.md; do
    mapfile -t listed < <(grep -oE -- '/pjp:[a-z0-9-]+' "${readme}" | sort -u)
    for ref in ${listed[@]+"${listed[@]}"}; do
      if [[ ! -d ${work}/dist/skills/${ref#/pjp:} ]]; then
        fail "${readme} の ${ref} は、plugin に入る skill にありません (消した・名前を変えた skill の行を直す)"
      fi
    done
  done
fi

#####################
# 7. docs/ を置かない #
#####################

# push した時点で公開されるので、止める役は AGENTS.md で、ここは抜けたものを main に入れないための網
step "docs/ を置かない (作り手の文書は private な repo の docs/)"
mapfile -d '' -t doc_files < <(tracked 'docs/*')
if ((${#doc_files[@]} > 0)); then
  printf '   %s\n' "${doc_files[@]}" >&2
  fail "docs/ は置かない。spec・ADR・実装計画などの作り手の文書は private な repo の docs/ に、repo を直す人の手順は AGENTS.md と CONTRIBUTING.md に書く (AGENTS.md の「この repo に置く文書」)"
fi

######################################
# 8. Claude Code の marketplace の検査 #
######################################

if have claude; then
  step "claude plugin validate --strict ${marketplace}"
  claude plugin validate --strict "${marketplace}" </dev/null || fail "claude plugin validate が ${marketplace} を通しません"
else
  step "claude (Claude Code) が無いので claude plugin validate は飛ばす"
fi

##############################
# 9. repo の review の skill #
##############################

review_skill=.claude/skills/pjp-agent-skills-ref-review
review_template=skills/pjp-ref-review-builder/assets/review-skill
step "review の skill (${review_skill}): 雛形と同じ script・hook の登録・印"
for f in go.mod cmd/pr_gate/main.go cmd/check_ifchange/main.go; do
  if ! cmp -s -- "${review_template}/scripts/${f}" "${review_skill}/scripts/${f}"; then
    fail "${review_skill}/scripts/${f} が、雛形 ${review_template}/scripts/${f} と同じ字ではありません (雛形を直したら写し直す)"
  fi
done
for hook_settings in claude:.claude/settings.json agy:.agents/hooks.json codex:.codex/hooks.json; do
  agent=${hook_settings%%:*}
  settings=${hook_settings#*:}
  if ! CGO_ENABLED=0 go -C "${review_skill}/scripts" tool pr_gate check-hook --agent "${agent}" --settings "${settings}"; then
    fail "${settings} の hook が狙いどおりに動きません (mise exec -- go -C ${review_skill}/scripts tool pr_gate hook-config --agent ${agent} --write ${settings} で書き直す)"
  fi
done
if ! jq -e '[.entries[]?.path] | index(".claude/skills")' .agents/skills.json >/dev/null; then
  fail ".agents/skills.json の entries に .claude/skills がありません (Antigravity は .claude/skills/ を探さず、repo の skill を読めない)"
fi
agents_md_bytes=$(wc -c <AGENTS.md)
if ((agents_md_bytes > 24000)); then
  fail "AGENTS.md が ${agents_md_bytes} bytes です。Antigravity は 24,000 bytes までしか読まない (どこを探すかの表を ${review_skill}/references/ へ移し、AGENTS.md からはパスで指すなど)"
fi
ifchange_args=()
if [[ -n ${AGENT_SKILLS_IFCHANGE_BASE:-} ]]; then
  ifchange_args=(--base "${AGENT_SKILLS_IFCHANGE_BASE}")
elif [[ ${GITHUB_EVENT_NAME:-} == pull_request ]]; then
  # 渡し損ねる (lint.yml の env の名前を変えた・消した) と、片方だけの変更を見ずに黙って通るので、PR の CI では落とす
  fail "PR の CI なのに AGENT_SKILLS_IFCHANGE_BASE が空です (.github/workflows/lint.yml の env で、比べる起点 origin/<base の branch> を渡す)"
fi
if ! CGO_ENABLED=0 go -C "${review_skill}/scripts" tool check_ifchange ${ifchange_args[@]+"${ifchange_args[@]}"}; then
  fail "印 (<name>.LINT.IfChange / ThenChange) に直すところがあります (AGENTS.md の「コメント」)"
fi

if ((rc != 0)); then
  echo "!! lint に直すところがあります (上の !! の行)" >&2
  exit 1
fi
echo "lint: どれも通る"
