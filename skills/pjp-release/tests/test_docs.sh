#!/usr/bin/env bash
# shellcheck shell=bash
#
# pjp-release と pjp-merge-pr が、字で結ばれている所を確かめる。見出し・コマンド・選択肢の名前を変えたら、もう片方の字も直す。
#
#   bash skills/pjp-release/tests/test_docs.sh [<skills のディレクトリ>]
#
# ## 確かめること
#
#   - 互いの節を見出しの字で指している所: 指す先に見出しとしてあり、指す側に、その字が今も書いてある (指すのをやめたら、この試験から外す)
#   - merge と release を 1 つの問いで聞くときの選択肢 (label と answer の組): pjp-release の「3. merge と release を 1 つの問いで聞く」の表と、
#     答えを受ける pjp-merge-pr で同じ。ハブの会話では answer の字がそのまま届くので、違う字にすると、承認を受けた会話が読み違える
#   - その表の answer: どれも「merge」と「release」の両方を書いている (答えの字だけで、何を承認したかが読めるように。どちらもしない
#     「まだ merge しない」だけを除く)
#   - ほかの skill の文書がこの label・answer を書くとき (ハブの panel の例など) も、その表のとおりの字
#   - merge だけを先に頼まれたときの問いの選択肢: pjp-release の「merge だけを先に頼まれたとき」の表と、そこへ送る pjp-merge-pr の
#     「6. merge の後」で同じ
#   - `pjp mq` が、自分で進めるよう返す文の頭: どちらの references/github.md でも同じ字 (dotfiles の `pjp mq` が出す字。`escalated` のうち、
#     止まらずに進めてよいのはこの字で始まるものだけなので、違う字にすると、返された会話が止まるか、止まるはずの release を進める)
#   - 進行中の release を見るコマンド: どちらの references/github.md でも同じ字で、絞り込みの jq が、open の PR と、merge から 1 時間
#     以内の PR だけを出す (ほかの会話の release を見落とすと、merge が割り込む)。jq に二重引用符を使わない (Windows PowerShell 5.1 が、
#     外のコマンドに渡す引数の中の二重引用符を落とす)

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

# <ファイル> <書いてあるはずの字>
has() {
  if ! grep -qF -- "$2" "$1"; then
    fail "${1#"${skills_dir}"/} が「$2」を書いていない"
  fi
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
  if ((found == 0)); then
    fail "${target#"${skills_dir}"/} に見出し「${heading}」が無い"
  fi
  has "${referrer}" "${ref_text}"
}

# <ファイル> <見出しの字 (後ろの補いは除く)> の節の、最初の ```sh の中身
first_block() {
  awk -v heading="$2" '
    in_block && /^```$/ { exit }
    in_block { print; next }
    /^#+ / { title = $0; sub(/^#+ /, "", title); in_section = (title == heading || index(title, heading " (") == 1); next }
    in_section && /^```sh$/ { in_block = 1 }
  ' "$1"
}

# <ファイル> <見出しの字> の節 (次の見出しまで) の表の行。1 行に「<1 列目>|<2 列目>」(前後の空白と backquote は外す。表の頭と罫は除く)
table_rows() {
  awk -v heading="$2" '
    /^#+ / { title = $0; sub(/^#+ /, "", title); in_section = (title == heading); next }
    in_section && /^ *\|/ {
      if (split($0, cell, "|") < 4) next
      for (i = 2; i <= 3; i++) gsub(/^[ `]+|[ `]+$/, "", cell[i])
      if (cell[2] ~ /^-+$/ || cell[2] == "選択肢") next
      print cell[2] "|" cell[3]
    }
  ' "$1"
}

expect "${release}/SKILL.md" "1. release の要る repo か" "${merge}/SKILL.md" "「1. release の要る repo か」"
one_question="3. merge と release を 1 つの問いで聞く"
expect "${release}/SKILL.md" "${one_question}" "${merge}/SKILL.md" "「${one_question}」"
merge_first="merge だけを先に頼まれたとき"
expect "${release}/SKILL.md" "${merge_first}" "${merge}/SKILL.md" "「${merge_first}」"
expect "${release}/SKILL.md" "1 本ずつ出す" "${merge}/SKILL.md" "「1 本ずつ出す」"

expect "${merge}/SKILL.md" "1. 返答の言語" "${release}/SKILL.md" "\`pjp-merge-pr\` の 1."
expect "${merge}/SKILL.md" "4. merge の前の確かめ" "${release}/SKILL.md" "「4. merge の前の確かめ」"
expect "${merge}/SKILL.md" "6. merge の後" "${release}/SKILL.md" "「6. merge の後」"
for h in 読む 状態の読み方 "merge する"; do
  expect "${merge}/references/github.md" "${h}" "${release}/references/github.md" "「${h}」"
done

in_flight="進行中の release を見る"
for skill in "${release}" "${merge}"; do
  expect "${skill}/references/github.md" "${in_flight}" "${skill}/SKILL.md" "「${in_flight}」"
