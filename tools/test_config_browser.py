#!/usr/bin/env python3
"""設定 UI の実ブラウザーによるフォーム送信試験。"""
from contextlib import contextmanager
import json
import os
from pathlib import Path
import subprocess
import tempfile

from playwright.sync_api import sync_playwright


@contextmanager
def server(exe, root, env):
	# URL はセッションの秘密情報を含むため、ログには出力しない。
	with subprocess.Popen([str(exe), "--root", str(root), "ui"], env=env, stdout=subprocess.PIPE, text=True, encoding="utf-8") as p:
		try:
			url = p.stdout.readline().strip()
			if not url.startswith("http://127.0.0.1:"):
				raise RuntimeError("Configuration UI did not start")
			yield p, url
		finally:
			if p.poll() is None:
				p.terminate()
				p.wait(timeout=10)


def check_browser(browser, exe, root, env):
	expected = root / "custom.sqlite3"
	config_path = root / "data" / "config.json"
	with server(exe, root, env) as (p, url):
		page = browser.new_page()
		page.goto(url)
		page.locator('[name="consoleLevel"]').select_option("debug")
		page.locator('[name="vrcxPath"]').fill(str(expected))
		# 実ブラウザーの通常のフォーム POST を使い、Origin を偽装しない。
		page.get_by_role("button", name="保存", exact=True).click()
		assert page.locator('[name="consoleLevel"]').input_value() == "debug"
		config = json.loads(config_path.read_text(encoding="utf-8"))
		assert config["log"]["consoleLevel"] == "debug"
		assert config["import"]["vrcxPath"] == str(expected)
		page.get_by_role("button", name="終了", exact=True).click()
		assert page.locator("body").inner_text().strip() == "Stopped"
		assert p.wait(timeout=10) == 0
		page.close()
	with server(exe, root, env) as (p, url):
		page = browser.new_page()
		page.goto(url)
		assert page.locator('[name="vrcxPath"]').input_value() == str(expected)
		assert page.locator('[name="consoleLevel"]').input_value() == "debug"
		page.get_by_role("button", name="既定値に戻して保存", exact=True).click()
		assert page.locator('[name="consoleLevel"]').input_value() == "info"
		config = json.loads(config_path.read_text(encoding="utf-8"))
		base = Path(env["XDG_CONFIG_HOME"])
		assert config["import"] == {"vrcxPath": str(base / "VRCX" / "VRCX.sqlite3"), "vrcx0Path": str(base / "VRCX-0" / "VRCX-0.sqlite3")}
		page.get_by_role("button", name="終了", exact=True).click()
		assert page.locator("body").inner_text().strip() == "Stopped"
		assert p.wait(timeout=10) == 0
		page.close()


def main():
	with tempfile.TemporaryDirectory() as tmp:
		root = Path(tmp)
		exe = root / "vrcws-config"
		subprocess.run(["go", "build", "-o", str(exe), "./cmd/vrcws-config"], check=True)
		env = {k: v for k, v in os.environ.items() if not k.startswith("VRCWS_")}
		env["XDG_CONFIG_HOME"] = str(root / "synthetic config")
		with sync_playwright() as p:
			for name in ("firefox", "chromium"):
				work = root / name
				work.mkdir()
				browser = getattr(p, name).launch()
				try:
					check_browser(browser, exe, work, env)
				finally:
					browser.close()
				print(name + ": browser save, restart, reset, stop passed")


if __name__ == "__main__":
	main()
