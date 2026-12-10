#!/usr/bin/env bash
# shellcheck shell=bash
#
# skill pjp-ref-review-builder の雛形の script (assets/review-skill/scripts/ の pr_gate.py・check_ifchange.py) を、一時的な
# git の repo で確かめ、skill の文書 (SKILL.md・references/) が雛形と字で合っているかを見る (test_docs.py)。
#
#   bash skills/pjp-ref-review-builder/tests/run.sh [<雛形の review-skill のディレクトリ>]
#
# 試験は python3 の unittest (tests/test_*.py。標準ライブラリだけ) で、git を使う。雛形でないディレクトリ (SKILL.md.tmpl の
# 無い、repo に写した skill) を渡すと、雛形と比べる試験は飛ばす。python3 か git が PATH に無く nix があれば、repo の nix/ の
# devShell に path: で入り直す。

set -eu -o pipefail

here=$(cd -- "$(dirname -- "$0")" &>/dev/null && pwd -P)
repo_root=$(cd -- "${here}/../../.." &>/dev/null && pwd -P)

if ! command -v python3 &>/dev/null || ! command -v git &>/dev/null; then
  if [[ -z ${REF_REVIEW_TEST_REEXEC:-} ]] && command -v nix &>/dev/null; then
    export REF_REVIEW_TEST_REEXEC=1
    exec nix develop "path:${repo_root}/nix" --command bash "$0" "$@"
  fi
  echo "python3 と git が要ります (nix があれば repo の nix/ の devShell に入り直します)" >&2
  exit 1
fi

skeleton=${1:-${here}/../assets/review-skill}
# 相対パスで渡されても、作業ディレクトリによらず読めるように絶対パスにする
skeleton=$(cd -- "${skeleton}" &>/dev/null && pwd -P) || {
  echo "雛形のディレクトリがありません: ${1:-}" >&2
  exit 1
}
export REF_REVIEW_SKELETON=${skeleton}
# 試験のディレクトリに __pycache__ を作らない
export PYTHONDONTWRITEBYTECODE=1

python3 --version
python3 -m unittest discover -s "${here}" -p 'test_*.py' -v
