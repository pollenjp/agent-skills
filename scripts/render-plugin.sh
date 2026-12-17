#!/usr/bin/env bash
# shellcheck shell=bash
#
# skills/ の正本から、Claude Code の plugin pjp を render する。出力が dist branch に積む plugin の中身になり、入れた人に
# 届く。手元では plugin を試すときに流す (AGENTS.md の「編集したら」)。
#
#   scripts/render-plugin.sh [--skills <dir>] [--out <dir>]
#
# 出力 (<dir>。既定は repo の dist/。git は追わない):
#
#   .claude-plugin/plugin.json   plugin/plugin.json の写し (version は書かない。dist の commit の SHA で版が決まる)
#   README.md                    plugin/README.md の写し (dist branch を開いた人への案内)。英語と日本語の対を repo の lint が
#                                見るための印の行 (<name>.LINT.IfChange / ThenChange) は除く
#   LICENSE                      repo の LICENSE の写し
#   skills/<名前>/               skills/pjp-<名前>/ を claude 向けにしたもの
#
# 1 つの skill について:
#
#   1. metadata の pjp-targets に claude を含まない skill は出さない
#   2. SKILL.md と references/**/*.md を、dotfiles の agent-render.sh (build-skill) で claude 向けに展開する。条件ブロックを
#      claude の側だけ残し、@host は条件を全部 off (plugin_host)、@private は public の側 (plugin_visibility) で決め、
#      @include は中身を入れる。@SKILL_DIR@ は ${CLAUDE_SKILL_DIR} の字にする (Claude Code が SKILL.md の本文で skill の
#      ディレクトリに置き換える)。references/ の中の md でないファイルは、そのまま写る
#   3. SKILL.md・references/・tests/ のほか (scripts/・assets/・flake.nix・flake.lock・package.json など) を写す。dotfiles の
#      配り方は写さずに正本を指すが、plugin には正本の clone が無い。tests/ は写さない
#   4. frontmatter の name から pjp- を外す (pjp-drawio は /pjp:drawio で呼ばれる)
#   5. SKILL.md と references/**/*.md の中の、plugin に入る skill の名前 pjp-<名前> を pjp:<名前> にする (scripts/lib/skill-refs.awk。
#      パスの一部・plugin に入らない skill の名前は替えない)
#   6. references/ の md に ${CLAUDE_SKILL_DIR} が残れば (Read で読む文書は置き換わらない)、SKILL.md の末尾に、それが
#      この skill のディレクトリを指すことを書いた 1 行を足す
#
# <dir> が在れば、前に render したもの (.claude-plugin/plugin.json がある) か空のときだけ使い、中を消して作り直す。
# 確かめは scripts/check-plugin.sh <dir>。道具は bash・git・awk・find・cp (git は dotfiles を取り出すのに使う)。

set -eu -o pipefail

# shellcheck source=lib/common.sh
source "$(dirname -- "${BASH_SOURCE[0]}")/lib/common.sh"

usage() {
  cat <<'EOS'
skills/ の正本から、Claude Code の plugin pjp を render する。

使い方:
  scripts/render-plugin.sh [--skills <dir>] [--out <dir>]

  --skills <dir>  正本の skills のディレクトリ (既定: repo の skills/)
  --out <dir>     出力先 (既定: repo の dist/)。前に render したもの (.claude-plugin/plugin.json がある) か空のときだけ
                  中を消して作り直す
  -h, --help      これ
EOS
}

