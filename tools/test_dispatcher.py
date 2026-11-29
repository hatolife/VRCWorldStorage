#!/usr/bin/env python3
"""独立 EXE とディスパッチャの結合試験。"""
import json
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
		for name in ("vrcws", "vrcws-doctor"):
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


if __name__ == "__main__":
	unittest.main()
