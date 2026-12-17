#!/usr/bin/env bash
# shellcheck shell=bash
#
# pjp-diagram-architecture-editor の試験。skill を書き出し直したとき・nix/ の devShell を直したときに流す。
#
#   skills/pjp-diagram-architecture-editor/tests/run.sh
#
# ## 確かめること
#
#   - 写しの scripts/ の unittest (test_open.py・test_recover_from_chrome.py) が通る。open.ps1 の分は pwsh が PATH に
#     あるときだけ流れ、無ければ skip と出る
#   - scripts/open.sh は、python3 も jq も無いと 3 つ上の nix/ (この repo の道具の flake) の devShell へ入り直し、そこの python3 で
#     JSON を確かめて URL を出せる。PATH から python3 と jq を外して打つ (nix が無ければ飛ばす)。plugin の配置には nix/ が
#     無いので、この入り直しが効くのは repo の clone から配ったとき (dotfiles) だけ
#
# 試験は Python 3.10 以降の書き方 (注釈の dict | None) を使う。python3 が無いか 3.10 より古ければ、repo の nix/ の devShell に
# 1 回だけ入り直す。写しの scripts/ に __pycache__ を作らず、試験の図は一時ディレクトリに置く (repo は汚さない)。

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
scripts_dir=${skill_dir}/scripts

if ! command -v python3 &>/dev/null || ! python3 -c 'import sys; sys.exit(sys.version_info < (3, 10))' &>/dev/null </dev/null; then
  if [[ -z ${DIAGRAM_ARCHITECTURE_EDITOR_TESTS_REEXEC:-} ]] && command -v nix &>/dev/null; then
    export DIAGRAM_ARCHITECTURE_EDITOR_TESTS_REEXEC=1
    exec nix develop "path:${repo_root}/nix" --command bash "$0" "$@"
  fi
  echo "python3 (3.10 以降) が要ります (nix があれば repo の nix/ の devShell に入り直します)" >&2
  exit 1
fi

# render-plugin.sh は skill の scripts/ を丸ごと plugin に写すので、そこに __pycache__ を作らない
export PYTHONDONTWRITEBYTECODE=1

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

# unittest は数と skip の数が見えるように、出力をそのまま流す
unittest_passes() {
  python3 --version
  python3 -m unittest discover -s "${scripts_dir}" -v </dev/null
}

# open_sh_without_python3_or_jq <図の JSON> <URL の置き場>: open.sh を、python3 も jq も無い PATH (要る道具だけを symlink で
# 置いた bin) で --print で打つ。open.sh は nix/ の devShell に入り直して URL を出す。nix develop は外の PATH を devShell の
# PATH の後ろに足すので、bin には python3 と jq を置かない。出力は ${log} に残す
open_sh_without_python3_or_jq() {
  local diagram=$1 url_file=$2 bin=${work}/bin tool tool_path
  mkdir -p "${bin}" || return 1
  for tool in bash dirname basename sed grep gzip base64 tr uname nix; do
    tool_path=$(command -v "${tool}") || continue
    ln -sf -- "${tool_path}" "${bin}/${tool}" || return 1
  done
  [[ ! -e ${bin}/python3 && ! -e ${bin}/jq ]] || return 1
  # PJP_ARCH_EDITOR_OPEN_REEXEC は open.sh が入り直しを 1 回にする印。外から渡ると入り直さないので外す
  (
    unset PJP_ARCH_EDITOR_OPEN_REEXEC
    PATH=${bin} "${bin}/bash" "${scripts_dir}/open.sh" --print "${diagram}" >"${url_file}" 2>"${log}" </dev/null
  )
}

# url_carries <URL の置き場> <図の JSON>: URL がエディタの #load= の形で、payload (gzip + base64url) を戻すと図の JSON の
# バイト列になる。比べた結果を ${log} に足す
url_carries() {
  python3 -c '
import base64, gzip, sys, urllib.parse
url = open(sys.argv[1], encoding="utf-8").read().strip()
want = open(sys.argv[2], "rb").read()
head = "https://pollenjp.github.io/arch-diagram-editor/?lang=ja#load="
if not url.startswith(head):
    sys.exit("URL が " + head + " で始まらない: " + url[:120])
payload = urllib.parse.urlsplit(url).fragment[len("load="):]
payload += "=" * (-len(payload) % 4)
if gzip.decompress(base64.urlsafe_b64decode(payload)) != want:
    sys.exit("payload を戻した中身が図の JSON と違う")
' "$1" "$2" >>"${log}" 2>&1 </dev/null
}

echo "## 写しの unittest (scripts/test_*.py)"

check "python3 -m unittest discover -s scripts が通る" unittest_passes

echo "## open.sh が、python3 も jq も無いと repo の nix/ の devShell へ入り直す"

if command -v nix &>/dev/null; then
  # 架空の小さな図 (保存先の外に置くので、open.sh は stderr に注意を出す。終了コードは変えない)
  diagram=${work}/fallback-check.json
  cat >"${diagram}" <<'JSON'
{
  "editor": { "name": "arch-diagram-editor", "url": "https://github.com/pollenjp/arch-diagram-editor", "license": "MIT" },
  "id": "fallback-check",
  "title": "架空の図",
  "nodes": [
    { "id": "web", "label": "web", "kind": "service" },
    { "id": "db", "label": "database", "kind": "db" }
  ],
  "edges": [["web", "db", "SQL"]]
}
JSON
  url_file=${work}/fallback-url.txt
  check "python3 と jq の無い PATH でも、open.sh --print が URL を出す (nix/ の devShell へ入り直す)" \
    open_sh_without_python3_or_jq "${diagram}" "${url_file}"
  check "出した URL が #load= の形で、戻すと図の JSON になる" url_carries "${url_file}" "${diagram}"
else
  echo "skip  nix が無いので、open.sh の nix/ への入り直しは確かめない"
fi

echo "${passed} passed, ${failed} failed"
((failed == 0))
