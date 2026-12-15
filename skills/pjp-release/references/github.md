# GitHub の repo の release を gh と git で進める

`<R>` は `OWNER/REPO` (GitHub Enterprise は `HOST/OWNER/REPO`)、`<tag>` は出す版の tag、`<prev>` は前の版の tag、`<sha>` は
tag を打つ commit (40 字)、`<default>` は既定の branch。`gh` には `--repo <R>` を付ける。`git` は、その repo の clone (cwd・
子の worktree など) で打ち、branch を切り替えない (`fetch` と tag の操作だけ)。

## 見分ける (SKILL.md の 1. と 2.)

```sh
gh repo view <R> --json defaultBranchRef --jq .defaultBranchRef.name
ls .github/workflows/
grep -nE 'tags:|release:|workflow_dispatch|gh release|action-gh-release|goreleaser|release-please|changesets/action|semantic-release|npm publish|cargo publish|gh-action-pypi-publish' .github/workflows/*.y*ml
gh release list --repo <R> --limit 5 --json tagName,isDraft,isPrerelease,publishedAt
git ls-remote --tags --refs --sort=-v:refname origin | head
```

- grep に当たった workflow は、`on:` と job を読んで型を決める (`tags:` は `push:` の下か、`release:` は trigger か step か)
- 手元の clone が古いことがあるので、workflow は既定の branch の先で読む (`git fetch origin <default>` の後に
  `git show origin/<default>:.github/workflows/<file>`)

## 版と入る変更 (SKILL.md の 3. と 4.)

```sh
git fetch origin <default> --tags
git describe --tags --abbrev=0 origin/<default>                 # 前の版の tag (<prev>)
git log --oneline <prev>..origin/<default>
gh api repos/<R>/releases/generate-notes -f tag_name=<tag> -f target_commitish=<default> -f previous_tag_name=<prev> --jq .body
git cat-file -t <prev>                                          # tag なら annotated、commit なら lightweight
```

- `generate-notes` は Release を作らずに、GitHub が作る notes (入る PR の一覧) を返す。問いと版の案に使う
- monorepo で tag が package ごとなら、`git describe --match '<pkg>@*'` のように形で絞る

## 出す前の確かめ (SKILL.md の 5.)

### tag を打つ commit

```sh
git fetch origin <default> --tags
sha=$(git rev-parse origin/<default>)                          # 既定は既定の branch の先
git merge-base --is-ancestor <merge した PR の merge commit> "$sha" && echo 含む
git merge-base --is-ancestor "$sha" origin/<default> && echo 既定の branch の上
gh api repos/<R>/commits/"$sha"/check-runs --jq '.check_runs[] | {name, status, conclusion}'
gh api repos/<R>/commits/"$sha"/status --jq .state             # commit status (古い形の CI)
```

- check run の `conclusion` が `success`・`skipped`・`neutral` 以外 (`failure`・`cancelled`・`timed_out`) なら止める。
  `status` が `completed` でないものがあれば待つ
- merge の後に別の PR が merge されて先が進んでいたら、その commit も入ることを問いか 6. の 1 行に書く

### 同じ名前の tag・Release

```sh
git ls-remote --tags origin "refs/tags/<tag>"                  # 何も出なければ無い
gh release view <tag> --repo <R> --json url 2>&1               # release not found なら無い
```

### tag の保護と署名

```sh
gh api repos/<R>/rulesets --jq '.[] | select(.target == "tag") | {id, name, enforcement}'
gh api repos/<R>/rulesets/<id> --jq '{conditions, rules: [.rules[].type], bypass_actors}'
git config --get tag.gpgSign
git tag -v <prev>                                              # 前の tag が署名されているか (annotated のとき)
gh api repos/<R>/immutable-releases --jq .enabled
```

- rule の `required_signatures` があれば署名した tag (`git tag -s`) を打つ。`creation`・`update`・`deletion` があれば、自分が
  bypass できるかで tag を作れるかが決まる (作れなければ止めて伝える)

### release の workflow

tag の push で走るのは、tag を打つ commit の版の workflow。

```sh
git show "$sha":.github/workflows/<file>
git diff <prev> "$sha" -- .github/workflows/                    # 前の版からの workflow の変更
gh api repos/<R>/actions/permissions/workflow --jq .default_workflow_permissions
git show "$sha":.github/workflows/<file> | grep -nE 'uses: [^ ]+@' | grep -vE '@[0-9a-f]{40}( |$)'   # SHA で pin していない action
git show "$sha":.github/workflows/<file> | grep -noE 'secrets\.[A-Za-z0-9_]+' | sort -u          # 使う secret の名前
gh secret list --repo <R>                                       # 名前と更新日だけ。値は出ない
gh api repos/<R>/environments --jq '.environments[] | {name, protection_rules: [.protection_rules[].type]}'
```

見ること:

