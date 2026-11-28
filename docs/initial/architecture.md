# アーキテクチャ（暫定案）

適用範囲: 初期実装（将来候補への言及は拡張点・比較用）。[初期方針](policy.md) と [設計思想](../philosophy/README.md) を参照。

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

オフラインの走査、分類、保存済み原本からの取り込みは通信・認証不要。将来のメモ・閲覧機能も同様とする。リモート状態取得、オンラインのワールド・画像取得、同期適用は通信を伴う。認証の必要性は取得元・操作による。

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

VRChat クライアントを固有のファイル構造から独立させる。複数の独立 EXE を優先し、連携・安全性等で合理的な場合は各独立 EXE 内のサブコマンドを許容する。メイン EXE は初期からディスパッチャ専用とする。初期から機能ごとの独立実行を重視し、必要に応じて汎用 vrchat-cli 等を追加可能にする。認証専用プロセスは必要性が判明してから検討する。分割しても認証方針上の問題が自動的に解決するわけではない。

## 機能分割の原則

処理の責務と副作用を明確にし、単独実行・単体テスト・部分再実行が可能な範囲で細分化する。次の区分は今後の CLI 設計の候補であり、コマンド名や EXE 数を確定するものではない。

| 処理 | 個別実行の候補 |
| --- | --- |
| 既存データ取得 | import vrcx export / import vrcx0 export |
| 保存形式への変換・取り込み | archive import |
| VRChat 側の状態取得 | remote favorites list / remote groups list |
| ワールド情報・画像取得 | world fetch / image fetch |
| 公式サイトのページ原本保存 | world page fetch（認証実装後の候補） |
| 保存済みページからの情報抽出 | world page parse（後続拡張候補） |
| アイコン・ショートカット生成 | icon generate / shortcut generate |
| ローカル分類の走査・検証 | favorites scan / favorites verify |
| 同期計画・適用・復旧 | sync plan / sync apply / sync recover |
| ローカル構造の検証・復元 | favorites verify / favorites checkpoint / favorites restore（候補） |
| キャッシュ操作 | cache rebuild / cache clear（必要時のみ） |
| 以前のお気に入りの閲覧・再登録 | favorites former / favorites readd（後続拡張候補） |
| 過去ビルドの取得原本の再利用 | raw reuse（探索・検証・コピー。正本への取り込みは別処理） |

中間結果は必要に応じて標準出力の JSON またはファイルに出力し、診断は標準エラーへ分離する。共通ライブラリを再利用し、まとめて実行するコマンドや BAT も提供可能とする。認証状態や安全な更新処理を維持するため、分割しない方が合理的な処理は一体化してよい。

## 独立実行ファイルと外部ツール連携

各機能を直接呼び出せる CLI として提供する。vrcws.exe は初期からディスパッチャ専用の共通入口とし、製品固有の取得・保存・同期処理を実装しない。vrcws-vrcx-export.exe、vrcws-world-fetch.exe、vrcws-icon-generate.exe 等を独立ツールとする。個々のツールの命名・分割粒度は未確定で、関連処理は各独立 EXE 内のサブコマンドにまとめてもよい。BAT から直接起動することも可能とする。

ディスパッチャの責務は外部コマンド探索・起動、引数転送、標準入出力・標準エラーの継承、終了コード伝達、コマンド一覧・ヘルプ・バージョン表示、共通実行コンテキストの伝達に限定する。例えば vrcws favorites scan は vrcws-favorites.exe scan に委譲する。初期は実行中のディスパッチャ自身の配置先にある vrcws-<command>.exe を探索し、作業ディレクトリや PATH を暗黙探索しない。コマンド名にパス区切り・パストラバーサルを許容しない。シェルを介さず起動し、引数を保持する。独立 EXE の直接実行でも動作・ログ規約を同じにする。初期基盤 A01 で実装する。

共通 CLI 規約として、入力・出力パス、作業ルート、UTF-8 の機械可読出力（JSON 等）、診断用 stderr、終了コード、ヘルプ、バージョン表示を文書化する。利用者の自作ツールがファイルを直接操作する方法もサポート対象とし、データ形式、排他・検証・安全な書き込み規約を公開する。外部コマンドを本体から起動する機能を設ける場合は探索先・優先順位・明示的な利用者の選択・信頼境界を定義し、カレントディレクトリ等にある未知の実行ファイルを暗黙に起動しない。

## 内部索引とキャッシュ

初期はファイル走査とメモリ上の索引で実装する。性能測定で必要性が判明した場合のみ SQLite3 等を導入し、正本ファイルから再生成できる派生データとして利用する。永続状態を DB のみに持たない。キャッシュが未生成・破損・古い場合は正本を再読込または再構築し、誤った同期判断に使用しない。

## インターフェース候補

- WorldStore: ID で取得・安全に更新・列挙する。通常処理に削除を含めない。
- FavoriteScanner: VRChat 同期領域と Local 専用領域を区別し、構造とグループ別の ID 集合を検証し、全お気に入り領域の ID から参照位置を索引化して重複を報告する。
- FavoriteGuard: 直近の正常な分類との差分と異常を検出し、復元計画を作る。リモート同期の基準状態とは分離する。
- Importer: 外部データを読み取り、正規化されたワールド情報・分類を返す。
- RemoteClient: アカウント確認、グループと上限取得、お気に入り取得・追加・削除、ワールド取得。
- Planner: Base / Desired / Remote から副作用なしに差分・競合を計算する。初期取り込みの原本優先規則は交換可能なポリシーに分離し、将来の利用者確認によるマージに備える。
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
| sync plan / sync apply | 計画・読み取りと明示適用を分離。初期は適用時の通常確認不要。安全上の例外は別途検証 |
| world fetch / image fetch | 通常は未取得分を取得。既存情報の更新は別の明示操作とする案 |
| report | ローカル閲覧ページ生成（将来候補） |
| repair | アイコン等の再生成 |
| backup / restore | 同期のバックアップ・復旧 |
| login / logout | 認証 PoC 後に必要に応じて決定 |

BAT は自身の配置先を基準に _app/ 内の EXE と作業ルートを明示し、空白・日本語パスを扱い、終了コードを伝える。既定は配布フォルダ単位でデータを独立させる。取得・原本保存、原本の解釈・取り込み、生成処理を別々に実行できる構成とする。詳細は [配布・データ配置](distribution.md)。実行例は未実装。CLI と GUI の両方が同じデータを利用し、同時書き込みは排他する。

## 開発用設定 UI

設定読み込み・既定値・検証・保存は CLI と UI で共通化する。`config ui` の実行時だけループバックの一時 HTTP サーバーを起動し、標準ブラウザーでフォームと JSON を確認・編集する。通常の CLI 実行やオフライン編集にはブラウザーもサーバーも不要。詳細は [設定設計](configuration.md)。
