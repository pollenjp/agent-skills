#!/usr/bin/env bash
# shellcheck shell=bash
#
# pjp-diagram-diff-anim の試験。skill を書き出し直したとき・flake.lock を上げたときに流す。
#
#   skills/pjp-diagram-diff-anim/tests/run.sh      (repo の root で)
#
# ## 確かめること
#
#   - scripts/test.mjs (突合・リサンプル・区画・対応表などの計算) が node --test で通る
#   - scripts/anim-one.sh が、DOT と PlantUML の小さな図の組 (fixtures/) から差分アニメを作れる (GIF は作らない)。
#     anim.html・report.json・compare.png・途中のコマが出て、report.json の数 (ノードとエッジの増減) が図の組と合い、
#     anim.html は外のファイルを読まない
#   - scripts/render-plugin.sh で作った plugin の配置 (pjp- を外した skills/diagram-diff-anim/) で、scripts/lib/native.mjs が
#     隣の skills/drawio/ の drawio-export.sh を見つける
#
# 出力は一時ディレクトリに出すので、repo は汚さない。この skill の devShell の道具 (anim-one.sh が探すもの) が無ければ、
# 1 回だけ devShell へ入り直す (anim-one.sh が中で入り直さないように)。

set -eu -o pipefail

tests_dir=$(
  cd -- "$(dirname -- "$(readlink -f -- "$0")")" &>/dev/null
  pwd -P
)
skill_dir=$(dirname -- "${tests_dir}")
repo_root=$(
  cd -- "${skill_dir}/../.." &>/dev/null
  pwd -P
)

missing=()
for tool in node plantuml dot rsvg-convert ffmpeg; do
  command -v "${tool}" &>/dev/null || missing+=("${tool}")
