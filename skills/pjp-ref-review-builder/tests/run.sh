#!/usr/bin/env bash
# shellcheck shell=bash
#
# skill pjp-ref-review-builder の雛形の script (assets/review-skill/scripts/ の cmd/pr_gate・cmd/check_ifchange) を、
# 一時的な git の repo で確かめ、skill の文書 (SKILL.md・references/) が雛形と字で合っているかを見る (docs_test.go)。
#
#   bash skills/pjp-ref-review-builder/tests/run.sh [<雛形の review-skill のディレクトリ>]
#
# 試験は Go の単体テスト (tests/*_test.go。標準ライブラリだけ) で、git を使う。雛形でないディレクトリ (SKILL.md.tmpl の
# 無い、repo に写した skill) を渡すと、雛形と比べる試験は飛ばす。go か git が PATH に無ければ、repo の mise.toml と
# nix/ の devShell に 1 回だけ入り直す。

set -eu -o pipefail

here=$(cd -- "$(dirname -- "$0")" &>/dev/null && pwd -P)
repo_root=$(cd -- "${here}/../../.." &>/dev/null && pwd -P)

if ! command -v git &>/dev/null; then
  if [[ -z ${REF_REVIEW_TEST_NIX_REEXEC:-} ]] && command -v nix &>/dev/null; then
    export REF_REVIEW_TEST_NIX_REEXEC=1
    exec nix develop "path:${repo_root}/nix" --command bash "$0" "$@"
  fi
fi

if ! command -v go &>/dev/null; then
  if [[ -z ${REF_REVIEW_TEST_MISE_REEXEC:-} ]] && command -v mise &>/dev/null; then
    export REF_REVIEW_TEST_MISE_REEXEC=1
    exec mise exec -C "${repo_root}" -- bash "$0" "$@"
  fi
  if [[ -z ${REF_REVIEW_TEST_NIX_REEXEC:-} ]] && command -v nix &>/dev/null; then
    export REF_REVIEW_TEST_NIX_REEXEC=1
    exec nix develop "path:${repo_root}/nix" --command bash "$0" "$@"
  fi
  echo "go と git が要ります (mise と nix があれば自動で入り直します)" >&2
  exit 1
fi

skeleton=${1:-${here}/../assets/review-skill}
# 相対パスで渡されても、作業ディレクトリによらず読めるように絶対パスにする
skeleton=$(cd -- "${skeleton}" &>/dev/null && pwd -P) || {
  echo "雛形のディレクトリがありません: ${1:-}" >&2
  exit 1
}
export REF_REVIEW_SKELETON=${skeleton}

go version
CGO_ENABLED=0 go -C "${here}" test -v ./...