orig_args=("$@")
skills_dir=${repo_root}/skills
dist_dir=${repo_root}/dist
while [[ $# -gt 0 ]]; do
  case $1 in
    --skills)
      [[ $# -ge 2 ]] || die "--skills に値がありません"
      skills_dir=$2
      shift 2
      ;;
    --out)
      [[ $# -ge 2 ]] || die "--out に値がありません"
      dist_dir=$2
      shift 2
      ;;
    -h | --help)
      usage
      exit 0
      ;;
    *)
      usage >&2
      die "知らない引数: $1"
      ;;
  esac
done

reexec_in_devshell git -- ${orig_args[@]+"${orig_args[@]}"}

[[ -d ${skills_dir} ]] || die "!! skills のディレクトリがありません: ${skills_dir}"
skills_dir=$(cd -- "${skills_dir}" && pwd -P)

dotfiles=$(dotfiles_dir)
agent_render=${dotfiles}/nix/scripts/agent-render.sh
refs_awk=${repo_root}/scripts/lib/skill-refs.awk

# 条件ブロックの @host と @private を決める値 (build-skill の --host・--visibility)。pjp-render は、渡さずに @host・@private の
# ブロックがあると落ちる。plugin は誰のマシンに入るか分からないので、@host の条件 (onePassword・privateSkills・devTracker) は全部
# off (空の字) にし、その道具や skill を持つと決めた文を出さない。plugin は public な写しなので、@private は public の側を出す。
# 変えると、@host・@private を書いた skill の plugin での文が変わる
plugin_host=''
plugin_visibility=public

# references/ の md に ${CLAUDE_SKILL_DIR} が残る skill の SKILL.md の末尾に足す 1 行。Claude Code は SKILL.md の本文の
# ${CLAUDE_SKILL_DIR} をどこでも置き換える (escape は無い) ので、変数を指す前半は字の並びを崩して書き、後半だけを置き換えさせる
# shellcheck disable=SC2016 # ${CLAUDE_SKILL_DIR} は字のまま書く (Claude Code が置き換える)
refs_note='> references/ の文書の中の変数 CLAUDE_SKILL_DIR (`$` と波括弧 `{}` で囲んだ形) は、この skill のディレクトリ `${CLAUDE_SKILL_DIR}` を指す (references/ の文書は置き換えずに配っている)。'

###############
# 出力先の用意 #
###############

prepare_dist_dir() {
  local real
  if [[ -e ${dist_dir} && ! -d ${dist_dir} ]]; then
    die "!! 出力先がディレクトリではありません: ${dist_dir}"
  fi
  mkdir -p -- "${dist_dir}"
  dist_dir=$(cd -- "${dist_dir}" && pwd -P)
  real=${dist_dir}
  if [[ ${real} == / || ${real} == "${repo_root}" || ${real} == "${skills_dir}" || ${skills_dir} == "${real}"/* ]]; then
    die "!! この場所には出せません: ${real}"
  fi
  if [[ -n $(ls -A -- "${dist_dir}") ]]; then
    if [[ ! -f ${dist_dir}/.claude-plugin/plugin.json ]]; then
      die "!! ${dist_dir} は空でなく、前に render したもの (.claude-plugin/plugin.json がある) でもないので消しません"
    fi
    find "${dist_dir}" -mindepth 1 -maxdepth 1 -exec rm -rf -- {} +
  fi
}

#########################
# frontmatter の name を替える #
#########################

# rename_frontmatter_name <SKILL.md> <今の名前> <新しい名前>: frontmatter の name の行を「name: <新しい名前>」にする。
# frontmatter に name: <今の名前> が無ければ 1 を返す
rename_frontmatter_name() {
  local file=$1 from=$2 to=$3 tmp
  tmp=$(mktemp "${TMPDIR:-/tmp}/render-plugin.XXXXXX") || return 1
  if ! awk -v from="${from}" -v to="${to}" '
    BEGIN { state = 0; renamed = 0; q = "\047" }
    NR == 1 {
      if ($0 ~ /^---[ \t]*$/) state = 1
      print
      next
    }
    state == 1 && /^---[ \t]*$/ { state = 2; print; next }
    state == 1 && !renamed && /^name:/ {
      v = $0
      sub(/^name:[ \t]*/, "", v)
      sub(/[ \t]+$/, "", v)
      if (v ~ /^".*"$/ || v ~ ("^" q ".*" q "$")) v = substr(v, 2, length(v) - 2)
      if (v == from) {
        print "name: " to
        renamed = 1
        next
      }
    }
    { print }
    END { if (!renamed) exit 1 }
  ' "${file}" >"${tmp}"; then
    rm -f -- "${tmp}"
    echo "!! ${file}: frontmatter に name: ${from} がありません" >&2
    return 1
  fi
  # 中身だけを書き戻す (ファイルの mode を mktemp の 600 にしない)
  cat -- "${tmp}" >"${file}" || return 1
  rm -f -- "${tmp}"
}

# replace_refs <file>: 文書の中の、plugin に入る skill の名前 pjp-<名前> を pjp:<名前> にする
replace_refs() {
  local file=$1 tmp
  tmp=$(mktemp "${TMPDIR:-/tmp}/render-plugin.XXXXXX") || return 1
  if ! LC_ALL=C awk -v names="${plugin_names[*]}" -v mode=replace -f "${refs_awk}" "${file}" >"${tmp}"; then
    rm -f -- "${tmp}"
    return 1
  fi
  cat -- "${tmp}" >"${file}" || return 1
  rm -f -- "${tmp}"
}

##############
# 1 つの skill #
##############

# render_skill <正本のディレクトリ> <plugin での名前>
render_skill() {
  local src=$1 short=$2 dest entry base md refs_with_var
  dest=${dist_dir}/skills/${short}

  # shellcheck disable=SC2016 # ${CLAUDE_SKILL_DIR} は字のまま渡す (Claude Code が置き換える)
  bash "${agent_render}" build-skill --agent claude --src "${src}" --dest "${dest}" --skill-dir '${CLAUDE_SKILL_DIR}' \
    --host "${plugin_host}" --visibility "${plugin_visibility}" || return 1

  # SKILL.md・references/ (上で展開した)・tests/ と、手元の生成物 (nix build の result・node_modules・direnv) のほかを写す
  for entry in "${src}"/* "${src}"/.[!.]* "${src}"/..?*; do
    [[ -e ${entry} || -L ${entry} ]] || continue
    base=${entry##*/}
    case ${base} in
      SKILL.md | references | tests | pjp-env.txt | result | result-* | node_modules | .direnv) continue ;;
    esac
    cp -a -- "${entry}" "${dest}/" || return 1
  done

  rename_frontmatter_name "${dest}/SKILL.md" "pjp-${short}" "${short}" || return 1

  replace_refs "${dest}/SKILL.md" || return 1
  if [[ -d ${dest}/references ]]; then
    while IFS= read -r -d '' md; do
      replace_refs "${md}" || return 1
    done < <(find "${dest}/references" -type f -name '*.md' -print0)

    # shellcheck disable=SC2016 # ${CLAUDE_SKILL_DIR} は字のまま探す
    refs_with_var=$(grep -rlF --include='*.md' -- '${CLAUDE_SKILL_DIR}' "${dest}/references" || true)
    if [[ -n ${refs_with_var} ]]; then
      printf '\n%s\n' "${refs_note}" >>"${dest}/SKILL.md" || return 1
    fi
  fi
}

