#!/usr/bin/env bash
# shellcheck shell=bash
#
# render した plugin (scripts/render-plugin.sh の出力) を確かめる。dist branch に積む前の最後の確かめで、通らない出力は積まない。
#
#   scripts/check-plugin.sh <dir> [--src <skills のディレクトリ>]
#
# 見るもの:
#
#   - .claude-plugin/plugin.json が JSON として読め、name が pjp で、version を書いていない (書くと commit を積んでも
#     入れた人に更新が届かない)。LICENSE と README.md がある
#   - skills/<名前>/ の名前が小文字ケバブケースで、pjp- で始まらない。SKILL.md の frontmatter が閉じていて、中に --- が無く、
#     YAML として読め、name が <名前> と同じで、description が空でない。frontmatter に ${CLAUDE_SKILL_DIR} が無い (Claude Code
#     が置き換えるのは本文だけ)
#   - SKILL.md と references/**/*.md に @SKILL_DIR@・条件ブロックと @include の行 (<!-- @agent: … -->・<!-- @host: … -->・
#     <!-- @private -->・<!-- @include: … --> など)・plugin に入る skill の pjp-<名前> (scripts/lib/skill-refs.awk の決まりで、
#     パスの一部は数えない) が残っていない
#   - SKILL.md と references/**/*.md の ${CLAUDE_SKILL_DIR}/<パス> の先が、plugin の中に在る (tests/ は写さないので、
#     そこを指すと落ちる)
#   - references/ の md に ${CLAUDE_SKILL_DIR} が残る skill の SKILL.md に、読み替えの 1 行がある
#   - tests/ を写していない。--src を渡せば、正本で実行できるファイルが plugin でも実行できる
#   - どのファイルにも印の行 (行の頭のコメントの <name>.LINT.IfChange / ThenChange。scripts/lib/common.sh の marker_line_re)
#     が残っていない (印は repo の中の決まりで、配る文書と雛形には置かない。README.md の印は render が除く)
#   - claude (Claude Code) が PATH にあれば claude plugin validate --strict も通る (AGENT_SKILLS_NO_CLAUDE_VALIDATE=1 で飛ばす)
#
# 直すところがあれば「<ファイル>: <わけ>」を全部出して exit 1。<dir> が無い・知らない引数は exit 2。
# 道具は bash・jq・yq (mikefarah/yq)・awk・grep。無ければ nix/ の devShell に入り直す。

set -eu -o pipefail

# shellcheck source=lib/common.sh
source "$(dirname -- "${BASH_SOURCE[0]}")/lib/common.sh"

usage() {
  cat <<'EOS'
render した plugin を確かめる。

使い方:
  scripts/check-plugin.sh <dir> [--src <skills のディレクトリ>]

  --src <dir>  正本の skills のディレクトリ。渡せば、正本で実行できるファイルが plugin でも実行できるかを見る
  -h, --help   これ
EOS
}

orig_args=("$@")
dist_dir=
src_dir=
while [[ $# -gt 0 ]]; do
  case $1 in
    --src)
      [[ $# -ge 2 ]] || {
        usage >&2
        exit 2
      }
      src_dir=$2
      shift 2
      ;;
    -h | --help)
      usage
      exit 0
      ;;
    -*)
      usage >&2
      echo "知らない引数: $1" >&2
      exit 2
      ;;
    *)
      if [[ -n ${dist_dir} ]]; then
        usage >&2
        exit 2
      fi
      dist_dir=$1
      shift
      ;;
  esac
done
if [[ -z ${dist_dir} || ! -d ${dist_dir} ]]; then
  usage >&2
  echo "plugin のディレクトリがありません: ${dist_dir}" >&2
  exit 2
fi

reexec_in_devshell jq yq -- ${orig_args[@]+"${orig_args[@]}"}

dist_dir=$(cd -- "${dist_dir}" && pwd -P)
refs_awk=${repo_root}/scripts/lib/skill-refs.awk
refs_note_head='> references/ の文書の中の変数 CLAUDE_SKILL_DIR'

problems=()
problem() {
  problems+=("${1#"${dist_dir}/"}: $2")
}

# frontmatter <file>: 1 行目の --- から次の --- の行までの中身を出す。無ければ 1 を返す
frontmatter() {
  awk '
    NR == 1 { if ($0 !~ /^---[ \t]*$/) exit 1; next }
    /^---[ \t]*$/ { found = 1; exit 0 }
    { print }
    END { if (!found) exit 1 }
  ' "$1"
}

# fm_yq <式> <frontmatter>: frontmatter に yq の式を当てる (alias は解いてから)
fm_yq() {
  yq --header-preprocess=false "explode(.) | $1" - <<<$'---\n'"$2"
}

##############
# plugin.json #
##############

manifest=${dist_dir}/.claude-plugin/plugin.json
if [[ ! -f ${manifest} ]]; then
  problem "${manifest}" "ありません"
elif ! jq -e . "${manifest}" >/dev/null 2>&1; then
  problem "${manifest}" "JSON として読めません"
