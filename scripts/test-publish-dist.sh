#!/usr/bin/env bash
# shellcheck shell=bash
#
# scripts/publish-dist.sh を、手元の bare な repo を origin にした作り物の repo で確かめる。scripts/test.sh と
# CI (test.yml) が流す。GitHub には push しない。
#
#   scripts/test-publish-dist.sh
#
# ## 確かめること
#
#   - dist が無ければ、親の無い commit で dist を作る。tree は渡したディレクトリの中身だけで、作業ツリーと HEAD は
#     変えない
#   - 実行の bit を tree に残す (100755)
#   - 中身が同じなら、commit を積まない
#   - 中身が変われば、前の dist を親にした commit を 1 つ積む (force push しない)
#   - commit の message に、元にした main の commit (GITHUB_SHA) を書く
#   - render した plugin でないディレクトリ (.claude-plugin/plugin.json が無い) は断る

set -eu -o pipefail

# shellcheck source=lib/common.sh
source "$(dirname -- "${BASH_SOURCE[0]}")/lib/common.sh"

reexec_in_devshell git -- "$@"

work=$(mktemp -d "${TMPDIR:-/tmp}/test-publish-dist.XXXXXX")
work=$(cd -- "${work}" && pwd -P)
trap 'rm -rf -- "${work}"' EXIT

passed=0
failed=0
ok() {
  passed=$((passed + 1))
  echo "  ok   $1"
}
ng() {
  failed=$((failed + 1))
  echo "  FAIL $1"
  if [[ -n ${2:-} ]]; then
    printf '%s\n' "$2" | sed 's/^/       | /'
  fi
}

export GIT_AUTHOR_NAME=tester GIT_AUTHOR_EMAIL=tester@example.invalid
export GIT_COMMITTER_NAME=tester GIT_COMMITTER_EMAIL=tester@example.invalid
export GIT_CONFIG_GLOBAL=/dev/null GIT_CONFIG_NOSYSTEM=1
unset GITHUB_TOKEN

# 作り物の repo (scripts/ だけを写す) と、origin にする bare な repo
remote=${work}/remote.git
repo=${work}/repo
git init -q --bare "${remote}"
git init -q -b main "${repo}"
cp -R "${repo_root}/scripts" "${repo}/scripts"
git -C "${repo}" add -A
git -C "${repo}" commit -q -m init
git -C "${repo}" remote add origin "${remote}"
main_sha=$(git -C "${repo}" rev-parse HEAD)

dist=${work}/dist
mkdir -p "${dist}/.claude-plugin" "${dist}/skills/alpha/scripts"
printf '{"name":"pjp"}\n' >"${dist}/.claude-plugin/plugin.json"
printf -- '---\nname: alpha\ndescription: a\n---\n' >"${dist}/skills/alpha/SKILL.md"
printf '#!/usr/bin/env bash\n' >"${dist}/skills/alpha/scripts/run.sh"
chmod +x "${dist}/skills/alpha/scripts/run.sh"

publish() {
  GITHUB_SHA=${main_sha} bash "${repo}/scripts/publish-dist.sh" "${dist}"
}

if log=$(publish 2>&1); then
  ok "dist が無ければ作る"
else
  ng "dist が無ければ作る" "${log}"
fi
first=$(git -C "${remote}" rev-parse refs/heads/dist 2>/dev/null || true)
# rev-list --parents は「<commit> <親>…」を出す。親が無ければ空白が無い
if [[ -n ${first} && $(git -C "${remote}" rev-list --parents -n 1 "${first}") != *' '* ]]; then
  ok "最初の dist の commit は親を持たない"
else
  ng "最初の dist の commit は親を持たない"
fi
files=$(git -C "${remote}" ls-tree -r --name-only "${first:-HEAD}" 2>/dev/null || true)
want=$'.claude-plugin/plugin.json\nskills/alpha/SKILL.md\nskills/alpha/scripts/run.sh'
if [[ ${files} == "${want}" ]]; then
  ok "tree は渡したディレクトリの中身だけ"
else
  ng "tree は渡したディレクトリの中身だけ" "${files}"
fi
if [[ $(git -C "${remote}" ls-tree "${first:-HEAD}" skills/alpha/scripts/run.sh 2>/dev/null | cut -d' ' -f1) == 100755 ]]; then
  ok "実行の bit を tree に残す"
else
  ng "実行の bit を tree に残す"
fi
first_message=$(git -C "${remote}" log -1 --format=%B "${first:-HEAD}" 2>/dev/null || true)
if [[ ${first_message} == *"source: ${main_sha}"* ]]; then
  ok "message に元にした main の commit を書く"
else
  ng "message に元にした main の commit を書く"
fi
if [[ $(git -C "${repo}" rev-parse HEAD) == "${main_sha}" && -z $(git -C "${repo}" status --porcelain) ]]; then
  ok "作り物の repo の HEAD と作業ツリーを変えない"
else
  ng "作り物の repo の HEAD と作業ツリーを変えない" "$(git -C "${repo}" status --porcelain)"
fi

publish >/dev/null 2>&1 || true
if [[ $(git -C "${remote}" rev-parse refs/heads/dist) == "${first}" ]]; then
  ok "中身が同じなら積まない"
else
  ng "中身が同じなら積まない"
fi

printf 'b\n' >"${dist}/skills/alpha/extra.txt"
publish >/dev/null 2>&1 || true
second=$(git -C "${remote}" rev-parse refs/heads/dist)
if [[ ${second} != "${first}" && $(git -C "${remote}" rev-list --parents -n 1 "${second}" | cut -d' ' -f2) == "${first}" ]]; then
  ok "中身が変われば、前の dist を親にして積む"
else
  ng "中身が変われば、前の dist を親にして積む"
fi

mkdir -p "${work}/not-plugin"
if bash "${repo}/scripts/publish-dist.sh" "${work}/not-plugin" >/dev/null 2>&1; then
  ng "render した plugin でないディレクトリは断る"
else
  ok "render した plugin でないディレクトリは断る"
fi

echo "${passed} passed, ${failed} failed"
((failed == 0))
