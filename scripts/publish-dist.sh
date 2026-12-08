#!/usr/bin/env bash
# shellcheck shell=bash
#
# render した plugin (scripts/render-plugin.sh の出力) を dist branch に積んで push する。CI
# (.github/workflows/dist.yml) が main への push のたびに流す。手では流さない (dist は CI だけが書く)。
#
#   scripts/publish-dist.sh <render した plugin のディレクトリ>
#
# - 作業ツリーは触らず、一時の index で <dir> の中身から tree を作り、origin の dist の上に commit を 1 つ積む
#   (force push はしない。入れた人の取り直しが早送りで済む)。dist がまだ無ければ、親の無い commit で作る
# - 前の dist と tree が同じなら、何もしない (中身の変わらない commit を積まない)
# - commit の message には、元にした main の commit を書く (GITHUB_SHA。無ければ HEAD)
# - 実行の bit は git が持つので、plugin の script は入れた人の手元でも実行できる
#
# CI では、push の認証を GITHUB_TOKEN で渡す (env の GITHUB_TOKEN があれば、その push だけに Authorization の
# header を付ける。.git/config には残さない)。commit の作者は GIT_AUTHOR_NAME などで渡す。

set -eu -o pipefail

# shellcheck source=lib/common.sh
source "$(dirname -- "${BASH_SOURCE[0]}")/lib/common.sh"

if [[ $# -ne 1 || ${1:-} == -h || ${1:-} == --help ]]; then
  sed -n '2,/^$/s/^# \{0,1\}//p' "$0"
  [[ $# -eq 1 ]] && exit 0
  exit 2
fi
dist_dir=$(cd -- "$1" && pwd -P)
[[ -f ${dist_dir}/.claude-plugin/plugin.json ]] || die "!! ${dist_dir} は render した plugin ではありません (.claude-plugin/plugin.json が無い)"

cd -- "${repo_root}"

source_sha=${GITHUB_SHA:-$(git rev-parse HEAD)}
branch=dist

# push に使う認証 (GITHUB_TOKEN があるときだけ。git の設定には書かない)
auth_args=()
if [[ -n ${GITHUB_TOKEN:-} ]]; then
  basic=$(printf 'x-access-token:%s' "${GITHUB_TOKEN}" | base64 | tr -d '\n')
  auth_args=(-c "http.https://github.com/.extraheader=AUTHORIZATION: basic ${basic}")
fi

# origin の dist を取る (無ければ空)
parent=
if git "${auth_args[@]}" ls-remote --exit-code --heads origin "${branch}" >/dev/null 2>&1 </dev/null; then
  git "${auth_args[@]}" fetch -q --depth=1 origin "+refs/heads/${branch}:refs/remotes/origin/${branch}" </dev/null
  parent=$(git rev-parse "refs/remotes/origin/${branch}")
fi

# 一時の index で、<dir> の中身だけから tree を作る (<dir> を作業ツリーとして git add する)
git_dir=$(git rev-parse --absolute-git-dir)
index_file=$(mktemp "${TMPDIR:-/tmp}/publish-dist-index.XXXXXX")
trap 'rm -f -- "${index_file}"' EXIT
rm -f -- "${index_file}"
(
  cd -- "${dist_dir}"
  GIT_INDEX_FILE=${index_file} git --git-dir="${git_dir}" --work-tree=. add -A -f -- .
)
tree=$(GIT_INDEX_FILE=${index_file} git --git-dir="${git_dir}" write-tree)

if [[ -n ${parent} && $(git rev-parse "${parent}^{tree}") == "${tree}" ]]; then
  echo "dist は main の ${source_sha:0:12} と同じ中身なので、積まない"
  exit 0
fi

message=$(printf 'dist: main の %s から render する\n\nsource: %s\n' "${source_sha:0:12}" "${source_sha}")
commit=$(git commit-tree "${tree}" ${parent:+-p "${parent}"} -m "${message}")
git "${auth_args[@]}" push -q origin "${commit}:refs/heads/${branch}" </dev/null
echo "dist に ${commit:0:12} を積んだ (main の ${source_sha:0:12} から)"
