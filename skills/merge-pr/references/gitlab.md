# GitLab の MR を glab で merge する

`<R>` は `GROUP/PROJECT` (入れ子の group は `GROUP/SUB/PROJECT`)。gitlab.com のほかのホストは、`<R>` に project の
URL (`https://gitlab.example.com/GROUP/PROJECT`) を渡す。`<IID>` は MR の番号 (`!34` の 34)。どのコマンドも
`--repo <R>` を付け、手元の checkout を前提にしない。

## 読む

```sh
glab mr view <IID> --repo <R> --output json \
  --jq '{iid, web_url, title, state, draft, source_branch, target_branch, sha, has_conflicts, detailed_merge_status,
         squash, force_remove_source_branch, pipeline: .head_pipeline.status}'
glab repo view <R> --output json \
  --jq '{merge_method, squash_option, remove_source_branch_after_merge, only_allow_merge_if_pipeline_succeeds}'
```

`--jq` の欄が null で出るなら (GitLab や glab の版で欄の名前が違う)、`--jq` を外して全部を読む。

## 状態の読み方 (`detailed_merge_status`)

`state` が `opened` のときに見る。`merged` ならもう merge されている。`closed` は止める。

| `detailed_merge_status` | すること |
| --- | --- |
| `mergeable` | merge する |
| `ci_still_running`・`checking`・`unchecked`・`approvals_syncing` | 待つ。済んだら読み直して決め直す |
| `ci_must_pass` | pipeline が落ちた・走っていない。止め、pipeline の URL を出す |
| `conflict` | 止める |
| `draft_status` | 止める |
| `not_approved`・`requested_changes` | 止める |
| `discussions_not_resolved` | 止める |
| `need_rebase` | 止めて聞く。承認されたら `glab mr rebase <IID> --repo <R>` を打ち、pipeline を待つ |
| `not_open` | `state` を見直す |
| ほか (`blocked_status`・`external_status_checks`・`jira_association_missing` など) | 止め、その値をわけとして出す |

`detailed_merge_status` が `mergeable` でも `pipeline` が `failed`・`canceled` なら止める (project が pipeline の成功を
求めていないときに起きる)。

## CI (pipeline) を待つ

```sh
glab ci status --repo <R> --branch <source_branch> --wait
```

済んだら `glab mr view` で読み直し、上の表で決め直す。

## merge する

project の `merge_method` (`merge`・`rebase_merge`・`ff`) は project で決まっていて、merge のときに選べない。選ぶのは
squash だけ:

| `squash_option` | squash |
| --- | --- |
| `always` | する (`--squash` を付ける。付けなくても GitLab がする) |
| `never` | しない |
| `default_on`・`default_off` | MR の `squash` の値に従う (ユーザーが方式を言えばそれ) |

```sh
glab mr merge <IID> --repo <R> --yes --auto-merge=false --sha <sha> [--squash]
```

- `--auto-merge` は glab の既定で `true` で、pipeline が走っている間に打つと auto-merge になる。確かめてから merge するので
  `--auto-merge=false` を付ける。auto-merge はユーザーが頼んだときだけ外す
- `--sha` には、読んだときの `sha` を渡す。その後に push があれば断られる
- `--yes` で確認の問いを飛ばす (打ったことが承認)
- source の branch を消すのは、ユーザーが頼み、MR の `force_remove_source_branch` も project の
  `remove_source_branch_after_merge` も消さない設定のときだけ `--remove-source-branch` を足す。消えるのは remote の
  branch だけ

## merge の後

```sh
glab mr view <IID> --repo <R> --output json --jq '{state, merged_at, merge_commit_sha, squash_commit_sha, source_branch}'
```

`state` が `merged` なら済み。merge の commit は `merge_commit_sha` (squash した MR は `squash_commit_sha` も)。
`ff` の project は merge の commit を作らないので、`merge_commit_sha` が空なら target の branch の先頭 (`sha` と同じ) を
報告する。
