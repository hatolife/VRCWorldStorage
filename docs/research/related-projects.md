# 関連製品・参考実装

2026-11-29 時点の会話で調査・検討した内容を整理する。ソース確認、公開資料による情報、未検証事項を区別する。実機動作は未確認であり、最新仕様やライセンスは利用時に確認する。

## 主要な参考製品

| 製品 | 参考にする点 | 確認状況・制約 |
| --- | --- | --- |
| [VRC Worlds Manager v2](https://github.com/Raifa21/VRC-Worlds-Manager-v2) | ワールド情報、フォルダ、メモ、API クライアント | フォーク開発者の説明では worlds.json / folders.json / preferences.json で管理。原実装の永続化詳細は要精査。一括書き戻し未確認 |
| [VRChat World Favorites Manager](https://github.com/versat13/VRChat-World-Favorites-Manager) | ローカルで整理後の一括反映、将来の GUI | Chrome 拡張。ストア説明と README の差を要確認。画像本体の永続保存や安全な同期は未検証 |
| [VRCX](https://github.com/vrcx-team/VRCX) | API 通信・認証設計、ローカルデータ取り込み | SQLite のワールド関連処理をソースで確認。外部向けお気に入り操作 API は未確認 |
| [VRCX-0](https://github.com/Map1en/VRCX-0) | 移動失敗時の復元、容量確認、API 通信 | v2.35.0 の MCP お気に入り機能をソースで確認。単独のリモート削除ツールが不足 |
| [VRC Friend Connect](https://booth.pm/ja/items/5098669) | ワールドメモ・タグ・交流記録・訪問記録 | 公開資料による。書き戻しや永続画像保存は未確認 |
| [ぶいれき](https://booth.pm/ja/items/9058952) | ローカル閲覧、訪問履歴とワールド情報 | 公開資料による。書き戻しは未確認 |
| [vrcx-ng](https://github.com/kurashizu/vrcx-ng) | 外部 REST API とリモートお気に入り操作 | 公開資料による。実装詳細要確認 |
| [VRC Worlds Manager Web](https://github.com/aiya000/VRChat-Worlds-Manager-Web) | VRC Worlds Manager v2 のファイル形式からの移行事例 | Web/PWA であり、今回の実行方式とは異なる |

その他の候補: [VRC World Shelf](https://vrcws.app/)、[VRCNext](https://booth.pm/ja/items/8691505)、[VRCXF](https://booth.pm/ja/items/9206128)、[VRC Companion](https://booth.pm/ja/items/9004904)。機能詳細は必要時に追加調査する。

既存製品の存在を否定するのではなく、ファイルを正本とし Explorer で分類、全公式グループの比較に基づく差分同期、画像を含む永続保存を一つの独立ツールで両立することを目指す。特定ブラウザーや VRCX の常駐は要求しない。

## VRCX からの取り込み

[src/services/database/worldFavorites.js](https://github.com/vrcx-team/VRCX/blob/e819c4e4ee13218393fcf8263e7745971dfc9821/src/services/database/worldFavorites.js) で favorite_world / cache_world の操作を確認した。

候補 SQL（実ファイルのスキーマ確認後に使用する）:

```sql
SELECT
	f.world_id,
	f.group_name,
	f.created_at,
	w.name,
	w.author_id,
	w.author_name,
	w.description,
	w.image_url,
	w.thumbnail_image_url
FROM favorite_world AS f
LEFT JOIN cache_world AS w ON f.world_id = w.id;
```

キャッシュ欠落時も ID を回収する。DB のバージョン、場所、アカウント識別、WAL の取り扱い、訪問履歴からの回収可能性は未確認。SQLite の読み取り専用接続または整合したコピーを使用し、元 DB を書き換えない。

## VRCX-0 からの取り込み・参考実装

- [永続化実装](https://github.com/Map1en/VRCX-0/blob/v2.35.0/crates/persistence/src/favorites.rs)
- [MCP お気に入りツール](https://github.com/Map1en/VRCX-0/blob/v2.35.0/crates/mcp/src/tools/favorites.rs)
- [移動処理](https://github.com/Map1en/VRCX-0/blob/v2.35.0/crates/application/src/favorites/remote_move.rs)
- [移動・復元の実装](https://github.com/Map1en/VRCX-0/blob/v2.35.0/crates/application/src/favorites/favorite_transfer.rs)
- [MCP 通信処理](https://github.com/Map1en/VRCX-0/blob/v2.35.0/crates/mcp/src/transport.rs)
- [Integration API](https://github.com/Map1en/VRCX-0/blob/master/guides/integration-api.md)

v2.35.0 では MCP が既定ポート 8798 /mcp、Streamable HTTP、Bearer 認証。get_vrchat_favorites、favorite_vrchat（追加）、favorite_move（最大 10 件）、get_favorites、favorite_local（追加・削除）が公開されている。外部からの VRChat 書き込みには許可が必要。ポート 8799 の Integration API はインスタンス情報の配信であり、お気に入り編集 API ではない。

移動は削除・追加の組み合わせ。失敗時には元グループへの復元、さらに失敗時はローカル退避を試みる実装がある。完全な復元は保証されない。これを同期設計の参考にする。

DB 読み取りによる移行を優先候補とするが、実スキーマとデータパスは要検証。MCP 取り込みは補助候補。既存製品間の逆方向移行は本ツールの目的に含めない。

## API・ライセンス

- [VRChat API Community](https://vrchat.community/)
- [Go SDK](https://github.com/vrchatapi/vrchatapi-go)
- [OpenAPI 仕様](https://github.com/vrchatapi/specification)
- [Creator Guidelines](https://hello.vrchat.com/creator-guidelines)

参考実装の考え方を学ぶこととコードを直接流用することを区別する。VRCX-0 は GPL-3.0、VRC Worlds Manager v2 は MIT とされているが、利用前に対象リビジョンの LICENSE と依存関係を確認する。本プロジェクト自身は MIT ライセンス。GPL 等のコードを直接流用する場合はライセンス適合性を別途確認し、適合しないコードは取り込まない。第三者コードはこの資料作成時点では流用していない。
