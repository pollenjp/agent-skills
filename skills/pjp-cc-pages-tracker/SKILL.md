---
name: pjp-cc-pages-tracker
description: >-
  外部のタスク管理が無い環境で、会話の進捗・決定事項・調査結果・設計メモ・PR や
  関連リンクを cc-pages に残して管理するときに使う。会話開始時 (依頼が分かった時点)・
  方針決定時・ユーザーの確認やレビュー待ち・PR 作成時・会話終了時に状況板 (cc-pages status)
  を更新し、決定・調査・設計・まとめをページ (cc-pages new) に、PR・issue・参照 URL・
  関連セッションをリンク (cc-pages link) に残す。「cc-pages でタスク管理して」
  「進捗や決定を cc-pages に残して」「過去の作業を cc-pages で確認して」と言われたときにも読む。
---

# pjp-cc-pages-tracker

外部のタスク管理が無い環境で、ローカル Web ビューア [`cc-pages`](https://github.com/pollenjp/cc-pages) を会話単位の簡易タスク管理・知見ログとして使う。1 つの会話 (セッション) に「状況板 (`status`)・ページ (`new`)・リンク (`link`)」を束ね、進捗・決定事項・関連 URL をブラウザから一覧できるようにする。

`pjp-cc-page` (または `cc-page`) が個別の長い応答を HTML ページに書き出す役目なのに対し、この skill は会話全体の進捗管理と知見・リンクの蓄積を担う。`pjp-cc-page` を併用するときは、ページの本文・図・stdout の返し方は `pjp-cc-page` に従う。

## 前提と退行規則

- **`command -v cc-pages` が空、または環境変数 `CC_PAGES_DISABLE` が設定されているときは使わない。** 記録できないことを理由に作業や回答を止めず、通常どおり進める
- **別の場所を探さない。** `PATH` に無いのは障害ではなく、その環境で意図的に無効化している合図。`~/go/bin`・`~/.local/bin`・稼働中プロセスのパスなどを探りに行かない
  - 例外: 作業ディレクトリが `cc-pages` リポジトリ自身 (`go.mod` の module が `github.com/pollenjp/cc-pages`) のときだけ、手元でビルドした `./cc-pages` を使ってよい
- **コマンドが失敗しても作業を止めない。** `cc-pages` が古い (`flag provided but not defined` や不明なサブコマンド)・書き込みに失敗したなどの場合も、通常どおり回答と作業を進める
- **別のタスク管理を併用しない。** 外部のチケット管理ツールやその skill を主として使う会話では、ユーザーから明示されない限り二重管理しない

## セッション ID

`status`・`new`・`link` には、会話の最初から最後まで同じ `--session` の値を渡す。

<!-- @agent: claude -->
- `--session` には環境変数 `"$CLAUDE_CODE_SESSION_ID"` を渡す
<!-- @elif-agent: agy -->
- `--session` には、この会話の `"<Conversation ID>"` を渡す
- `cc-pages` の `--session` が受け付ける文字は英数字と `-` のみ (`_`・`/`・空白は不可)。Conversation ID が取得できない場合は、会話の最初に英数字と `-` からなる一意な識別子 (UUID や `YYYYMMDD-<短い語>` など) を 1 つ決め、会話の終わりまで同じ値を使い回す
<!-- @else -->
- `--session` には、この会話の一意なセッション ID (会話 ID / セッション識別子) を渡す
- `cc-pages` の `--session` が受け付ける文字は英数字と `-` のみ (`_`・`/`・空白は不可)。エージェントから会話 ID を取得できない、または使えない文字を含む場合は、会話の最初に英数字と `-` からなる一意な識別子 (UUID や `YYYYMMDD-<短い語>` など) を 1 つ決め、会話の終わりまで同じ値を使い回す
<!-- @end -->

## 1. 会話開始〜往復ごと: 状況板 (`cc-pages status`)

ページを作らない往復も含め、作業の局面が動くたびにセッションの状況板を更新する (最初のページを作る前に打ってよい)。

| タイミング | `--now` に書くこと | `--next` に書くこと |
| --- | --- | --- |
| 会話開始時 (依頼が分かった時点) | 依頼の要約と着手中の内容 | 最初の調査・設計・実装ステップ |
| 方針決定時・ひと区切りついたとき | 決まった方針・現在の到達点 | 次の工程 |
| ユーザー回答・確認・レビュー待ち | `確認待ち: …` や `レビュー待ち: …` を明記 | 回答後の次の一手 |
| PR 作成時 | PR 作成済み・レビューや CI 待ちの状況 | レビュー対応や merge 後の確認 |
| 完了時 | `完了: <結論>` | 省く |

<!-- @agent: claude -->
```sh
cc-pages status --session "$CLAUDE_CODE_SESSION_ID" \
  --now "確認待ち: キャッシュ方式を案 A と案 B で比較中" \
  --now "既存コードの呼び出し元を洗い出し済み" \
  --next "方針決定後に実装とテストを進める" \
  --next "PR を作成してリンクを登録する"
```

完了時は `--next` を省く:

```sh
cc-pages status --session "$CLAUDE_CODE_SESSION_ID" \
  --now "完了: 案 A でキャッシュ実装とテストを完了し PR を作成した"
```
<!-- @elif-agent: agy -->
```sh
cc-pages status --session "<Conversation ID>" \
  --now "確認待ち: キャッシュ方式を案 A と案 B で比較中" \
  --now "既存コードの呼び出し元を洗い出し済み" \
  --next "方針決定後に実装とテストを進める" \
  --next "PR を作成してリンクを登録する"
```

完了時は `--next` を省く:

```sh
cc-pages status --session "<Conversation ID>" \
  --now "完了: 案 A でキャッシュ実装とテストを完了し PR を作成した"
```
<!-- @else -->
```sh
cc-pages status --session "<この会話の一意なセッション ID>" \
  --now "確認待ち: キャッシュ方式を案 A と案 B で比較中" \
  --now "既存コードの呼び出し元を洗い出し済み" \
  --next "方針決定後に実装とテストを進める" \
  --next "PR を作成してリンクを登録する"
```

完了時は `--next` を省く:

```sh
cc-pages status --session "<この会話の一意なセッション ID>" \
  --now "完了: 案 A でキャッシュ実装とテストを完了し PR を作成した"
```
<!-- @end -->

- **全置換。** 前回の内容は引き継がれない。まだ有効な項目も含めて毎回すべて書き直す
- **`--now` は 1〜3 件、`--next` は 0〜5 件。** どちらか 1 つは必須。各項目は短い 1 文にし、**末尾に `。` を付けない**
- 戻り値は `{"url":"http://localhost:7777/p/<日付>-<先頭>/"}` の JSON。ページを作った往復ではページの URL を返し、通常の往復では毎回このトップページ URL を stdout に出さなくてよい (一覧や進捗の URL を求められたとき・区切りや完了時に必要に応じて案内する)

## 2. 決定・調査・設計・完了まとめ: ページ (`cc-pages new`)

方針決定・調査結果・設計メモ・複数案の比較・動きが必要な説明 (`--mode standalone`)・会話終了時のまとめをページに残す。

<!-- @agent: claude -->
```sh
cc-pages new --session "$CLAUDE_CODE_SESSION_ID" \
  --title "キャッシュ方式の比較と決定" \
  --summary "案 A と案 B を比較し、運用負荷の低い案 A を採用した" \
  --tag 決定 \
  --tag 設計 \
  --prompt "キャッシュ導入の方針を決めたい"
```
<!-- @elif-agent: agy -->
```sh
cc-pages new --session "<Conversation ID>" \
  --title "キャッシュ方式の比較と決定" \
  --summary "案 A と案 B を比較し、運用負荷の低い案 A を採用した" \
  --tag 決定 \
  --tag 設計 \
  --prompt "キャッシュ導入の方針を決めたい"
```
<!-- @else -->
```sh
cc-pages new --session "<この会話の一意なセッション ID>" \
  --title "キャッシュ方式の比較と決定" \
  --summary "案 A と案 B を比較し、運用負荷の低い案 A を採用した" \
  --tag 決定 \
  --tag 設計 \
  --prompt "キャッシュ導入の方針を決めたい"
```
<!-- @end -->

`{"id":"0001","dir":"...","url":"..."}` が返る。返った `dir/index.html` に本文を書く。

| フラグ | 役割 |
| --- | --- |
| `--session` | セッション ID (必須) |
| `--title` | ページのタイトル (必須) |
| `--summary` | 一覧カードとセッションの top ページに出る 1 行 (**省略しない**。検索対象にもなる) |
| `--tag` | タグ (繰り返し指定可。役割タグ `決定`・`調査`・`設計`・`まとめ` や主題の技術名) |
| `--prompt` | 元になったユーザーの依頼を 1 行で (任意。検索対象になる) |
| `--mode` | `fragment` (既定) または `standalone` |

- **本文の書き方**:
  - `pjp-cc-page` (または `cc-page`) skill が手元にあれば、本文の記法・箇条書き・図の作法・stdout の返し方はそれに従う
  - 無ければ、`fragment` では `<body>` の中身だけ (`<!doctype>`・`<html>`・`<head>`・`<body>` は書かない) を短い箇条書き (`<ul>`)・表 (`<table>`)・inline SVG で書く。stdout には結論の短い箇条書き (3 行まで) とページの URL を返す
  - 対話的な図・タブでの案比較・ステップ再生など JS が要るページは `--mode standalone` を付け、完全な HTML 文書として書く (外部オリジンは CSP でブロックされるため自己完結させ、`<a href="../">` の戻り導線を入れる)
- **乱発しない。** yes/no の確認・1 ファイルの小さな修正だけの報告・コマンド出力をそのまま見せれば済む往復では `new` を作らず `status` の更新に留める (ユーザーがページ化を名指しで求めた場合は作る)
- **上書きしない。** 同じ話題を練り直したときも既存ページを上書きせず、新しく `new` で連番ページを作って経緯を残す

## 3. PR・issue・関連 URL の紐づけ (`cc-pages link`)

PR を出したとき、参照した URL・issue・ドキュメント・関連セッションがあるときは、セッションの「リンク」節に登録する。

<!-- @agent: claude -->
```sh
cc-pages link --session "$CLAUDE_CODE_SESSION_ID" \
  --url "https://github.com/OWNER/REPO/pull/42" \
  --label "REPO#42 キャッシュ実装" \
  --group PR
```
<!-- @elif-agent: agy -->
```sh
cc-pages link --session "<Conversation ID>" \
  --url "https://github.com/OWNER/REPO/pull/42" \
  --label "REPO#42 キャッシュ実装" \
  --group PR
```
<!-- @else -->
```sh
cc-pages link --session "<この会話の一意なセッション ID>" \
  --url "https://github.com/OWNER/REPO/pull/42" \
  --label "REPO#42 キャッシュ実装" \
  --group PR
```
<!-- @end -->

| フラグ | 役割 |
| --- | --- |
| `--session` | セッション ID (必須) |
| `--url` | 登録する URL (`http` / `https` の絶対 URL、2048 字まで) |
| `--label` | 表示するラベル (200 字まで。省略時は URL を表示) |
| `--group` | 組の名前 (50 字まで。省略時は `その他`。例: `PR`・`関連`・`子セッション`) |
| `--source` | `assistant` (既定) または `tool` (`tool` のみのリンクは節の末尾に畳まれる) |
| `--at` | リンクが出た時刻 (RFC 3339。省略時は現在時刻) |
| `--stdin` | 標準入力から JSON Lines (`url`・`label`・`group`・`source`・`at`) をまとめて読む (`--url`・`--label`・`--group`・`--source`・`--at` とは併用不可) |

- **`--group` の使い分け**:
  - `PR`: 作成・参照した Pull Request / Merge Request
  - `関連`: 参照した issue・ドキュメント・設計資料・外部記事など
  - `子セッション`: 分割して作業した関連セッションの URL (`/s/<session_id>/` や `/p/<dir>/`)
- **重複しても安全。** 同じ URL は `cc-pages link` が自動で 1 件に統合する (最初に入った `label` と `group` を残し、時刻の範囲と `source` の和だけ更新する)。リンクを自動収集する hook が入っている環境でも二重にならず安全に使える。見やすいラベルや組を残したい URL (PR など) は、自動収集より先に明示登録しておくと整う

## 4. 過去の振り返り

過去の作業・決定事項・PR を振り返りたいときは、ローカルビューアの一覧と検索を案内する。

- **ビューアの URL**: 既定は `http://localhost:7777/` (`CC_PAGES_ADDR` や `~/.config/cc-pages/config.toml` の `addr` で変更している場合はそのアドレス)。一覧の上部からキーワード検索 (`/?q=<語>`) ができる
- **セッションの直リンク**: 特定のセッション ID が分かっているときは `/s/<session_id>/` でそのセッションの top ページ (`/p/<日付>-<先頭>/`) へ飛べる
- **検索される項目**: セッションのタイトル・作業ディレクトリ・ブランチ・状況 (`now` / `next`)・ページのタイトル / 要約 / タグ / 元プロンプト・リンクのラベル / URL。HTML 本文 (`index.html`) の全文検索には未対応のため、後から探したい語は `--title`・`--summary`・`--tag`・`--now`・`--label` に入れておく
- **データ置き場を参照するときの注意**:
  - データは既定で `~/.local/share/cc-pages/sessions/` (Windows は `%USERPROFILE%\.local\share\cc-pages\sessions\`。`CC_PAGES_ROOT` または `~/.config/cc-pages/config.toml` の `root` で変更可能) の下にセッション単位で置かれ、`session.json`・`status.json`・`links.json` と各ページの `page.json`・`index.html` がある
  - エージェントが過去の知見を確認するためにファイルを読むときは **読み取り専用** に徹し、直接編集・削除しない (書き込みは必ず `cc-pages` CLI を使う。`session.json` などを手で編集するとビューアや次回コマンドでセッションが壊れる)
  - 無関係なプロジェクトや秘匿情報を含み得る別セッションを網羅的に開かず、確認したい対象に絞って参照する