else
  if [[ $(jq -r '.name // ""' "${manifest}") != pjp ]]; then
    problem "${manifest}" "name が pjp ではありません"
  fi
  if [[ $(jq -r 'has("version")' "${manifest}") == true ]]; then
    problem "${manifest}" "version を書かない (書くと、dist に commit を積んでも入れた人に更新が届かない)"
  fi
fi
for f in LICENSE README.md; do
  [[ -f ${dist_dir}/${f} ]] || problem "${dist_dir}/${f}" "ありません"
done

################
# 印の行を残さない #
################

# grep は、当たらなければ 1、読めない・知らない引数などの誤りなら 2 で終わる。誤りを「印の行が無い」と読まない
marker_rc=0
marker_hits=$(grep -rnE --binary-files=without-match -- "${marker_line_re}" "${dist_dir}") || marker_rc=$?
if ((marker_rc > 1)); then
  problem "${dist_dir}" "印の行を grep で探せませんでした (終了コード ${marker_rc})"
elif [[ -n ${marker_hits} ]]; then
  while IFS= read -r hit; do
    problem "${hit%%:*}" "印の行が残っています (${hit#*:})。配る文書と雛形には印を置かない (AGENTS.md の「コメント」)"
  done <<<"${marker_hits}"
fi

##########
# skills #
##########

skill_dirs=()
names=()
for d in "${dist_dir}"/skills/*/; do
  [[ -d ${d} ]] || continue
  d=${d%/}
  skill_dirs+=("${d}")
  names+=("${d##*/}")
