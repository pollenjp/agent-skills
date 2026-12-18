---
name: pjp-gh-pr-create
description: >-
  GitHub に PR (pull request) を作るときに読む。作った PR の Assignees に既定のユーザー
  (環境変数 PJP_PR_ASSIGNEE、未設定なら gh で認証しているユーザー) を付けて確かめる手順 (この skill の既定)。
  gh pr create (gh pr new) を打つ前、gh api で PR を作るとき (POST /repos/OWNER/REPO/pulls)、
  「PR を出して」「PR にして」「push して PR まで」と頼まれたときに使う。
  ほかの skill や command (superpowers の finishing-a-development-branch・commit-push-pr など) の手順の途中で
  PR を作るとき、ほかの agent に任された子の会話や subagent として PR を出すとき、draft の PR を作るときも、作る前に読む
---

# pjp-gh-pr-create

GitHub に PR を作ったら、既定のユーザーを Assignees に付ける。この skill を入れた人の既定として扱い、
付ける前に確認を取らない。

付けるユーザーは次の順で決める:

1. **ユーザーがこの会話で指定した assignee** — 指定があればそれを最優先する
2. **環境変数 `PJP_PR_ASSIGNEE`** — 空でない値が設定されていれば、その値 (GitHub のユーザー login。例: `alice`) を使う
3. **`@me`** — `PJP_PR_ASSIGNEE` が未設定または空のときの既定。`gh` が今の認証のユーザーの login に置き換える

`@me` は `gh` の認証 (`gh auth status`・`GH_TOKEN`・`gh auth switch`) で決まるアカウントになる。
作業用マシンで別アカウント (自動化用サブアカウント等) で `gh` 認証する運用では、ホスト側で `PJP_PR_ASSIGNEE` に
本アカウントの login を設定しておけば、認証アカウントではなくそのユーザーを既定の Assignee にできる。

## 手順

1. `gh pr create` に `--assignee` (`-a` でもよい) を足す。ユーザーが別の assignee を指定していなければ、
   `PJP_PR_ASSIGNEE` が空でないときはその値、未設定・空なら `@me` を渡す

   ```sh
   gh pr create --assignee "${PJP_PR_ASSIGNEE:-@me}" --title "…" --body "…"
   ```

2. 作った PR の Assignees に、期待する login が入っているかを確かめる (`<PR>` は `gh pr create` が出した URL。
   番号・branch 名でもよい)。`PJP_PR_ASSIGNEE` が未設定・空 (または `@me`) で `@me` を使ったときは
   `gh api user --jq .login`、`PJP_PR_ASSIGNEE` に値が設定されているときはその値が入っているかを確かめる
   (ユーザーが別の assignee を指定したときは、その指定した login を確かめる)

   ```sh
   if [ -n "${PJP_PR_ASSIGNEE:-}" ] && [ "${PJP_PR_ASSIGNEE}" != "@me" ]; then
     printf '%s\n' "${PJP_PR_ASSIGNEE}"
   else
     gh api user --jq .login
   fi
   gh pr view <PR> --json assignees --jq '[.assignees[].login]'   # 期待する login が入っていればよい
   ```

3. 入っていなければ付けて、2 で確かめ直す。入らないのは、`--assignee` を付け忘れた・`gh api`
   (`POST /repos/OWNER/REPO/pulls` は assignee を受けない) や別の道具で作った・`gh pr create` が既存の PR を
   返した (`a pull request for branch … already exists`。既存の PR には `--assignee` も効かない) とき
   (ユーザーが別の assignee を指定していれば、その値を使う)

   ```sh
   gh pr edit <PR> --add-assignee "${PJP_PR_ASSIGNEE:-@me}"
   ```

4. PR を報告するときに、Assignees に付けたユーザー (login) を添える

[pollenjp/dotfiles](https://github.com/pollenjp/dotfiles) の hook (`pr-assignee-nudge.sh`) を入れている環境では、
`gh pr create` が assignee を指定せずに PR を作ったときなどに、hook が 2・3 の確かめと追加をするよう知らせてくる。

## 失敗したとき

| 出たもの | 起きたこと | すること |
| --- | --- | --- |
| PR の URL のあとに `pull request update failed: …` (終了コード 1) | PR は出来ている。assignee を付ける段で落ちた (権限不足・`PJP_PR_ASSIGNEE` に指定したユーザーが存在しない、またはその repo で割り当て対象外など) | 作り直さない。2 で確かめ、入っていなければ 3 の `gh pr edit` を 1 回試す。それでも落ちたら下の「認証と設定の失敗」 |
| PR の URL が出ずに `could not assign user: …` やユーザー未検出のエラー | PR は出来ていない。actor の API が無い host (古い GHES など) や、指定したユーザー (`PJP_PR_ASSIGNEE` 等) の解決に失敗した | まず指定した値 (`PJP_PR_ASSIGNEE` など) を確かめる。解決できない・API の制約なら `--assignee` を外して作り、付けられなかったことをエラーの文とともに伝える |
| `gh pr edit` が権限エラーやユーザー未検出で落ちた・付けても Assignees に入らない | その repo で assignee を付ける権限が無い (他人の repo に fork から出す PR など)、または指定したユーザーが存在しない・その repo で割り当てできない | 下の「認証と設定の失敗」 |

## 認証と設定の失敗

通常の `gh` の認証 (`gh auth login` の OAuth トークンや十分な権限を持つ PAT) で足りる。PR に assignee を付けられるのは、
`gh` で認証しているアカウントがその repo で triage 以上の権限を持つときなので、自分の repo・書き込める repo なら付く。
また、Assignees に指定できるのは、その repo で割り当て可能なユーザー (owner・collaborator・組織メンバー・PR の作成者など) に限られる。

付けられないとき (権限不足のほか、`PJP_PR_ASSIGNEE` の値が存在しないユーザーや割り当て対象外のユーザーだったときを含む)、
次の 2 つはしない:

- 別の認証に切り替えて回り込まない (`gh auth switch`・`gh auth refresh`・`GH_TOKEN` を外す・別のトークンを使う、のどれもしない)
- 勝手に `@me` や別のユーザーへ差し替えて付け直さない (`PJP_PR_ASSIGNEE` やユーザー指定の誤りに気づけなくなる)

PR は出来たこと・assignee は付いていないこと・指定した値とエラーの文をユーザーに伝える。

## 対象外

- 前からある PR にまとめて assignee を付ける・issue に付ける (頼まれたときだけ)
