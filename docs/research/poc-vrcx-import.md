# VRCX ローカルお気に入り取得 PoC

2026-11-29。まず取得経路を検証するための Python 3 標準ライブラリのみの試作品。Go 製品実装とは独立している。

## 実行方法（Windows）

リポジトリのルートから実行する。Python 3 が必要。

```bat
py -3 tools/export_vrcx.py --output "%USERPROFILE%\vrcx-favorites.json"
```

標準 DB は %APPDATA%\VRCX\VRCX.sqlite3。VRCX の DB 保存場所を変更している場合は --db で明示する。

```bat
py -3 tools/export_vrcx.py --db "D:\VRCX\VRCX.sqlite3" --output "%USERPROFILE%\vrcx-favorites.json"
```

出力先が既に存在する場合はエラーにする。--output を省略すると UTF-8 JSON を標準出力、件数を標準エラーに出す。個人データが含まれるため公開リポジトリには入れない。

## 内容

favorite_world と cache_world を LEFT JOIN し、グループ別の所属・登録日時と ID 別のキャッシュ情報を出力する。favoriteCount は所属レコード数、worldCount は一意な ID 数、missingCacheCount はキャッシュなしの所属レコード数。キャッシュ欠落時も ID を保持する。画像は URL のみ。空グループは favorite_world の行にないため取得できない。VRChat 本体のお気に入り、VRCX-0、アカウント別データ識別は対象外。

SQLite URI mode=ro と query_only で読み取り専用とし、DB 本体・設定・認証情報を更新しない。WAL を無視する immutable モードや DB ファイルだけのコピーは用いない。SQLite の読み取りに伴う WAL/SHM 補助ファイルの利用はあり得る。ロック等で失敗した場合は VRCX を正常終了して再実行する。

## 根拠

VRCX のソース e819c4e4ee13218393fcf8263e7745971dfc9821:
- [Program.cs](https://github.com/vrcx-team/VRCX/blob/e819c4e4ee13218393fcf8263e7745971dfc9821/Dotnet/Program.cs): 標準 DB パス。
- [SQLite.cs](https://github.com/vrcx-team/VRCX/blob/e819c4e4ee13218393fcf8263e7745971dfc9821/Dotnet/SQLite.cs): DB パスの設定による上書きと WAL。
- [index.js](https://github.com/vrcx-team/VRCX/blob/e819c4e4ee13218393fcf8263e7745971dfc9821/src/services/database/index.js): テーブル定義。
- [worldFavorites.js](https://github.com/vrcx-team/VRCX/blob/e819c4e4ee13218393fcf8263e7745971dfc9821/src/services/database/worldFavorites.js): 所属・キャッシュ取得。

## テスト

```sh
python -m unittest discover -s tests -v
```

同一スキーマの模擬 DB で重複所属・日本語・キャッシュ欠落・WAL・DB 本体不変・不存在 DB 非作成を確認するテストを用意した。実行結果を確認できる記録は別途残す。実際の Windows/VRCX DB は未検証。実データで件数や取得内容を確認してから、Go への移植、アーカイブ保存とショートカット生成に進む。

## 今後の配置方針

現行 PoC の出力は取得元のテーブルを結合した抽出データであり、厳密な生 DB ではない。取得済み JSON を保持して再利用できる入力とし、製品では外部取得原本（data/raw/）、正規化されたワールド情報（data/worlds/）、ユーザー編集（favorites/）、派生生成物（data/cache/、data/reports/）を分離する。現在の PoC は自動配置・再取り込みをまだ実装していない。[配布・データ配置](../initial/distribution.md) を参照。
