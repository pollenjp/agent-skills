# GitHub の PR を gh で merge する

`<R>` は `OWNER/REPO` (GitHub Enterprise は `HOST/OWNER/REPO`)、`<PR>` は番号か URL。どのコマンドも `--repo <R>` を
付け、手元の checkout を前提にしない。

## 読む

```sh
gh pr view <PR> --repo <R> \
  --json number,url,title,state,isDraft,baseRefName,headRefName,headRefOid,mergeable,mergeStateStatus,reviewDecision
gh pr checks <PR> --repo <R> --json name,bucket,link,workflow   # bucket: pass・fail・pending・skipping・cancel
gh repo view <R> \
  --json squashMergeAllowed,mergeCommitAllowed,rebaseMergeAllowed,viewerDefaultMergeMethod,deleteBranchOnMerge
```

## 状態の読み方 (`mergeStateStatus`)

`state` が `OPEN` のときに見る。`MERGED` ならもう merge されている。`CLOSED` は止める。

| `mergeStateStatus` | わけ | すること |
| --- | --- | --- |
| `CLEAN` | 条件を満たす | merge する |
| `HAS_HOOKS` | 条件を満たす (GitHub Enterprise の pre-receive hook がある) | merge する |
| `UNSTABLE` | merge できるが、必須でない check が通っていない | `gh pr checks` で、`pending` なら待つ。`fail`・`cancel` なら止め、落ちた check を出して聞く |
| `BLOCKED` | 必須の check・必須のレビュー・branch の保護のどれかが足りない | `gh pr checks` に `pending` があれば待つ。`fail`・`cancel` があれば止める。check が済んでも `BLOCKED` なら、`reviewDecision` (`REVIEW_REQUIRED`・`CHANGES_REQUESTED`) か branch の保護 (署名・会話の解決など) なので止める |
| `BEHIND` | base より遅れていて、branch の保護が最新を求める | 止めて聞く。承認されたら `gh pr update-branch <PR> --repo <R>` を打ち、CI を待つ |
| `DIRTY` | 衝突 | 止める |
| `DRAFT` | draft | 止める |
| `UNKNOWN` | GitHub が計算中 (push の直後など) | 数秒おいて読み直す。3 回ほど読んでも `UNKNOWN` なら止める |

`mergeable` が `CONFLICTING` なら衝突、`UNKNOWN` なら計算中 (読み直す)。

## CI を待つ

```sh
gh pr checks <PR> --repo <R> --watch --fail-fast --interval 30
```

済んだら `gh pr view` で読み直し、上の表で決め直す。check が 1 つも無い repo (CI の無い repo) では、`gh pr checks` は
`no checks reported` で終わる。待たずに `mergeStateStatus` で決める。

## merge する

方式は `--squash`・`--merge`・`--rebase` のどれか (SKILL.md の 5.)。許されているかは `gh repo view` の
`squashMergeAllowed`・`mergeCommitAllowed`・`rebaseMergeAllowed` で、`viewerDefaultMergeMethod` は `SQUASH`・`MERGE`・
`REBASE` のどれか。

```sh
gh pr merge <PR> --repo <R> --squash --match-head-commit <headRefOid>
```

- `--match-head-commit` には、読んだときの `headRefOid` を渡す。その後に push があれば断られる
- head の branch を消すのは、ユーザーが頼み、`deleteBranchOnMerge` が `false` のときだけ `--delete-branch` を足す。
  `--repo` を付けていれば、gh は remote の branch だけを消し、手元の branch に触らない
- merge queue を求める branch では、gh は PR を queue に入れる (方式の flag は要らない)。必須の check がまだなら
  auto-merge にするので、そうなる前に check を待つ
- auto-merge はユーザーが頼んだときだけ `--auto` を付ける

## merge の後

```sh
gh pr view <PR> --repo <R> --json state,mergedAt,mergeCommit,headRefName --jq '{state, mergedAt, sha: .mergeCommit.oid, headRefName}'
```

`state` が `MERGED` なら済み。queue・auto-merge で `OPEN` のままなら、merged になるまで間をおいて読み直すか、待っていると
伝える。head の branch が消えたかは `gh api repos/<R>/branches/<headRefName>` (消えていれば 404)。