done
expect "${merge}/references/gitlab.md" "${in_flight}" "${merge}/SKILL.md" "「${in_flight}」"
expect "${release}/references/github.md" "\`pjp mq\` で順番を取る" "${release}/SKILL.md" "「\`pjp mq\` で順番を取る」"
expect "${release}/references/github.md" "release 専用ワーカー" "${release}/SKILL.md" "「release 専用ワーカー」"
by_hand="自分で進めるよう返ったとき"
for referrer in "${release}/SKILL.md" "${release}/references/github.md" "${merge}/references/github.md"; do
  expect "${release}/references/github.md" "${by_hand}" "${referrer}" "「${by_hand}」"
done
for skill in "${release}" "${merge}"; do
  has "${skill}/references/github.md" "「この会話で自分で merge・release を進める」で始まる"
done
expect "${merge}/references/github.md" "\`pjp mq\` に積む" "${merge}/SKILL.md" "「\`pjp mq\` に積む」"
expect "${merge}/references/github.md" "\`pjp mq\` の状態表示・操作・ミラーリング" "${merge}/SKILL.md" "「\`pjp mq\` の状態表示・操作・ミラーリング」"
expect "${merge}/references/github.md" "merge の後の事後チェックを監視する" "${merge}/SKILL.md" "「merge の後の事後チェックを監視する」"

# 選択肢の label と answer。dotfiles の pjp-hc-hub (panel の段と問い) も同じ字を書くので、ここを変えるなら向こうも直す
not_yet="<PR の id> -> まだ merge しない"
want="merge + まとめて release|<PR の id> -> merge して release はまとめて出す
merge + 単独で release|<PR の id> -> merge して release は単独で出す
merge だけ|<PR の id> -> merge だけして release はしない
まだ merge しない|${not_yet}"
got=$(table_rows "${release}/SKILL.md" "${one_question}")
if [[ ${got} != "${want}" ]]; then
  fail "pjp-release の「${one_question}」の選択肢が違う:"$'\n'"${got:-(表が無い)}"
fi
while IFS='|' read -r label answer; do
  if [[ ${answer} == "${not_yet}" ]]; then
    continue
  fi
  has "${merge}/SKILL.md" "\`${answer}\`"
  if [[ ${answer} != *merge*release* ]]; then
    fail "選択肢「${label}」の answer「${answer}」だけでは、merge と release の両方を承認したかが読めない"
  fi
done <<<"${got:-${want}}"

# <拡張正規表現> に当たる字を skills の文書から全部引き、表 (want) の <列> に無い字があれば落とす。字の終わりは「"」「`」「|」
stray() {
  local pattern=$1 column=$2 text
  while IFS= read -r text; do
    if ! cut -d '|' -f "${column}" <<<"${want}" | sed 's/^<PR の id> //' | grep -xF -- "${text}" >/dev/null; then
      fail "表に無い字「${text}」を書いている: $(grep -rlF --include='*.md' -- "${text}" "${skills_dir}" | sed "s|^${skills_dir}/||" | paste -s -d ' ' -)"
    fi
  done < <(grep -rhoE --include='*.md' -- "${pattern}" "${skills_dir}" | sort -u)
}
stray 'merge \+ [^"`|]* release' 1
stray '-> merge (して|だけして) release は[^"`|]*' 2

want="まとめて出す|<PR の id> release -> まとめて出す
単独で今すぐ出す|<PR の id> release -> 単独で出す
今回はしない|<PR の id> release -> しない"
got=$(table_rows "${release}/SKILL.md" "${merge_first}")
if [[ ${got} != "${want}" ]]; then
  fail "pjp-release の「${merge_first}」の選択肢が違う:"$'\n'"${got:-(表が無い)}"
fi
while IFS='|' read -r label _; do
  has "${merge}/SKILL.md" "${label}"
done <<<"${want}"

block=$(first_block "${release}/references/github.md" "${in_flight}")
if [[ ${block} != *"gh pr list"*"--jq '"* ]]; then
  fail "pjp-release/references/github.md の「${in_flight}」に、gh pr list … --jq '…' の塊が無い"
else
  if [[ ${block} != "$(first_block "${merge}/references/github.md" "${in_flight}")" ]]; then
    fail "「${in_flight}」のコマンドが、pjp-release と pjp-merge-pr の references/github.md で違う"
  fi
  filter=${block#*--jq \'}
  filter=${filter%%\'*}
  if [[ ${filter} == *'"'* ]]; then
    fail "「${in_flight}」の jq に二重引用符がある"
  fi
  prs=$(jq -n '
    def ago($sec): (now | floor) - $sec | todateiso8601;
    def pr($number; $state; $closed; $merged):
      {$number, $state, headRefName: "b", title: "t", url: "u", closedAt: $closed, mergedAt: $merged,
        files: [range(8) | {path: "f\(.)"}]};
    [
      pr(1; "OPEN"; null; null),
      pr(2; "MERGED"; ago(600); ago(600)),
      pr(3; "MERGED"; ago(7200); ago(7200)),
      pr(4; "CLOSED"; ago(60); null)
    ]')
  got=$(jq -r "${filter}" <<<"${prs}" | cut -f 1 | paste -s -d ' ' -)
  if [[ ${got} != "1 2" ]]; then
    fail "「${in_flight}」の jq が出した PR: ${got} (open の 1 と、10 分前に merge した 2 だけのはず)"
  fi
fi

if ((failed)); then
  exit 1
fi
echo "pjp-release と pjp-merge-pr の字の結び: どれもある"
