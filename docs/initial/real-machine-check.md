# 実機確認手順（G1 / E02）

## 一括自動確認

00 - check-all.bat を実行すると 全番号付き BAT（現在 01〜14）相当の自動確認と終了コード一覧が得られる。03 は HTTP 操作で代替し、09/10 は合成データを使う。結果は data/check-runs/check-*/summary.txt と summary.json に保存される。12〜14 も自動実行し、実データの試験用分類を生成して Explorer で開く。外部通信も検証する場合は 00 に --apply を指定する。実データ件数の目視照合や Explorer の描画・操作は別途確認する。詳細は [operations.md](operations.md)。

## 実データの Explorer 操作

12 - prepare-local.bat で実 DB からローカル分類を生成し、13 - open-favorites.bat で操作フォルダを開く。VRCX と VRCX-0 のどちらか一方を取得元として選ぶ。画像キャッシュにない分は標準アイコンになる。件数・グループ名、画像表示、フォルダ作成、ショートカット移動を確認する。06 の実際の旧ビルド探索の目視確認は利用者判断で保留。

## 準備

GitHub Releases の最新の成功済み開発 ZIP を新規フォルダへ展開する。旧版の管理データは移行しない。既存 VRCX/VRCX-0 の DB は読み取りのみ。作業用フォルダへのコピーを使ってもよい。実アカウントへの接続・書き込みは現在無効。

BAT は終了時に `ERRORLEVEL=数字` を表示し、キー入力を待つ。通常は `ERRORLEVEL=0` が必要。ただし Doctor は `logAvailable: true`、`logPath` の実在、`root` と展開先の一致、`os: windows`、`arch: amd64`、`version: v0.0.1`、`build` と `_app/build-info.json` の identifier の一致も確認する。初回 config-init は `config created`、再実行は `existing config preserved` が正常。

| 順 | 操作 | 期待結果 |
| --- | --- | --- |
| 1 | 01 - doctor.bat、02 - config-init.bat | 展開先の作業ルートとログが確認でき、data、favorites の二領域が生成される。 |
| 2 | 03 - config-ui.bat の表示 URL をブラウザーで開き、DB パスを確認して保存 | 初期値に `%APPDATA%\VRCX\VRCX.sqlite3` と `%APPDATA%\VRCX-0\VRCX-0.sqlite3` の絶対パスが表示される。独自配置の場合は変更する。設定が保存され、再起動で復元。ブラウザー終了後は CLI から停止する。 |
| 3 | 04 - vrcx-export.bat または 05 - vrcx0-export.bat | JSON に原本の path が表示される。元の DB は変更されない。 |
| 4 | 07、08 の BAT を順に起動（個別指定は原本フォルダをドロップ） | 原本検証成功、data/worlds/<id>/world.json が生成。欠落キャッシュは明示される。 |
| 5 | 10 - favorites.bat import-plan SNAPSHOT | digest、diff、conflicts を確認。conflicts があれば適用しない。 |
| 6 | 10 - favorites.bat import-apply SNAPSHOT DIGEST | Local/Imported 以下に .url が生成。既存の他領域やメモは維持。 |
| 7 | 09 - image.bat save WORLD_ID thumbnail IMAGE、続いて icon WORLD_ID | PNG/JPEG 原本、記録、ICO が生成。同一画像は再実行可能。10 - favorites.bat repair-icons --apply で既存参照のアイコンを更新。 |
| 8 | 10 - favorites.bat checkpoint、Explorer で .url を別の Local カテゴリへ移動し、10 - favorites.bat diff | 移動が差分として検出される。コピーによる重複は scan が拒否する。 |
| 9 | 10 - favorites.bat restore current、続いて restore current --apply | プレビューは無変更。適用時は退避を作成し、元の分類に戻る。 |
| 10 | 11 - mock.bat | 新規の data/mock-runs 以下だけに合成原本・分類・ジャーナルが生成。Verified、Recovered が true、Worlds=2、Operations=4。実アカウントに接続しない。 |

BAT に引数を渡す操作は cmd.exe から実行し、パスは二重引用符で囲む。各コマンドの正確な引数は [operations.md](operations.md) を参照。アイコンの実表示、Explorer のドラッグ移動、日本語/空白/長いパス、VRCX の実データ件数やグループ名を確認する。模擬試験の結果は実 API の適合性を示さない。

## 追加確認（過去ビルドがある場合）

過去ビルドの原本がある場合、`06 - raw-reuse.bat --source vrcx`（VRCX-0 は `vrcx0`）で候補を確認する。明示指定は `--from "過去ビルドのフォルダ"`。現在側に正常原本があれば優先し、過去側を変更しない。新規フォルダでの確認を推奨する。

## 報告・診断

成功・失敗した番号、Windows 版、VRCX/VRCX-0 版、build-info.json の identifier、コマンドと終了コード、期待結果との差を記録する。data/logs/<run-id>/ のディスパッチャと個別 EXE のログを確認し、必要箇所を抽出する。必要に応じて `_app\vrcws.exe --log-level debug --file-log-level trace COMMAND` で再現する。実 DB、設定原本、個人メモ、ワールド一覧、認証情報、Cookie、トークンを送らない。ログに含まれるユーザー名・絶対パス・ワールド ID などは共有前にマスクする。

異常時は削除・再取り込みを繰り返さず、原本と data/recovery を保全する。復元前に全ツールを停止し、残留ロックを確認する。分類ディレクトリの欠落は正常世代から復元できる。重複や不正 URL などは原因を解消してから復元する。物理電源断による耐久性、Explorer の実表示、実サービスの認証・読み書きはこの手順の自動試験対象外。
