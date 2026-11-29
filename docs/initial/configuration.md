# 設定設計・開発用設定 UI（暫定案）

適用範囲: 初期実装（将来候補への言及は拡張点・比較用）。[初期方針](policy.md) と [設計思想](../philosophy/README.md) を参照。

設計の進行に合わせて項目を追加する。対応機能が未実装の設定は先行して有効にしない。

## 設定と状態の区別

| 種別 | 暫定配置 | 内容 |
| --- | --- | --- |
| 一般設定 | data/config.json | 更新方針・表示・通信・取り込み元 |
| グループ対応 | data/groups.json | VRChat/ 直下の公式グループとの対応 |
| ローカル復元情報 | data/recovery/favorites/ | 直前・前日相当の正常な分類（暫定） |
| 永続データ | favorites/、data/worlds/ | 分類・ワールド情報・画像・メモ |
| 同期状態 | data/sync/ | 基準状態・復旧情報 |
| 取得原本 | data/raw/ | 外部取得済みの再利用可能な入力 |
| 生成物 | data/cache/、data/reports/ | アイコン・索引・HTML |

認証情報は一般設定、UI、ログ、Git に混入させない。認証方式は別途検証する。作業ルートは配布フォルダを既定とし、CLI 引数（例: --root）で明示的に変更可能とする。原本の再利用は、同じ親フォルダから旧ビルドを新しい順に探索する専用コマンドと BAT を提供する。探索先・コピー元の明示指定も CLI で許容し、通常は永続設定を必要としない。config.json 自身の配置先をその中に保存しない。固定のディレクトリ構成は必要性が出るまで設定可能にしない。

## 設定候補

| キー候補 | 初期値・方針案 |
| --- | --- |
| schemaVersion | 1。通常編集不可 |
| general.language | ja。多言語対応時に追加 |
| shortcut.customIcon | true |
| shortcut.iconSize | 256。Explorer PoC 後に確定 |
| shortcut.renameOnWorldNameChange | false |
| archive.saveWorldImage | true。サムネイル以外の追加画像 |
| archive.refreshAfter | 将来候補。更新チェック間隔は未決定。初期の通常取得は未取得分を優先し、既存情報の更新は明示的に行う案 |
| favorites.largeChangeWarning | 初期から警告機能は必要。閾値の設定項目化は将来候補。構造エラーの検証は無効化しない |
| sync.allowRemoteWrite | false。開発用の追加安全装置候補。true でも明示的適用コマンドが必須。通常の対話確認は初期不要 |
| import.vrcxPath | `%APPDATA%\VRCX\VRCX.sqlite3` の絶対パス |
| import.vrcx0Path | `%APPDATA%\VRCX-0\VRCX-0.sqlite3` の絶対パス |
| api.timeout | 30s（暫定） |
| api.requestInterval | API 検証後。制限は無効化不可 |
| log.consoleLevel | info。stderr の表示レベル |
| log.fileLevel | trace。詳細ファイルログのレベル |
| log.fileEnabled | true |
| git.enabled | 将来候補・既定 false。現段階では実装不要 |

ワールド詳細・サムネイルの永続保存、取得失敗時の既存情報保持は必須機能とし、無効化設定を設けない。グループ容量・種別、ログイン状態、Git の存在などは実行時の検出対象であって設定ではない。競合時は停止を初期方針とし、同期前のバックアップ、容量・競合・アカウント検証、明示的適用、適用後の再取得は無効化できない。

## Git

初期の主要機能開発中は Git がなくても動作し、アプリは git init / add / commit / push を呼ばない。PATH 上の Git 検出や初回起動時の利用確認も現段階では不要。手動での Git 管理を妨げない。詳細な変更履歴のための任意のローカル Git 連携は初期実装の最終段階で検討する。導入範囲・コミットタイミング・管理対象は未確定であり、Git 未導入でも主要機能を利用できることを維持する。

将来連携を追加する場合は Git の検出結果と利用許可を区別する。検出だけで git.enabled を有効にしない。リモート送信も別に明示する。

## 設定ファイルの例

現行実装の設定は schemaVersion、log、import（vrcxPath / vrcx0Path）のみ。DB パスは空または絶対パスとし、明示 CLI が優先する。両方とも初期値・空欄時は現在のユーザーの標準配置を使用する。標準配置を解決できない場合や DB が存在しない場合は取得時にエラーを表示する。独自の DB 配置は明示指定する。以下は将来項目を含む設計例であり、そのまま現行設定として読み込まない。現行設定は config init で生成する。

```json
{
	"schemaVersion": 1,
	"shortcut": {
		"customIcon": true,
		"iconSize": 256,
		"renameOnWorldNameChange": false
	},
	"archive": {
		"saveWorldImage": true
	},
	"sync": {
		"allowRemoteWrite": false
	},
	"import": {
		"vrcxPath": "",
		"vrcx0Path": ""
	},
	"api": {
		"timeout": "30s"
	},
	"log": {
		"consoleLevel": "info",
		"fileLevel": "trace",
		"fileEnabled": true
	}
}
```

## 共通設定処理

Go の型定義・既定値・検証・説明を共通化する。組み込み既定値、設定ファイル、明示 CLI 引数の順で上書きし、CLI 上書きはその実行に限定する。破損・未知のスキーマやキーを黙って置換しない。検証済みデータだけを一時ファイル経由で保存し、並行編集時はハッシュ等で競合を検出する。グループ対応では相対パスの逸脱、重複、フォルダ消失を検証する。複数ファイルは個別保存を基本とする。

## 開発用の簡易 UI

    vrcws --root "D:/VRCWorldStorage" config show
    vrcws --root "D:/VRCWorldStorage" config validate
    vrcws --root "D:/VRCWorldStorage" config ui

「設定を開く.bat」から起動可能にする。Go の net/http、html/template、embed 等を使う候補。現行 UI はデータルート・現在値・既定値・説明、項目別フォームと保存済み JSON を表示する。グループ対応・変更差分は該当機能の実装時に追加する。保存、再読込、初期値への復元、終了を用意する。未実装項目を有効な機能と誤認させない。設定編集で VRChat API を呼ばず、同期適用や任意コマンド実行を行わない。

config ui 実行時のみ 127.0.0.1 の一時ポートで待ち受ける。LAN 公開、外部 CDN、常駐、特定ブラウザーは不要。Host / Origin 検証、起動ごとの推測困難なセッション、CSRF 対策、サーバー側入力検証を設ける。Referrer-Policy は same-origin とし、外部サイトに参照元を送らず通常の HTML フォーム POST を許可する。Origin の欠落・null・不一致は拒否する。Firefox/Chromium の実ブラウザー回帰試験で保存・再起動・既定値復元・終了を検証する。書き込みは明示的な POST 等に限定する。終了ボタンまたは CLI 終了でサーバーを停止する。タブを閉じただけで停止すると仮定しない。

## 試験

既定値、設定欠損・破損、未知キー、範囲外、並行編集、保存失敗、CLI と UI の一致、認証なしの動作、外部 Origin の拒否、サーバー終了を検証する。最初は少数の実装済み設定から始め、必要に応じて追加する。

ログ設定・CLI 上書き・ファイル配置は [ログ・診断方針](logging.md) を参照する。コンソールとファイルのレベルは独立させる。
