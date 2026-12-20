# shellcheck shell=bash
#
# scripts/*.sh が source する共通の関数。
#
# - repo_root: この repo の root (scripts/ の親)
# - reexec_in_devshell <道具>… -- <script の引数>…: 道具のどれかが PATH に無ければ、nix/ の devShell へ path: で 1 回だけ入り直す
# - dotfiles_dir: 決まった commit の dotfiles (公開の pollenjp/dotfiles) の checkout のパスを出す
#
# skill の書き方の契約 (条件ブロック・@SKILL_DIR@・metadata の pjp-targets・frontmatter の決まり) の正は dotfiles にある
# (nix/scripts/agent-render.sh・check-claude-frontmatter.sh・check-skill-dir-refs.sh)。この repo は写しを持たず、
# scripts/dotfiles-rev に書いた commit の dotfiles の script を使う。dotfiles の main が変わっても、ここの render と lint の
# 結果は勝手に変わらない。上げ方は AGENTS.md の「dotfiles の commit を上げる」。

repo_root=$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")/../.." &>/dev/null && pwd -P)

dotfiles_url=https://github.com/pollenjp/dotfiles.git

# 印の行 (行の頭のコメントに <name>.LINT.IfChange( / ThenChange( を書いた行) の POSIX の ERE。英語と日本語の対などを repo の
# lint が見るための印で、配る plugin に残してはいけない行を、除く側と確かめる側が同じ決まりで数えるように、ここ 1 か所に持つ。
# 置き字の <name> で書いた例は当たらない。コメントの開きは cmd/check_ifchange/main.go の CommentStyles と同じ並び。awk の -v で
# 渡しても字が変わらないように、\ を使わず [] で書く
# shellcheck disable=SC2034 # source した script が使う
marker_line_re='^[[:space:]]*(<!--|/[*]|//|--|#|;)[[:space:]]*[A-Za-z0-9_][A-Za-z0-9_.-]*[.]LINT[.](IfChange|ThenChange)[(]'

die() {
  printf '%s\n' "$*" >&2
  exit 1
}

have() {
  command -v "$1" &>/dev/null
}

# reexec_in_devshell <道具>… -- "$@"
#
# 道具のどれかが PATH に無ければ、nix/ の devShell に path: で入り直して script を流し直す (印を付けて 1 回だけ)。
# path: で読むので、写るのは nix/ の flake.nix と flake.lock だけ (repo 全体を /nix/store へ写さない)。
# yq は mikefarah/yq (yq-go) だけを数える (同じ名前の python の yq は書き方が違う)。
reexec_in_devshell() {
  local tool missing=0
  while [[ $# -gt 0 && $1 != -- ]]; do
    tool=$1
    shift
    if [[ ${tool} == yq ]]; then
      if ! have yq || [[ $(yq --version 2>&1) != *mikefarah/yq* ]]; then
        missing=1
      fi
    elif ! have "${tool}"; then
      missing=1
    fi
  done
  [[ ${1:-} == -- ]] && shift
  ((missing)) || return 0
  if [[ -z ${AGENT_SKILLS_REEXEC:-} ]] && have nix; then
    export AGENT_SKILLS_REEXEC=1
    exec nix develop "path:${repo_root}/nix" --command "$0" "$@"
  fi
  die "!! 道具が足りません。nix があれば nix/ の devShell へ自動で入り直します (nix develop path:./nix)。"
}

# dotfiles_rev: scripts/dotfiles-rev に書いた dotfiles の commit (40 桁の SHA) を出す
dotfiles_rev() {
  local rev_file=${repo_root}/scripts/dotfiles-rev rev
  if [[ ! -f ${rev_file} ]]; then
    echo "!! ${rev_file} がありません" >&2
    return 1
  fi
  rev=$(tr -d '[:space:]' <"${rev_file}")
  if [[ ! ${rev} =~ ^[0-9a-f]{40}$ ]]; then
    echo "!! ${rev_file} には dotfiles の commit の 40 桁の SHA を 1 行で書きます (今は '${rev}')" >&2
    return 1
  fi
  printf '%s\n' "${rev}"
}

# dotfiles_dir: 使う dotfiles の checkout のパスを出す。
#
#   - AGENT_SKILLS_DOTFILES_DIR があれば、そのディレクトリをそのまま使う (手元の dotfiles の clone で、上げる前の
#     agent-render.sh などを試すとき)
#   - 無ければ ${XDG_CACHE_HOME:-~/.cache}/agent-skills/dotfiles-<commit> に、その commit の nix/scripts/ だけを取り出す
#     (sparse checkout と blob の遅延取得で 2 MB ほど。一度取り出せば次からは読むだけ)
dotfiles_dir() {
  local rev cache_root dest tmp
  if [[ -n ${AGENT_SKILLS_DOTFILES_DIR:-} ]]; then
    if [[ ! -f ${AGENT_SKILLS_DOTFILES_DIR}/nix/scripts/agent-render.sh ]]; then
      echo "!! AGENT_SKILLS_DOTFILES_DIR (${AGENT_SKILLS_DOTFILES_DIR}) に nix/scripts/agent-render.sh がありません" >&2
      return 1
    fi
    printf '%s\n' "${AGENT_SKILLS_DOTFILES_DIR}"
    return 0
  fi
  rev=$(dotfiles_rev) || return 1
  cache_root=${XDG_CACHE_HOME:-${HOME}/.cache}/agent-skills
  dest=${cache_root}/dotfiles-${rev}
  if [[ -f ${dest}/.agent-skills-complete ]]; then
    printf '%s\n' "${dest}"
    return 0
  fi
  mkdir -p "${cache_root}" || return 1
  tmp=$(mktemp -d "${cache_root}/.dotfiles-${rev}.XXXXXX") || return 1
  echo "==> dotfiles ${rev} の nix/scripts/ を取り出す (${dest})" >&2
  if ! {
    git -C "${tmp}" init -q \
      && git -C "${tmp}" sparse-checkout set --no-cone '/nix/scripts/' \
      && git -C "${tmp}" fetch -q --depth=1 --filter=blob:none "${dotfiles_url}" "${rev}" \
      && git -C "${tmp}" -c advice.detachedHead=false checkout -q FETCH_HEAD
  } </dev/null >&2; then
    rm -rf -- "${tmp}"
    echo "!! dotfiles の commit ${rev} を取り出せませんでした (${dotfiles_url})" >&2
    return 1
  fi
  touch "${tmp}/.agent-skills-complete" || return 1
  # 取り出し終えたものだけを dest へ動かす (途中で落ちた写しを dest に残さない)。ほかの実行が先に置いていれば、そちらを使う
  if [[ -e ${dest} ]]; then
    rm -rf -- "${tmp}"
  elif ! mv -- "${tmp}" "${dest}"; then
    rm -rf -- "${tmp}"
    return 1
  fi
  if [[ ! -f ${dest}/.agent-skills-complete ]]; then
    echo "!! ${dest} に取り出せませんでした (消してから流し直してください)" >&2
    return 1
  fi
  printf '%s\n' "${dest}"
}
