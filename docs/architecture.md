# アーキテクチャ（暫定案）

## 全体構成

    Windows Explorer / BAT / CLI（将来は GUI も）
                         |
                   アプリケーション層
       +---------+-------+--------+---------+
       |         |                |         |
    分類走査    永続保存       同期計画    取り込み
       |         |                |         |
    favorites   data          Remote 接続   VRCX / VRCX-0
                                |
                           VRChat API

オフラインの走査、分類、メモ、保存済み情報の閲覧、取り込みは認証不要。リモート状態取得、ワールド更新、同期適用だけ通信を要求する。

## Go の構成候補

    cmd/vrcws/
    internal/app/
    internal/config/
    internal/settingsui/
    internal/storage/
    internal/favorites/
    internal/archive/
    internal/shortcut/
    internal/importer/vrcx/
    internal/importer/vrcx0/
    internal/report/
    internal/sync/
    pkg/vrchat/

VRChat クライアントを固有のファイル構造から独立させる。初期は単一 EXE とする案を優先し、将来汎用 vrchat-cli を追加可能にする。認証専用プロセスは必要性が判明してから検討する。分割しても認証方針上の問題が自動的に解決するわけではない。

## インターフェース候補

- WorldStore: ID で取得・安全に更新・列挙する。通常処理に削除を含めない。
- FavoriteScanner: ファイルからグループ別の ID 集合を構成し、問題を報告する。
- Importer: 外部データを読み取り、正規化されたワールド情報・分類を返す。
- RemoteClient: アカウント確認、グループと上限取得、お気に入り取得・追加・削除、ワールド取得。
- Planner: Base / Local / Remote から副作用なしに計画を生成する。
- Executor: 計画を再検証し、操作結果を記録、適用後に再取得する。

## CLI 候補

| コマンド | 概要 |
| --- | --- |
| init | データルート初期化 |
| config show / validate | 設定の確認・検証 |
| config ui | 開発用のローカル設定 UI を起動 |
| import-vrcx / import-vrcx0 | 既存データ取り込み |
| scan / verify | ローカル走査・検証 |
| pull | リモート状態取得・安全な取り込み |
| diff | 同期計画作成と表示 |
| sync / sync --apply | 既定は確認のみ、明示時のみ適用 |
| update-worlds | 未取得・古いワールド情報を更新 |
| report | ローカル閲覧ページ生成 |
| repair | アイコン等の再生成 |
| backup / restore | 同期のバックアップ・復旧 |
| login / logout | 認証 PoC 後に必要に応じて決定 |

BAT は実行ファイルの場所とデータルートを明示し、空白・日本語パスを扱い、終了コードを伝える。実行例は未実装。CLI と GUI の両方が同じデータを利用し、同時書き込みは排他する。

## 開発用設定 UI

設定読み込み・既定値・検証・保存は CLI と UI で共通化する。`config ui` の実行時だけループバックの一時 HTTP サーバーを起動し、標準ブラウザーでフォームと JSON を確認・編集する。通常の CLI 実行やオフライン編集にはブラウザーもサーバーも不要。詳細は [設定設計](configuration.md)。
