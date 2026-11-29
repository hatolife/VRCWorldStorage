# 実装進捗

## A01: DONE

Go 1.23、ディスパッチャ、独立 doctor、共通 CLI とログ基盤。初回 CI（8f06ab57、[run 46205072454](https://github.com/hatolife/VRCWorldStorage/actions/runs/46205072454)）で Linux / Windows の Go 単体テスト・vet・Python PoC・プロセス結合試験が成功。

## A02: DONE（初期基盤）

同 CI の package / release 成功。開発 ZIP v0.0.1.20261129-091145.8f06ab5 を公開。製品機能追加に伴う梱包試験は継続する。

## A03: IN PROGRESS

設定の型・既定値・厳格な読込、排他とリビジョン確認による保存、独立 config CLI（show / validate / init）、ログ設定への反映を追加。CI run 46205725155 で設定基盤の自動試験と配布成功を確認。外部エディターと置換間の競合を完全には排除できない。ロック残留時は自動解除しない。データルート初期化を追加。外部エディターとの競合、Windows の再解析ポイント、異常終了後のロック残留は追加検証が必要。

## A04: IN PROGRESS

ループバック限定の JSON 設定 UI、Host/Origin/セッショントークン、POST 保存・既定値復元・終了、競合検出の試験を追加。ブラウザー自動起動はせず URL を表示する。フォームによる項目別編集は未実装。CI 結果未確認。

## B01: IN PROGRESS

JSON 原本 manifest、SHA-256・件数・完全性検証、一時領域からの新規保存、既存原本の上書き拒否、独立 raw verify CLI を追加。現時点では favorites の JSON 原本のみ。取得元別の意味検証・画像原本・秘密情報の除外は取得器実装時に追加する。親ディレクトリの再解析ポイント対策、異常終了時の耐久性・競合検証も残る。CI 未確認。

## 次の作業

A03 の回帰試験、A04 の設定 UI、B01 の原本管理。実アカウント操作は行わない。

## CI 修正

run 46206769503 の Linux コンパイル失敗は設定 UI の template.Must 呼び出しの閉じ括弧不足。修正を追加。再試験は未確認。

## B02: IN PROGRESS

Go 製 VRCX 読み取り専用取得器、現行 JSON 原本、WAL・重複・欠落の合成試験を追加。純 Go modernc.org/sqlite v1.34.5 を採用。直接ネットワーク接続不可のため go.sum と依存ライセンスの確定は CI 側で検証が必要。実データ・Python 比較・カスタム DB 自動検出は未確認。