done
if ((${#missing[@]} > 0)); then
  if [[ -z ${DIAGRAM_DIFF_ANIM_TESTS_REEXEC:-} ]] && command -v nix &>/dev/null; then
    export DIAGRAM_DIFF_ANIM_TESTS_REEXEC=1
    exec nix develop "path:${skill_dir}" --command "$0" "$@"
  fi
  echo "見つからない道具: ${missing[*]} (nix があれば skill の devShell へ入り直します)" >&2
  exit 1
fi

anim_one=${skill_dir}/scripts/anim-one.sh
fixtures=${tests_dir}/fixtures

work=$(mktemp -d)
trap 'rm -rf -- "${work}"' EXIT
log=${work}/last.log
: >"${log}"

passed=0
failed=0

# check <名前> <コマンド...>: コマンドが成功すれば ok。失敗したら直前のログも見せる
check() {
  local label=$1
  shift
  if "$@"; then
    echo "ok    ${label}"
    passed=$((passed + 1))
  else
    echo "FAIL  ${label}"
    if [[ -s ${log} ]]; then
      sed 's/^/      | /' "${log}"
    fi
    failed=$((failed + 1))
  fi
}

# run <コマンド...>: 出力を ${log} に残して流す。終了コードはそのまま返す
run() {
  "$@" >"${log}" 2>&1 </dev/null
}

eq() {
  [[ $1 == "$2" ]]
}

# report.json が無い (anim-one.sh が落ちた) ときは、stats・states は何も出さずに 0 で返す。比べる側の FAIL で残りの確かめへ
# 進み、FAIL の下には anim-one.sh のログだけが出る (node の stack trace で埋めない)

# stats <report.json>: ノードの増・減・残と、エッジの増・減・残を空白で並べて出す
stats() {
  [[ -s $1 ]] || return 0
  node -e '
    const s = JSON.parse(require("node:fs").readFileSync(process.argv[1], "utf8")).stats;
    console.log([s.nodesAdded, s.nodesRemoved, s.nodesKept, s.edgesAdded, s.edgesRemoved, s.edgesKept].join(" "));
  ' "$1" </dev/null
}

# states <report.json>: ノードの id と状態を「id:状態」で、id の順に空白で並べて出す
states() {
  [[ -s $1 ]] || return 0
  # shellcheck disable=SC2016 # ${…} は JS の template literal (shell では展開しない)
  node -e '
    const r = JSON.parse(require("node:fs").readFileSync(process.argv[1], "utf8"));
    console.log(r.nodes.map((n) => `${n.id}:${n.state}`).sort().join(" "));
  ' "$1" </dev/null
}

# self_contained <anim.html>: anim.html があり、外のファイル (http・https・// で始まる src や href) を読まない。
# ファイルが無いと grep は誤り (2) で返り、! だけでは ok になるので、先にあることを見る
self_contained() {
  [[ -s $1 ]] && ! grep -qE '(src|href)="(https?:)?//' "$1"
}

# plugin_finds_drawio <plugin の dir>: plugin の配置の native.mjs の findDrawioExport が、隣の skills/drawio/ の
# drawio-export.sh を返す。plugin の dir の名前 (pjp- を外す) は scripts/render-plugin.sh が決め、native.mjs はそれを見込んで
# 探すので、render した plugin で確かめる。home は空の dir にして、作り手の環境の候補 (state のファイル・ghq の clone・
# ~/.claude/skills) を外す。比べた 2 つのパスを ${log} に残す (FAIL の下に出る)
plugin_finds_drawio() {
  local plugin=$1 want got
  want=${plugin}/skills/drawio/scripts/drawio-export.sh
  mkdir -p "${work}/empty-home" || return 1
  got=$(
    node --input-type=module -e '
      import { pathToFileURL } from "node:url";
      const m = await import(pathToFileURL(process.argv[1]).href);
      console.log(m.findDrawioExport({ home: process.argv[2] }) ?? "");
    ' "${plugin}/skills/diagram-diff-anim/scripts/lib/native.mjs" "${work}/empty-home" 2>"${log}" </dev/null
  ) || return 1
  printf 'want: %s\ngot:  %s\n' "${want}" "${got}" >>"${log}"
  [[ -x ${want} && -n ${got} && $(readlink -f -- "${got}") == "$(readlink -f -- "${want}")" ]]
}

echo "## 計算の試験 (scripts/test.mjs)"

check "node --test scripts/test.mjs が通る" run node --test "${skill_dir}/scripts/test.mjs"

for format in dot puml; do
  echo "## ${format} の図の組から差分アニメを作る (scripts/anim-one.sh)"

  result_dir=${work}/${format}
  check "${format}: anim-one.sh で作れる (--no-gif)" run "${anim_one}" \
    --before "${fixtures}/before.${format}" --after "${fixtures}/after.${format}" \
    --title "fixture (${format})" --caption 'API と DB の間に Cache が入り、Legacy Batch が消えた' \
    --out "${result_dir}" --no-gif
  for f in anim.html report.json compare.png stills/t000.png stills/t035.png stills/t062.png stills/t100.png; do
    check "${format}: ${f} がある" test -s "${result_dir}/${f}"
  done
  check "${format}: --no-gif なら GIF を作らない" test ! -e "${result_dir}/anim.gif"
  check "${format}: ノード +1 / -1 (残 3)・エッジ +2 / -2 (残 1)" eq "$(stats "${result_dir}/report.json")" "1 1 3 2 2 1"
  check "${format}: Cache が追加・Legacy Batch が削除・ほかは残る" \
    eq "$(states "${result_dir}/report.json")" "api:kept batch:removed cache:added db:kept web:kept"
  check "${format}: 要旨 (--caption) が anim.html に載る" grep -qF 'API と DB の間に Cache が入り、Legacy Batch が消えた' "${result_dir}/anim.html"
  check "${format}: anim.html は外のファイルを読まない" self_contained "${result_dir}/anim.html"
done

echo "## plugin の配置で、隣の drawio の drawio-export.sh を見つける (scripts/render-plugin.sh の出力)"

plugin_dir=${work}/plugin
check "plugin を render できる (scripts/render-plugin.sh)" run "${repo_root}/scripts/render-plugin.sh" --out "${plugin_dir}"
check "plugin の diagram-diff-anim が、隣の drawio の drawio-export.sh を見つける" plugin_finds_drawio "${plugin_dir}"

echo "${passed} passed, ${failed} failed"
((failed == 0))