done
if ((${#skill_dirs[@]} == 0)); then
  problem "${dist_dir}/skills" "skill がありません"
fi

# check_doc <skill のディレクトリ> <文書>: SKILL.md と references/**/*.md に共通の検査
check_doc() {
  local skill=$1 doc=$2 hits hit rel target
  hits=$(grep -nF -- '@SKILL_DIR@' "${doc}" || true)
  if [[ -n ${hits} ]]; then
    problem "${doc}" "@SKILL_DIR@ が残っています (${hits//$'\n'/ / })"
  fi
  hits=$(grep -nE -- '^[[:space:]]*<!--[[:space:]]*@(agent|elif-agent|host|private|else|end|include)([[:space:]:]|-->)' "${doc}" || true)
  if [[ -n ${hits} ]]; then
    problem "${doc}" "条件ブロックか @include の行が残っています (${hits//$'\n'/ / })"
  fi
  hits=$(LC_ALL=C awk -v names="${names[*]}" -v mode=report -f "${refs_awk}" "${doc}")
  if [[ -n ${hits} ]]; then
    problem "${doc}" "plugin に入る skill の名前が pjp- のまま残っています (${hits//$'\n'/ / })。pjp:<名前> にする"
  fi
  # ${CLAUDE_SKILL_DIR}/<パス> の先が plugin の中に在るか (文の終わりの . は外す)
  while IFS= read -r hit; do
    [[ -n ${hit} ]] || continue
    # shellcheck disable=SC2016 # ${CLAUDE_SKILL_DIR} は字のまま探す
    rel=${hit#*'${CLAUDE_SKILL_DIR}/'}
    while [[ ${rel} == *. ]]; do rel=${rel%.}; done
    [[ -n ${rel} ]] || continue
    target=${skill}/${rel}
    if [[ ! -e ${target} ]]; then
      problem "${doc}" "\${CLAUDE_SKILL_DIR}/${rel} は plugin の中にありません (tests/ は写さない)"
    fi
  done < <(grep -oE -- '\$\{CLAUDE_SKILL_DIR\}/[A-Za-z0-9_./-]*' "${doc}" || true)
}

for i in "${!skill_dirs[@]}"; do
  skill=${skill_dirs[i]}
  skill_name=${names[i]}
  skill_md=${skill}/SKILL.md

  if [[ ! ${skill_name} =~ ^[a-z0-9]+(-[a-z0-9]+)*$ ]]; then
    problem "${skill}" "名前は小文字ケバブケースにします"
  fi
  if [[ ${skill_name} == pjp-* ]]; then
    problem "${skill}" "plugin の skill の名前から pjp- を外します (/pjp:${skill_name#pjp-} で呼ばれる)"
  fi
  if [[ -e ${skill}/tests ]]; then
    problem "${skill}/tests" "tests/ は plugin に写しません"
  fi
  if [[ ! -f ${skill_md} ]]; then
    problem "${skill_md}" "ありません"
    continue
  fi

  if ! fm=$(frontmatter "${skill_md}"); then
    problem "${skill_md}" "YAML frontmatter がありません (1 行目の --- を閉じる --- の行が無い)"
  elif [[ ${fm} == *---* ]]; then
    problem "${skill_md}" "frontmatter の中に --- があります (Claude Code はそこで frontmatter が終わったと読む)"
  elif ! fm_yq '.' "${fm}" >/dev/null 2>&1; then
    problem "${skill_md}" "frontmatter を YAML として読めません"
  else
    if [[ $(fm_yq '.name // ""' "${fm}") != "${skill_name}" ]]; then
      problem "${skill_md}" "frontmatter の name を、ディレクトリの名前 ${skill_name} と同じにします"
    fi
    if [[ $(fm_yq '.description | type' "${fm}") != '!!str' || -z $(fm_yq '.description // ""' "${fm}" | tr -d '[:space:]') ]]; then
      problem "${skill_md}" "description がありません"
    fi
    # shellcheck disable=SC2016 # ${CLAUDE_SKILL_DIR} は字のまま探す
    if [[ ${fm} == *'${CLAUDE_SKILL_DIR}'* ]]; then
      problem "${skill_md}" "frontmatter に \${CLAUDE_SKILL_DIR} があります (Claude Code が置き換えるのは本文だけ)"
    fi
  fi

  check_doc "${skill}" "${skill_md}"
  refs_with_var=
  if [[ -d ${skill}/references ]]; then
    while IFS= read -r -d '' doc; do
      check_doc "${skill}" "${doc}"
    done < <(find "${skill}/references" -type f -name '*.md' -print0)
    # shellcheck disable=SC2016 # ${CLAUDE_SKILL_DIR} は字のまま探す
    refs_with_var=$(grep -rlF --include='*.md' -- '${CLAUDE_SKILL_DIR}' "${skill}/references" || true)
  fi
  if [[ -n ${refs_with_var} ]] && ! grep -qF -- "${refs_note_head}" "${skill_md}"; then
    problem "${skill_md}" "references/ に \${CLAUDE_SKILL_DIR} が残るのに、それを読み替える 1 行がありません"
  fi

  # 正本で実行できるファイルは、plugin でも実行できる (git は実行の bit を持つ)
  if [[ -n ${src_dir} && -d ${src_dir}/pjp-${skill_name} ]]; then
    while IFS= read -r -d '' f; do
      rel=${f#"${src_dir}/pjp-${skill_name}/"}
      case ${rel} in
        tests/* | SKILL.md | references/*) continue ;;
      esac
      if [[ -f ${skill}/${rel} && ! -x ${skill}/${rel} ]]; then
        problem "${skill}/${rel}" "正本では実行できるのに、plugin では実行できません"
      fi
    done < <(find "${src_dir}/pjp-${skill_name}" -type f -perm -u+x -print0)
  fi
done

######################
# Claude Code の検査 #
######################

# claude plugin validate の結果 (--json) から、落とすものを 1 行ずつ出す。version が無いという警告は落とさない
# (version を書かないのは決めたこと。--strict はこの警告でも落ちるので使わない)。directory の findings は、止めるもの
# (blocking) だけを数える (icon が無い、などは plugin の一覧に出すときの話)。Claude Code が読んだ skill の名前が、
# skills/ のディレクトリと同じ pjp:<名前> の並びであることも見る
# shellcheck disable=SC2016 # jq の式
validate_filter='
  def fmt(kind): if type == "object" then "\(kind): \(.path // "-"): \(.message // tostring)" else "\(kind): \(tostring)" end;
  ([.. | objects | .errors? // empty | arrays | .[] | fmt("error")]),
  ([.. | objects | .warnings? // empty | arrays | .[] | select(type != "object" or .path != "version") | fmt("warning")]),
  ([.directory.findings[]? | select(.blocking == true) | "directory: \(.code): \(.message)"]),
  (if .success != true then ["success が true でない"] else [] end),
  (if ((.provides.skills // []) | sort) != ($want | sort) then
     ["Claude Code が読んだ skill が \((.provides.skills // []) | join(" ")) (ほしいのは \($want | join(" ")))"]
   else [] end)
  | .[]
'
if [[ -z ${AGENT_SKILLS_NO_CLAUDE_VALIDATE:-} ]] && have claude; then
  want_json=$(printf 'pjp:%s\n' "${names[@]}" | jq -R . | jq -s .)
  if ! validate_json=$(claude plugin validate --json "${dist_dir}" 2>/dev/null </dev/null) && [[ -z ${validate_json} ]]; then
    problem "${dist_dir}" "claude plugin validate が結果を出しませんでした"
  elif ! validate_problems=$(jq -r --argjson want "${want_json}" "${validate_filter}" <<<"${validate_json}"); then
    problem "${dist_dir}" "claude plugin validate の結果を読めませんでした"
  elif [[ -n ${validate_problems} ]]; then
    while IFS= read -r line; do
      problem "${dist_dir}" "claude plugin validate: ${line}"
    done <<<"${validate_problems}"
  fi
else
  echo "--  claude (Claude Code) が無いので claude plugin validate は飛ばす" >&2
fi

if ((${#problems[@]} > 0)); then
  echo "!! plugin の出力に直すところがあります (${dist_dir}):" >&2
  printf '   %s\n' "${problems[@]}" >&2
  exit 1
fi
echo "plugin の出力: ${#skill_dirs[@]} 個の skill とも通る (${dist_dir})"
