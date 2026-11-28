#!/usr/bin/env python3
"""VRCX のローカルワールドお気に入りを読み取り専用で取得する。"""
import argparse
import json
import os
from pathlib import Path
import sqlite3
import sys
from contextlib import closing


SQL = """
SELECT f.world_id AS worldId, f.group_name AS groupName,
       f.created_at AS favoritedAt, w.id AS cacheId,
       w.added_at AS cachedAt, w.name, w.author_id AS authorId,
       w.author_name AS authorName, w.description,
       w.image_url AS imageUrl, w.thumbnail_image_url AS thumbnailImageUrl,
       w.release_status AS releaseStatus, w.created_at AS createdAt,
       w.updated_at AS updatedAt, w.version
FROM favorite_world AS f
LEFT JOIN cache_world AS w ON f.world_id = w.id
ORDER BY f.group_name, f.world_id, f.id
"""


def main():
	parser = argparse.ArgumentParser(description=__doc__)
	parser.add_argument("--db", type=Path, help="VRCX.sqlite3 のパス（既定: %%APPDATA%%/VRCX/VRCX.sqlite3）。")
	parser.add_argument("--output", type=Path, help="新規 JSON ファイルのパス（省略時は標準出力）。")
	args = parser.parse_args()
	try:
		path = args.db
		if path is None:
			appdata = os.environ.get("APPDATA")
			if not appdata:
				raise ValueError("APPDATA がありません。--db を指定してください。")
			path = Path(appdata) / "VRCX" / "VRCX.sqlite3"
		data = export_favorites(path)
		content = json.dumps(data, ensure_ascii=False, indent="\t") + "\n"
		if args.output is None:
			sys.stdout.buffer.write(content.encode("utf-8"))
		else:
			# 既存ファイルを上書きしない。
			with args.output.open("x", encoding="utf-8", newline="\n") as out:
				out.write(content)
		print(f"取得: {data['favoriteCount']} 件 / {data['worldCount']} ワールド / {len(data['groups'])} グループ / キャッシュなし {data['missingCacheCount']} 件", file=sys.stderr)
		return 0
	except (OSError, sqlite3.Error, ValueError) as err:
		print(f"ERROR: {err}", file=sys.stderr)
		return 1


def export_favorites(path):
	# mode=ro を指定し、存在しない DB の作成や更新を防ぐ。WAL の内容も SQLite に読み取らせる。
	uri = path.resolve(strict=True).as_uri() + "?mode=ro"
	with closing(sqlite3.connect(uri, uri=True, timeout=5)) as conn:
		conn.execute("PRAGMA query_only = ON")
		conn.row_factory = sqlite3.Row
		rows = conn.execute(SQL).fetchall()
	groups = {}
	worlds = {}
	missing = 0
	for row in rows:
		entry = dict(row)
		world_id = entry.pop("worldId")
		group_name = entry.pop("groupName")
		favorited_at = entry.pop("favoritedAt")
		if not isinstance(world_id, str) or not world_id.startswith("wrld_"):
			raise ValueError("favorite_world に不正なワールド ID があります。")
		if not isinstance(group_name, str):
			raise ValueError("favorite_world に不正なグループ名があります。")
		cached = entry.pop("cacheId") is not None
		if not cached:
			missing += 1
		groups.setdefault(group_name, []).append({"worldId": world_id, "favoritedAt": favorited_at})
		worlds[world_id] = {"cacheFound": cached, **entry}
	return {
		"schemaVersion": 1,
		"source": "VRCX",
		"favoriteCount": len(rows),
		"worldCount": len(worlds),
		"missingCacheCount": missing,
		"groups": groups,
		"worlds": worlds,
	}


if __name__ == "__main__":
	sys.exit(main())
