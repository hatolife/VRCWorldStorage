#!/usr/bin/env python3
"""独立 EXE とディスパッチャの結合試験。"""
import json
import sqlite3
import export_vrcx
import os
from pathlib import Path
import subprocess
import tempfile
import unittest


class DispatcherTest(unittest.TestCase):
	@classmethod
	def setUpClass(cls):
		cls.tmp = tempfile.TemporaryDirectory()
		cls.root = Path(cls.tmp.name)
		cls.bin = cls.root / "_app"
		cls.bin.mkdir()
		cls.suffix = ".exe" if os.name == "nt" else ""
		for name in ("vrcws", "vrcws-doctor", "vrcws-vrcx-export", "vrcws-vrcx0-export", "vrcws-raw", "vrcws-archive-import"):
			subprocess.run(["go", "build", "-o", str(cls.bin / (name + cls.suffix)), "./cmd/" + name], check=True)

	@classmethod
	def tearDownClass(cls):
		cls.tmp.cleanup()

	def run_tool(self, name, *args):
		env = {k: v for k, v in os.environ.items() if not k.startswith("VRCWS_")}
		return subprocess.run([str(self.bin / (name + self.suffix)), *args], cwd=self.root, env=env, capture_output=True, text=True, encoding="utf-8")

	def test_dispatch_and_logs(self):
		p = self.run_tool("vrcws", "doctor")
		self.assertEqual(p.returncode, 0, p.stderr)
		result = json.loads(p.stdout)
		self.assertEqual(Path(result["root"]), self.root)
		logs = list((self.root / "data" / "logs" / result["runId"]).glob("*.log"))
		self.assertEqual(len(logs), 2)
		self.assertIn("TRACE", Path(result["logPath"]).read_text(encoding="utf-8"))
		self.assertNotIn("TRACE", p.stderr)

	def test_direct_execution_and_levels(self):
		p = self.run_tool("vrcws-doctor", "--log-level", "error", "--file-log-level", "trace")
		self.assertEqual(p.returncode, 0, p.stderr)
		result = json.loads(p.stdout)
		self.assertEqual(p.stderr, "")
		self.assertIn("TRACE", Path(result["logPath"]).read_text(encoding="utf-8"))

	def test_exit_code_and_invalid_command(self):
		self.assertEqual(self.run_tool("vrcws", "doctor", "--invalid").returncode, 2)
		self.assertEqual(self.run_tool("vrcws", "../doctor").returncode, 2)
		self.assertEqual(self.run_tool("vrcws", "not-installed").returncode, 127)


	def test_vrcx_python_comparison(self):
		with tempfile.TemporaryDirectory() as tmp:
			root = Path(tmp)
			custom = root / "カスタム DB #1"
			custom.mkdir()
			path = custom / "VRCX.sqlite3"
			conn = sqlite3.connect(path)
			try:
				conn.executescript("""
				PRAGMA journal_mode=WAL;
				CREATE TABLE favorite_world(id INTEGER PRIMARY KEY,created_at TEXT,world_id TEXT,group_name TEXT);
				CREATE TABLE cache_world(id TEXT PRIMARY KEY,added_at TEXT,author_id TEXT,author_name TEXT,created_at TEXT,description TEXT,image_url TEXT,name TEXT,release_status TEXT,thumbnail_image_url TEXT,updated_at TEXT,version INTEGER);
				INSERT INTO favorite_world VALUES(1,'date1','wrld_00000000-0000-0000-0000-000000000001','景観'),(2,NULL,'wrld_00000000-0000-0000-0000-000000000001','雑談'),(3,NULL,'wrld_00000000-0000-0000-0000-000000000002','景観');
				INSERT INTO cache_world(id,name,description,version) VALUES('wrld_00000000-0000-0000-0000-000000000001','星空','',3);
				CREATE TABLE cookies(secret TEXT);
				INSERT INTO cookies VALUES('synthetic-secret');
				""")
				conn.commit()
				before = path.read_bytes()
				expected = export_vrcx.export_favorites(path)
				p = self.run_tool("vrcws", "--root", str(root), "vrcx-export", "--data-dir", str(custom))
				self.assertEqual(p.returncode, 0, p.stderr)
				snapshot = Path(json.loads(p.stdout)["path"])
				payload = (snapshot / "favorites.json").read_text(encoding="utf-8")
				self.assertEqual(json.loads(payload), expected)
				self.assertNotIn("synthetic-secret", payload + p.stderr)
				self.assertEqual(path.read_bytes(), before)
				(root / "data" / "config.json").write_text(json.dumps({"schemaVersion":1,"import":{"vrcxPath":str(path)}}),encoding="utf-8")
				p = self.run_tool("vrcws", "--root", str(root), "vrcx-export")
				self.assertEqual(p.returncode, 0, p.stderr)
				self.assertEqual(json.loads((Path(json.loads(p.stdout)["path"]) / "favorites.json").read_text(encoding="utf-8")), expected)
				p = self.run_tool("vrcws", "--root", str(root), "raw", "verify", str(snapshot))
				self.assertEqual(p.returncode, 0, p.stderr)
				p = self.run_tool("vrcws", "--root", str(root), "archive-import", str(snapshot))
				self.assertEqual(p.returncode, 0, p.stderr)
				self.assertEqual(json.loads(p.stdout)["created"], 2)
				p = self.run_tool("vrcws", "--root", str(root), "archive-import", str(snapshot))
				self.assertEqual(p.returncode, 0, p.stderr)
				self.assertEqual(json.loads(p.stdout)["unchanged"], 2)
			finally:
				conn.close()


if __name__ == "__main__":
	unittest.main()
