#!/usr/bin/env bash
# shellcheck shell=bash
#
# この repo の試験をまとめて流す。CI (.github/workflows/test.yml) と同じものを手元で流す。
#
#   scripts/test.sh            render・検査の試験と、軽い skill の試験 (drawio-export.sh・pjp-ref-review-builder の雛形の
#                              script と、その文書が雛形と合っているか・pjp-release と pjp-merge-pr が互いの節を指す字・
#                              pjp-diagram-architecture-editor の写しの unittest と、open.sh が nix/ の devShell に入り直すこと)
#   scripts/test.sh --d3js     それに加えて skills/pjp-d3js/tests/run.sh (初回は node_modules・resvg・フォントを
#                              取るので数分かかる。CI は別の job で流す)
#   scripts/test.sh --diff-anim
#                              それに加えて skills/pjp-diagram-diff-anim/tests/run.sh (初回は PlantUML と JDK・graphviz・
#                              ffmpeg・フォントを取るので数分かかる。CI は別の job で流す)。--d3js と並べてもよい
#
# 1 つ落ちても残りを流し、最後にまとめて exit 1。

set -eu -o pipefail

# shellcheck source=lib/common.sh
source "$(dirname -- "${BASH_SOURCE[0]}")/lib/common.sh"

with_d3js=0
with_diff_anim=0
for arg in "$@"; do
  case ${arg} in
    --d3js) with_d3js=1 ;;
    --diff-anim) with_diff_anim=1 ;;
    -h | --help)
      sed -n '2,/^$/s/^# \{0,1\}//p' "$0"
      exit 0
      ;;
    *) die "知らない引数: ${arg}" ;;
  esac
done

cd -- "${repo_root}"

failed=()
run() {
  local label=$1
  shift
  printf '\n==> %s\n' "${label}"
  if ! "$@"; then
    failed+=("${label}")
  fi
}

run "render-plugin.sh・check-plugin.sh" bash scripts/test-render-plugin.sh
run "publish-dist.sh" bash scripts/test-publish-dist.sh
run "pjp-drawio の drawio-export.sh" bash skills/pjp-drawio/tests/drawio-export.test.sh
run "pjp-ref-review-builder の雛形の script と文書" bash skills/pjp-ref-review-builder/tests/run.sh
run "pjp-release と pjp-merge-pr の節の参照" bash skills/pjp-release/tests/test_docs.sh
run "pjp-diagram-architecture-editor の open.sh・recover_from_chrome.py" skills/pjp-diagram-architecture-editor/tests/run.sh
if ((with_d3js)); then
  run "pjp-d3js の d3js-export.sh・d3js-vendor.sh" skills/pjp-d3js/tests/run.sh
fi
if ((with_diff_anim)); then
  run "pjp-diagram-diff-anim の test.mjs・anim-one.sh" skills/pjp-diagram-diff-anim/tests/run.sh
fi

if ((${#failed[@]} > 0)); then
  printf '\n!! 落ちた試験: %s\n' "${failed[*]}" >&2
  exit 1
fi
printf '\n試験: どれも通る\n'
