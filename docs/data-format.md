# データ形式（暫定案）

## ディレクトリ

アプリ本体・ソースコードとは別の任意のデータルートに、以下を配置する。

    config.json                ユーザー設定（暫定）
    favorites/                 ユーザーが編集する正本
        景観/
            星空の丘.url
            memo.md
        ゲーム/
        過去のお気に入り/
    data/                      永続データ
        worlds/
            wrld_<uuid>/
                world.json
                thumbnail.jpg
                image.jpg
                memo.md
        groups.json
        sync/
            baseline.json
            pending-plan.json
            recovery/
    cache/
        icons/
        index.json
    reports/
        index.html

パス・形式は PoC 後に決定する。データルートは移動可能とする。favorites の所属情報を world.json に重複保存しない。フォルダやショートカットの削除で worlds の情報を削除しない。

## 編集用ファイル

第一候補は Windows のインターネットショートカット (.url)。ファイル名にワールド名、URL にワールド ID、アイコンに保存した画像から生成した ICO を設定する。公式ページの URL を開く例:

    [InternetShortcut]
    URL=https://vrchat.com/home/world/wrld_<uuid>
    IconFile=C:\Example\cache\icons\wrld_<uuid>.ico
    IconIndex=0

上記パスは説明用。実際に Explorer が相対アイコンパスを解決できるか、ルート移動時の修復、Unicode、同名ワールド、禁止文字、長いパス、画像の縮小、アイコンキャッシュを PoC で確認する。必要なら .lnk 等と比較する。絶対パスが必要なら生成された参照だけ修復できるようにする。

ワールド ID は URL から抽出し、ファイル名は識別子としない。ファイル名のユーザー変更を尊重する。複数ローカルグループへの同一ワールドのコピーを許可する。同期対象間の重複は API の制約に従い検証する。グループ内重複は警告する。未知のファイル・メモを削除しない。URL のホスト・パス・ID を検証し、任意の URL を自動でアクセスしない。ジャンクションやシンボリックリンクを無条件に辿らない。

## ワールド情報

1 ワールド 1 フォルダ・1 JSON を暫定候補とする。全件 JSON と比較し、規模と操作性で判断する。例（架空の値）:

```json
{
	"schemaVersion": 1,
	"id": "wrld_<uuid>",
	"name": "Starry Hill",
	"authorId": "usr_<uuid>",
	"authorName": "Sample Creator",
	"description": "ワールド説明",
	"tags": ["author_tag_night"],
	"capacity": 32,
	"releaseStatus": "public"
}
```

対応プラットフォーム、作成・更新日時、初回取得、最終成功日時、取得状態も必要に応じて保持する。API 由来の動的統計や取得状態は、必要に応じて分離する。原始応答の保存は必要性を検討し、認証情報や不要な個人情報を混入させない。

取得成功時は正常情報を更新する。403 / 404 は取得不可として記録するが非公開・削除の断定はしない。失敗時に既存データを空にしない。画像は URL だけでなく実ファイルを保存し、検証済みの新画像が得られたときだけ置換する。メモは自動更新の対象外。全世代や所属履歴の保持は不要。

## 設定ファイル

一般設定の正本はデータルートの config.json、グループ対応の正本は data/groups.json とする暫定案。設定 UI は両方を扱うが、所属情報は favorites のファイル配置から求める。設定の詳細は [設定設計](configuration.md)。

## グループ設定

フォルダとリモートグループの対応を明示する。識別子は表示名ではなく API 上の種類と内部名の組で保持する。例（内部名は実機取得で確定）:

```json
{
	"schemaVersion": 1,
	"groups": [
		{"path": "景観", "remoteType": "world", "remoteGroup": "worlds1"},
		{"path": "ゲーム", "remoteType": "world", "remoteGroup": "worlds2"}
	]
}
```

未指定のフォルダはローカル専用。ネストしたフォルダの扱い、空フォルダの保持、グループ名変更と対応付けの更新方法は PoC で確定する。同期対象のフォルダが存在しない場合は、空グループと区別して適用を停止する。

## 永続化と Git

テキストは UTF-8 を基本とし、LF・固定順・安定した差分を目指す。Windows ショートカットの実際の文字コードと改行は Explorer 互換性を優先。JSON のスキーマ版を保持し、変更時はバックアップして移行する。ファイル置換は同一ディレクトリの一時ファイル等を用い、失敗時に元を残す。

Git は任意。永続データとお気に入りを管理可能にし、生成物・実行ログ・ロック・認証情報は除外できるようにする。ユーザーデータは開発リポジトリに含めない。Git 未導入でも動作する。同期状態・復旧情報の復元時は必ずリモートを再取得する。

HTML レポートはローカル画像と保存情報から再生成できる静的な閲覧用成果物とする。API 由来のテキストを HTML に埋め込む際はエスケープする。