- `permissions:` が workflow の頭で狭く (`contents: read` など)、書き込み (`contents: write`・`packages: write`・
  `id-token: write`・`attestations: write`) は要る job にだけある。`permissions:` が無ければ、repo の既定
  (`default_workflow_permissions`) が `read` か
- trigger が型に合う。release の workflow が `pull_request_target` で動き、PR の head を checkout していない
- 外の action (`actions/` と repo の中の `./` のほか) が 40 字の commit の SHA で pin されている (`@v4` のような tag は、
  tag を動かされると中身が替わる)
- 使う secret が repo か environment にある (名前で照らす)。`GITHUB_TOKEN` は作らなくてよい。registry に長命の token で
  出しているなら、trusted publishing (OIDC) を勧める
- `${{ github.event.* }}` の値 (tag の名前・PR の題など) を `run:` に直に埋めていない (環境変数に入れてから使う)

### 依存

```sh
git diff --stat <prev> "$sha" -- '*.lock' '*lock.json' '*lock.yaml' 'go.sum' 'flake.lock'
gh api repos/<R>/dependabot/alerts --jq '[.[] | select(.state == "open")] | length'   # 無効な repo では 403・404
```

- lock の差分で足した・上げた依存の版が、公開から猶予をおいた版か (skill の一覧に `pjp-dep-release-age` があれば、その決まり)

## 外へ出す (SKILL.md の 6.)

### tag で出る型・tag だけの型

```sh
git tag -a <tag> "$sha" -m "<tag>"          # 前の tag が lightweight なら -a と -m を外す。署名が要るなら -s
git push origin "refs/tags/<tag>"
```

### 手で出す型

```sh
gh release create <tag> --repo <R> --target "$sha" --draft --title "<tag>" --generate-notes [<成果物>…]
gh release edit <tag> --repo <R> --draft=false   # 7. の確かめが通ってから公開する
```

- 先に tag を push してあれば、`--target` の代わりに `--verify-tag` を付ける (無い tag を作らない)
- immutable releases が有効なら、成果物は下書きのうちに全部上げる (公開の後は足せない)

### release PR で出る型

```sh
gh pr list --repo <R> --state open --label 'autorelease: pending' --json number,title,url,author   # release-please
gh pr list --repo <R> --state open --search 'Version Packages in:title' --json number,title,url,author   # changesets
gh pr diff <PR> --repo <R> --name-only
```

- `author` が bot (`app/…`) で、変更が版のファイルと CHANGELOG だけかを見る。merge は `pjp-merge-pr` の `references/github.md`
  の「読む」「状態の読み方」「merge する」と同じ形で打つ (方式は repo の決まり)
- merge の後に bot が tag と Release を作る。下の「待って確かめる」へ

### workflow を手で起こす型

```sh
gh workflow run <file> --repo <R> --ref <default> [-f <入力>=<値>…]
gh run list --repo <R> --workflow <file> --event workflow_dispatch --limit 1 --json databaseId,url,headSha,status
```

- 入力の名前と値は workflow の `workflow_dispatch.inputs` を読んで決める。起こした run の `headSha` が 5. の commit かを見る

## 待って確かめる (SKILL.md の 7.)

```sh
gh run list --repo <R> --commit "$sha" --event push --json databaseId,workflowName,headBranch,status,conclusion,url \
  --jq '.[] | select(.headBranch == "<tag>")'
gh run watch <databaseId> --repo <R> --exit-status --interval 30
gh run view <databaseId> --repo <R> --log-failed                # 落ちたとき
```

- push の直後は run がまだ出ないことがある。数十秒おいて読み直す。release PR の型は、merge の commit の push で走る run を待つ

### Release と tag

```sh
gh release view <tag> --repo <R> \
  --json url,tagName,isDraft,isPrerelease,isImmutable,targetCommitish,assets \
  --jq '{url, tagName, isDraft, isPrerelease, isImmutable, targetCommitish, assets: [.assets[] | {name, size, state, digest}]}'
git ls-remote --tags origin "refs/tags/<tag>"                  # annotated なら ^{} の行の SHA が "$sha"
gh release view <prev> --repo <R> --json assets --jq '[.assets[].name]'   # 前の版の成果物の並び
```

### 成果物と sha256

成果物は scratchpad などの空のディレクトリへ落とし、実行しない。

```sh
dir=<空のディレクトリ>
gh release download <tag> --repo <R> --dir "$dir"
(cd "$dir" && sha256sum --check --ignore-missing <checksums のファイル>)
sha256sum "$dir"/*                                              # assets[].digest (sha256:…) と照らす
gh attestation verify "$dir"/<成果物> --repo <R>                 # workflow が attestation を作る repo だけ
```

- checksums のファイルが無い repo は、API の `digest` と落とした成果物の sha256 を照らすだけにし、報告に「checksums のファイルが
  無い」と書く

### registry に出す型

registry に版が出たかを見る (`npm view <pkg>@<版> version`・`https://pypi.org/pypi/<pkg>/<版>/json`・crates.io の版のページ・
image の tag の digest)。
