# VRCX-0 ローカル取得

調査対象: [v2.35.0 のスキーマ](https://github.com/Map1en/VRCX-0/blob/v2.35.0/crates/persistence/src/database/schema.rs)、[お気に入りの読込](https://github.com/Map1en/VRCX-0/blob/v2.35.0/crates/persistence/src/favorites.rs)、[ワールドキャッシュ](https://github.com/Map1en/VRCX-0/blob/v2.35.0/crates/persistence/src/worlds.rs)。

favorite_world と cache_world を参照する。ワールドのお気に入りは owner_id による絞り込み対象ではない。sort_order と id を使用してグループ内の取得順を保持する。SQLite の読み取り専用 URI、query_only、WAL を使用する。認証・設定・Cookie テーブルは参照しない。

独立 CLI: `vrcws vrcx0-export --db "D:\\data\\VRCX-0.sqlite3"`。プロファイルごとの実際の配置は未確認なので明示指定を必須とする。これはローカル DB の登録情報であり、公式アカウントのお気に入り全件を取得したことを意味しない。空グループの取得・実機の配置/スキーマは別途検証する。

上流は GPL-3.0。スキーマを調べ、既存 Go 読み取り処理を利用して独立実装した。上流 Rust コードを配布物に含めない。
