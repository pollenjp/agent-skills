#!/usr/bin/env bash
# shellcheck shell=bash
#
# pjp-release と pjp-merge-pr が、互いの節を見出しの字で指している所を確かめる。見出しを変えたら、指す側の字も直す。
#
#   bash skills/pjp-release/tests/test_docs.sh [<skills のディレクトリ>]
#
# ## 確かめること
#
#   - pjp-merge-pr の SKILL.md が指す pjp-release の節 (「1. release の要る repo か」「3. merge の後に聞く」) が、
#     pjp-release の SKILL.md に見出しとしてある
#   - pjp-release の文書が指す pjp-merge-pr の節 (SKILL.md の「1. 返答の言語」「4. merge の前の確かめ」「6. merge の後」、
#     references/github.md の「読む」「状態の読み方」「merge する」) が、pjp-merge-pr に見出しとしてある
#   - 指す側に、その字が今も書いてある (指すのをやめたら、この試験から外す)

set -eu -o pipefail

skills_dir=${1:-"$(dirname -- "${BASH_SOURCE[0]}")/../.."}
skills_dir=$(cd -- "${skills_dir}" && pwd -P)

release=${skills_dir}/pjp-release
merge=${skills_dir}/pjp-merge-pr

failed=0
fail() {
  failed=1
  printf '!! %s\n' "$*" >&2
}

# <見出しを持つファイル> <見出しの字 (# の後。後ろの「 (…)」の補いは除く)> <指す側のファイル> <指す側に書いてある字>
expect() {
  local target=$1 heading=$2 referrer=$3 ref_text=$4
  local line found=0
  while IFS= read -r line; do
    # 見出しの後ろに補いが付いていてもよい (「状態の読み方 (`mergeStateStatus`)」)
    if [[ ${line} == "${heading}" || ${line} == "${heading} ("* ]]; then
      found=1
    fi
  done < <(sed -n 's/^#\{1,6\} //p' "${target}")
  if ((! found)); then
    fail "${target#"${skills_dir}"/} に見出し「${heading}」が無い"
  fi
  if ! grep -qF -- "${ref_text}" "${referrer}"; then
    fail "${referrer#"${skills_dir}"/} が「${ref_text}」を書いていない"
  fi
}

expect "${release}/SKILL.md" "1. release の要る repo か" "${merge}/SKILL.md" "「1. release の要る repo か」"
expect "${release}/SKILL.md" "3. merge の後に聞く" "${merge}/SKILL.md" "「3. merge の後に聞く」"

expect "${merge}/SKILL.md" "1. 返答の言語" "${release}/SKILL.md" "\`pjp-merge-pr\` の 1."
expect "${merge}/SKILL.md" "4. merge の前の確かめ" "${release}/SKILL.md" "「4. merge の前の確かめ」"
expect "${merge}/SKILL.md" "6. merge の後" "${release}/SKILL.md" "「6. merge の後」"
for h in 読む 状態の読み方 "merge する"; do
  expect "${merge}/references/github.md" "${h}" "${release}/references/github.md" "「${h}」"
done

if ((failed)); then
  exit 1
fi
echo "pjp-release と pjp-merge-pr の節の参照: どれもある"
