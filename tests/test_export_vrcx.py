import importlib.util
from pathlib import Path
import sqlite3
import tempfile
import unittest

spec = importlib.util.spec_from_file_location("export_vrcx", Path(__file__).resolve().parents[1] / "tools" / "export_vrcx.py")
module = importlib.util.module_from_spec(spec)
spec.loader.exec_module(module)


class ExportTest(unittest.TestCase):
	def test_favorites_and_missing_cache_in_wal(self):
		with tempfile.TemporaryDirectory() as tmp:
			path = Path(tmp) / "お気に入り #1.sqlite3"
			conn = sqlite3.connect(path)
			try:
				conn.execute("PRAGMA journal_mode=WAL")
				conn.executescript("""
				CREATE TABLE favorite_world (id INTEGER PRIMARY KEY, created_at TEXT, world_id TEXT, group_name TEXT);
				CREATE TABLE cache_world (id TEXT PRIMARY KEY, added_at TEXT, author_id TEXT, author_name TEXT, created_at TEXT, description TEXT, image_url TEXT, name TEXT, release_status TEXT, thumbnail_image_url TEXT, updated_at TEXT, version INTEGER);
				INSERT INTO favorite_world VALUES (1, 'date1', 'wrld_a', '景観'), (2, 'date2', 'wrld_a', '雑談'), (3, 'date3', 'wrld_b', '景観');
				INSERT INTO cache_world (id, name, description, version) VALUES ('wrld_a', '星空', '説明', 3);
				""")
				conn.commit()
				before = path.read_bytes()
				data = module.export_favorites(path)
				self.assertEqual(data['favoriteCount'], 3)
				self.assertEqual(data['worldCount'], 2)
				self.assertEqual(data['missingCacheCount'], 1)
				self.assertEqual(len(data['groups']['景観']), 2)
				self.assertEqual(data['worlds']['wrld_a']['name'], '星空')
				self.assertFalse(data['worlds']['wrld_b']['cacheFound'])
				self.assertEqual(path.read_bytes(), before)
			finally:
				conn.close()

	def test_missing_database(self):
		with tempfile.TemporaryDirectory() as tmp:
			path = Path(tmp) / "missing.sqlite3"
			with self.assertRaises(FileNotFoundError):
				module.export_favorites(path)
			self.assertFalse(path.exists())


if __name__ == "__main__":
	unittest.main()