########
# 本体 #
########

prepare_dist_dir

skill_srcs=()
plugin_names=()
for src in "${skills_dir}"/*/; do
  src=${src%/}
  [[ -f ${src}/SKILL.md ]] || continue
  dir_name=${src##*/}
  if [[ ${dir_name} != pjp-* ]]; then
    die "!! skill のディレクトリの名前は pjp- で始めます: ${src}"
  fi
  targets=$(bash "${agent_render}" targets "${src}/SKILL.md")
  if [[ " ${targets} " != *" claude "* ]]; then
    echo "--  ${dir_name}: pjp-targets が '${targets}' で claude を含まないので出さない"
    continue
  fi
  skill_srcs+=("${src}")
  plugin_names+=("${dir_name#pjp-}")
done

((${#skill_srcs[@]} > 0)) || die "!! plugin に入る skill がありません (${skills_dir})"

mkdir -p -- "${dist_dir}/.claude-plugin" "${dist_dir}/skills"
cp -- "${repo_root}/plugin/plugin.json" "${dist_dir}/.claude-plugin/plugin.json"
# 印の行は repo の中の決まりなので、配る README には残さない (check-plugin.sh が、plugin に印の行が無いことを見る)
awk -v re="${marker_line_re}" '$0 !~ re' "${repo_root}/plugin/README.md" >"${dist_dir}/README.md"
cp -- "${repo_root}/LICENSE" "${dist_dir}/LICENSE"

for i in "${!skill_srcs[@]}"; do
  render_skill "${skill_srcs[i]}" "${plugin_names[i]}" || die "!! ${skill_srcs[i]} を render できませんでした"
  echo "ok  ${skill_srcs[i]##*/} -> skills/${plugin_names[i]}"
done

echo "${#skill_srcs[@]} 個の skill を ${dist_dir} に render した (dotfiles $(basename -- "${dotfiles}"))"
