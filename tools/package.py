#!/usr/bin/env python3
"""Windows 用開発 ZIP を作成する。"""
import argparse
import datetime
from contextlib import closing
import json
import os
from pathlib import Path
import shutil
import sqlite3
import subprocess
import tempfile
import zipfile


BAT_HEADER = "@echo off\nsetlocal EnableExtensions DisableDelayedExpansion\nset \"ERRORLEVEL=\"\n"
BAT_FOOTER = 'set "VRCWS_EXIT_CODE=%ERRORLEVEL%"\n>&2 echo ERRORLEVEL=%VRCWS_EXIT_CODE%\nif not "%VRCWS_NO_PAUSE%"=="1" pause >&2\nexit /b %VRCWS_EXIT_CODE%\n'


def write_bat(path, body):
	# 終了コードを保存し、JSON 標準出力を汚さずに表示する。
	path.write_bytes((BAT_HEADER + body + "\n" + BAT_FOOTER).replace("\n", "\r\n").encode("ascii"))


def json_stream(content):
	decoder = json.JSONDecoder()
	while content.strip():
		content = content.lstrip()
		value, end = decoder.raw_decode(content)
		yield value
		content = content[end:]


def copy_licenses(repo, app, env):
	# 配布 EXE が実際に依存するモジュールのライセンスを収集する。
	packages = list(json_stream(subprocess.check_output(
		["go", "list", "-deps", "-json", "./cmd/..."], cwd=repo, env=env, text=True, encoding="utf-8")))
	target = app / "licenses"
	target.mkdir()
	goroot = Path(subprocess.check_output(["go", "env", "GOROOT"], cwd=repo, env=env, text=True).strip())
	go_dir = target / "Go"
	go_dir.mkdir()
	for name in ("LICENSE", "PATENTS"):
		shutil.copy2(goroot / name, go_dir / name)
	modules = {}
	for package in packages:
		module = package.get("Module")
		if not module or module.get("Main"):
			continue
		key = module["Path"] + "@" + module["Version"]
		root = Path(module["Dir"])
		dirs = modules.setdefault(key, (root, set()))[1]
		directory = Path(package["Dir"])
		while directory == root or root in directory.parents:
			dirs.add(directory)
			if directory == root:
				break
			directory = directory.parent
	notice = ["Go standard library: licenses/Go/LICENSE, PATENTS", ""]
	for key, (root, dirs) in sorted(modules.items()):
		files = set()
		for directory in dirs:
			for path in directory.iterdir():
				name = path.name.upper()
				if path.is_file() and name.startswith(("LICENSE", "LICENCE", "COPYING", "COPYRIGHT", "NOTICE", "PATENTS", "AUTHORS")):
					files.add(path)
		if not any(p.name.upper().startswith(("LICENSE", "LICENCE", "COPYING")) for p in files):
			raise RuntimeError(f"No license found: {key}")
		notice.append(key)
		for path in sorted(files):
			dest = target / key / path.relative_to(root)
			dest.parent.mkdir(parents=True, exist_ok=True)
			shutil.copy2(path, dest)
			notice.append("  " + dest.relative_to(app).as_posix())
	(app / "THIRD-PARTY-NOTICES.txt").write_text("\n".join(notice) + "\n", encoding="utf-8")
	print("\n".join(notice))
	# CI から実際の配布ライセンス原文を確認できるようにする。
	for path in sorted(target.rglob("*")):
		if path.is_file() and path.name.upper().startswith(("LICENSE", "LICENCE", "COPYING", "COPYRIGHT", "NOTICE", "PATENTS")):
			print("BEGIN LICENSE " + path.relative_to(target).as_posix())
			print(path.read_text(encoding="utf-8", errors="replace"))
			print("END LICENSE " + path.relative_to(target).as_posix())


def build_desktop(repo, root, env, ldflags, identifier):
	# ソースツリーに生成物を残さず、Windows 版だけにアイコンと DPI 情報を埋め込む。
	with tempfile.TemporaryDirectory(dir=repo / "dist") as temp:
		work = Path(temp)
		shutil.copytree(repo / "cmd" / "vrcws-gui", work / "gui")
		resource = work / "gui" / "rsrc_windows_amd64.syso"
		subprocess.run(["go", "run", "./tools/windows-resource", str(resource), identifier], cwd=repo, check=True)
		subprocess.run(["go", "build", "-trimpath", "-ldflags", ldflags + " -H=windowsgui",
			"-o", str(root / "VRCWorldStorage.exe"), "./" + (work / "gui").relative_to(repo).as_posix()],
			cwd=repo, env=env, check=True)


def main():
	parser = argparse.ArgumentParser()
	parser.add_argument("--full", action="store_true", help="run all historical package regression checks")
	full = parser.parse_args().full
	repo = Path(__file__).resolve().parents[1]
	sha = subprocess.check_output(["git", "rev-parse", "HEAD"], cwd=repo, text=True).strip()
	stamp = datetime.datetime.now(datetime.timezone(datetime.timedelta(hours=9)))
	version = "v0.0.1"
	identifier = f"{version}.{stamp:%Y%m%d-%H%M%S}.{sha[:7]}"
	dist = repo / "dist"
	dist.mkdir(exist_ok=True)
	target = dist / f"VRCWorldStorage.{identifier}.zip"
	with tempfile.TemporaryDirectory() as tmp:
		root = Path(tmp)
		app = root / "_app"
		app.mkdir()
		env = dict(os.environ, GOOS="windows", GOARCH="amd64", CGO_ENABLED="0")
		ldflags = f"-X github.com/hatolife/VRCWorldStorage/internal/buildinfo.Commit={sha[:7]} -X github.com/hatolife/VRCWorldStorage/internal/buildinfo.Timestamp={stamp:%Y%m%d-%H%M%S}"
		# 共通依存のビルドを一度の Go コマンドにまとめる。
		commands = ["./cmd/" + p.name for p in sorted((repo / "cmd").iterdir()) if p.is_dir() and p.name != "vrcws-gui"]
		subprocess.run(["go", "build", "-trimpath", "-ldflags", ldflags, "-o", str(app) + os.sep, *commands], cwd=repo, env=env, check=True)
		build_desktop(repo, root, env, ldflags, identifier)
		shutil.copy2(repo / "LICENSE", app / "LICENSE")
		copy_licenses(repo, app, env)
		shutil.copytree(repo / "docs", app / "docs")
		(app / "build-info.json").write_text(json.dumps({"version": version, "timestamp": stamp.isoformat(), "commit": sha, "os": "windows", "arch": "amd64", "identifier": identifier}, indent="\t") + "\n", encoding="utf-8")
		shutil.copy2(repo / "docs" / "initial" / "desktop.md", root / "GUI.md")
		(root / "README.txt").write_text("VRCWorldStorage v0.0.1 開発版\nVRCWorldStorage.exe を起動してください。使い方は GUI.md をご覧ください。\n_app は同じ場所に置いてください。配布ごとに保存データは独立します。\n00 - check-all.bat は通信を含む開発用試験です。詳細は CHECK.md / USAGE.md を参照してください。\n", encoding="utf-8-sig")
		write_bat(root / "03 - config-ui.bat", '"%~dp0_app\\vrcws.exe" --root "%~dp0." config ui')
		write_bat(root / "00 - check-all.bat", 'if "%VRCWS_CI_OFFLINE%"=="1" (\n\t"%~dp0_app\\vrcws.exe" --root "%~dp0." check --no-explorer\n) else (\n\t"%~dp0_app\\vrcws.exe" --root "%~dp0." check --apply\n)')
		write_bat(root / "12 - prepare-local.bat", '"%~dp0_app\\vrcws.exe" --root "%~dp0." prepare-local')
		write_bat(root / "13 - open-favorites.bat", 'if exist "%~dp0favorites\\." (\n\tstart "" "%~dp0favorites"\n) else (\n\t>&2 echo Run 12 - prepare-local.bat first.\n\tcmd /c exit 1\n)')
		write_bat(root / "14 - fetch-thumbnails.bat", 'if "%VRCWS_CI_OFFLINE%"=="1" (\n\t"%~dp0_app\\vrcws.exe" --root "%~dp0." fetch-thumbnails\n) else (\n\t"%~dp0_app\\vrcws.exe" --root "%~dp0." fetch-thumbnails --apply\n)')
		write_bat(root / "15 - api-probe.bat", 'if "%VRCWS_CI_OFFLINE%"=="1" (\n\t"%~dp0_app\\vrcws.exe" --root "%~dp0." api-probe\n) else (\n\t"%~dp0_app\\vrcws.exe" --root "%~dp0." api-probe --apply\n)')
		write_bat(root / "16 - auth-session.bat", 'if "%VRCWS_CI_OFFLINE%"=="1" (\n\t"%~dp0_app\\vrcws.exe" --root "%~dp0." auth-session\n) else (\n\t"%~dp0_app\\vrcws.exe" --root "%~dp0." auth-session --apply\n)')
		write_bat(root / "17 - auth-control.bat", 'if "%VRCWS_CI_OFFLINE%"=="1" (\n\t"%~dp0_app\\vrcws.exe" --root "%~dp0." auth self-test\n) else (\n\t"%~dp0_app\\vrcws.exe" --root "%~dp0." auth control\n)')
		(root / "USAGE.md").write_text((repo / "docs" / "initial" / "operations.md").read_text(encoding="utf-8").replace("(real-machine-check.md)", "(CHECK.md)"), encoding="utf-8")
		(root / "CHECK.md").write_text((repo / "docs" / "initial" / "real-machine-check.md").read_text(encoding="utf-8").replace("(operations.md)", "(USAGE.md)"), encoding="utf-8")
		with zipfile.ZipFile(target, "x", compression=zipfile.ZIP_DEFLATED) as z:
			for path in sorted(root.rglob("*")):
				if path.is_file():
					z.write(path, path.relative_to(root).as_posix())
	with zipfile.ZipFile(target) as z:
		names = set(z.namelist())
		assert {"VRCWorldStorage.exe", "GUI.md"} <= names
		assert "_app/vrcws-gui.exe" not in names
		assert not any(n.startswith(("data/", "favorites/")) for n in names)
		assert any("go-webview2@" in n and n.endswith("/webviewloader/LICENSE") for n in names)
		for expected in ("_app/THIRD-PARTY-NOTICES.txt", "_app/licenses/Go/LICENSE", "_app/vrcws-vrcx0-export.exe", "USAGE.md", "CHECK.md", "_app/vrcws-image.exe", "_app/vrcws-favorites.exe", "_app/vrcws-mock.exe", "12 - prepare-local.bat", "13 - open-favorites.bat", "_app/vrcws-prepare-local.exe", "14 - fetch-thumbnails.bat", "_app/vrcws-fetch-thumbnails.exe", "15 - api-probe.bat", "_app/vrcws-api-probe.exe", "16 - auth-session.bat", "_app/vrcws-auth-session.exe", "17 - auth-control.bat", "_app/vrcws-auth.exe"):
			if expected not in names:
				raise RuntimeError(f"Missing package entry: {expected}")
		bats = [name for name in names if name.endswith(".bat")]
		# 配布 BAT の全番号が一括確認に登録されていることを検証する。
		import re
		numbers = [re.fullmatch(r"(\d{2}) - .+\.bat", name).group(1) for name in bats]
		assert len(numbers) == len(set(numbers)) and "00" in numbers
		check_numbers = re.findall(r's\.step\("(\d{2})",', (repo / "cmd" / "vrcws-check" / "main.go").read_text(encoding="utf-8"))
		assert sorted(check_numbers) == sorted(n for n in numbers if n != "00"), (numbers, check_numbers)
		regression_numbers = re.findall(r's\.regression\("(\d{2})",', (repo / "cmd" / "vrcws-check" / "main.go").read_text(encoding="utf-8"))
		assert not set(regression_numbers) & set(check_numbers)
		for name in bats:
			content = z.read(name)
			# BAT はクリック用の入口であり、位置引数を受け取らない。
			assert not re.search(rb"%(?:\*|~[a-zA-Z]*[1-9]|[1-9])", content), name
			assert content.startswith(BAT_HEADER.replace("\n", "\r\n").encode("ascii"))
			assert content.endswith(BAT_FOOTER.replace("\n", "\r\n").encode("ascii"))
		if z.testzip() is not None:
			raise RuntimeError("Corrupt package")
	if os.name == "nt":
		with tempfile.TemporaryDirectory() as tmp:
			# 展開先とカレントディレクトリが異なる状態で BAT を実行する。
			root = Path(tmp) / "展開先 with spaces"
			with zipfile.ZipFile(target) as z:
				z.extractall(root)
			env = {k: v for k, v in os.environ.items() if not k.startswith("VRCWS_")}
			env["VRCWS_NO_PAUSE"] = "1"
			# CI では実サービスに接続せず、BAT 自体には引数を渡さない。
			env["VRCWS_CI_OFFLINE"] = "1"
			# 実ユーザーの DB に触れない隔離された標準配置を使用する。
			appdata = Path(tmp) / "模擬 AppData"
			env["APPDATA"] = str(appdata)
			# 実際の配布 EXE を使用し、合成 DB から分類復元まで試験する。
			exe = root / "_app" / "vrcws.exe"
			def run(*args, work_root=root):
				p = subprocess.run([str(exe), "--root", str(work_root), *args], cwd=tmp, env=env, capture_output=True, encoding="utf-8", timeout=120)
				if p.returncode:
					raise RuntimeError(f"{args}: {p.stderr}")
				return json.loads(p.stdout)
			db = Path(tmp) / "合成 DB.sqlite3"
			id1 = "wrld_00000000-0000-0000-0000-000000000001"
			with closing(sqlite3.connect(db)) as conn, conn:
				conn.executescript("""
				CREATE TABLE favorite_world(id INTEGER PRIMARY KEY,created_at TEXT,world_id TEXT,group_name TEXT,sort_order INTEGER);
				CREATE TABLE cache_world(id TEXT PRIMARY KEY,added_at TEXT,author_id TEXT,author_name TEXT,created_at TEXT,description TEXT,image_url TEXT,name TEXT,release_status TEXT,thumbnail_image_url TEXT,updated_at TEXT,version INTEGER);
				""")
				conn.execute("INSERT INTO favorite_world VALUES(1,NULL,?,?,0)", (id1, "景観"))
				conn.execute("INSERT INTO cache_world(id,name,thumbnail_image_url,release_status) VALUES(?,?,?,?)", (id1, "星空", "https://api.vrchat.cloud/api/1/image/file_00000000-0000-0000-0000-000000000001/3/256", "public"))
			before = db.read_bytes()
			# 両方の BAT が引数なしで標準配置から読み取れることを確認する。
			for folder, filename in (("VRCX", "VRCX.sqlite3"), ("VRCX-0", "VRCX-0.sqlite3")):
				dest = appdata / folder / filename
				dest.parent.mkdir(parents=True)
				shutil.copy2(db, dest)
			# 通常の CI は新規展開から現行 BAT の一括実行を一度だけ確認する。
			assert not (root / "favorites").exists()
			p = subprocess.run(["cmd.exe", "/d", "/c", "call", str(root / "00 - check-all.bat")], cwd=tmp, env=env, capture_output=True, encoding="utf-8", timeout=240, check=True)
			assert "ERRORLEVEL=0" in p.stderr.splitlines()
			assert f"PASS={len(check_numbers)} FAIL=0 SKIP=0" in p.stdout, p.stdout
			report = next((root / "data" / "check-runs").glob("check-*"))
			results = json.loads((report / "summary.json").read_text(encoding="utf-8"))
			assert [r["number"] for r in results] == sorted(check_numbers) and all(r["status"] == "PASS" for r in results)
			share = (report / "share-report.txt").read_text(encoding="utf-8")
			assert f"Build: {identifier}" in share and f"PASS={len(check_numbers)} FAIL=0 SKIP=0 UNKNOWN=0" in share
			assert all(f"{n} PASS" in share for n in check_numbers)
			assert str(root) not in share and "wrld_" not in share and "usr_" not in share
			assert len(list((report / "library" / "favorites").rglob("*.url"))) == 1
			# Verify the single-world command before and after saving an offline fixture.
			library_root = report / "library"
			one = run("fetch-thumbnails", "--world-id", id1, work_root=library_root)
			assert one["Eligible"] == 1 and one["Requests"] == 0
			demo = run("mock", "demo", work_root=report / "gui-fixture")
			picture = Path(demo["Root"]) / "data" / "worlds" / id1 / "images" / "thumbnail" / "original.png"
			run("image", "save", id1, "thumbnail", str(picture), work_root=library_root)
			one = run("fetch-thumbnails", "--world-id", id1, work_root=library_root)
			assert one["Eligible"] == 0 and one["Existing"] == 1 and one["Requests"] == 0
			# 同じ ZIP の合成データを、非表示の実ウィンドウで読み取る。外部接続は無効。
			subprocess.run([str(root / "VRCWorldStorage.exe"), "--root", str(report / "library"), "--smoke"],
				cwd=tmp, env=env, timeout=105, check=True)
			assert any("WebView2 local image decoded" in log.read_text(encoding="utf-8")
				for log in (library_root / "data" / "logs").glob("*/vrcws-gui.*.log"))
			print("Packaged WebView2 library and local preview passed")
			preview = json.loads((report / "14-preview.stdout.json").read_text(encoding="utf-8"))
			assert preview["Eligible"] == 1 and preview["Requests"] == 0, preview
			probe = json.loads((report / "15.stdout.json").read_text(encoding="utf-8"))
			assert probe["Requests"] == 0 and not probe["Authenticated"], probe
			auth = json.loads((report / "16.stdout.json").read_text(encoding="utf-8"))
			assert auth["Mode"] == "offline" and not auth["Authenticated"] and not auth["Snapshot"], auth
			# 認証開始の拒否では常駐認証に接続しないことを配布 EXE で確認する。
			decline_root = Path(tmp) / "declined authentication"
			decline_root.mkdir()
			for answer in ("n\n", "\n"):
				p = subprocess.run([str(root / "_app" / "vrcws-auth-session.exe"), "--root", str(decline_root), "--apply", "--read-only"], cwd=tmp, env=env, input=answer, capture_output=True, encoding="utf-8", timeout=20, check=True)
				declined = json.loads(p.stdout)
				assert declined["Cancelled"] and not declined["Authenticated"] and not declined["SessionRetained"] and not declined["Snapshot"] and not declined["AuthBrokerPID"] and not declined["AuthBrokerBuild"] and not declined["Stopped"], declined
				assert "常駐認証プロセスに接続します" not in p.stderr
			assert not (decline_root / "favorites").exists() and not (decline_root / "data" / "raw" / "vrchat").exists()
			broker = json.loads((report / "17-fixture.stdout.json").read_text(encoding="utf-8"))
			assert broker["Verified"] and broker["Protocol"] == 1, broker
			assert not (root / "favorites").exists()
			assert (appdata / "VRCX" / "VRCX.sqlite3").read_bytes() == before
			assert (appdata / "VRCX-0" / "VRCX-0.sqlite3").read_bytes() == before
			print("Extracted ZIP current checks passed")
			if not full:
				print(target)
				return
			# 旧 BAT は配布せず、同じ独立 EXE の詳細回帰試験を保持する。
			assert Path(run("doctor")["root"]).resolve() == root.resolve()
			subprocess.run([str(exe), "--root", str(root), "config", "init"], cwd=tmp, env=env, capture_output=True, check=True)
			config = json.loads((root / "data" / "config.json").read_text(encoding="utf-8"))
			assert config["import"] == {"vrcxPath": str(appdata / "VRCX" / "VRCX.sqlite3"), "vrcx0Path": str(appdata / "VRCX-0" / "VRCX-0.sqlite3")}
			snapshot = run("vrcx-export")["path"]
			run("raw", "verify", snapshot)
			assert run("archive-import", snapshot)["created"] == 1
			plan = run("favorites", "import-plan", snapshot)
			run("favorites", "import-apply", snapshot, plan["digest"])
			assert len(run("favorites", "scan")["entries"]) == 1
			# 別取得元との重複は計画段階で検出する。
			snapshot0 = run("vrcx0-export")["path"]
			run("raw", "verify", snapshot0)
			run("archive-import", snapshot0)
			assert run("favorites", "import-plan", snapshot0)["conflicts"]
			# 旧ビルドからの原本再利用を隔離した作業ルートで確認する。
			old_id = "v0.0.1.20000101-000000.0000001"
			old = Path(tmp) / ("VRCWorldStorage." + old_id)
			(old / "_app").mkdir(parents=True)
			(old / "_app" / "build-info.json").write_text(json.dumps({"version": "v0.0.1", "timestamp": "2000-01-01T00:00:00+09:00", "commit": "0000001" + "0" * 33, "identifier": old_id, "os": "windows", "arch": "amd64"}), encoding="utf-8")
			old_snapshot = old / "data" / "raw" / "vrcx" / Path(snapshot).name
			shutil.copytree(snapshot, old_snapshot)
			reuse_root = Path(tmp) / "reuse test"
			reuse_root.mkdir()
			reused = run("raw-reuse", "--from", str(old), "--source", "vrcx", work_root=reuse_root)
			assert reused["reused"]
			run("raw", "verify", reused["path"], work_root=reuse_root)
			for name in ("manifest.json", "favorites.json"):
				assert (Path(reused["path"]) / name).read_bytes() == (Path(snapshot) / name).read_bytes()
				assert (old_snapshot / name).read_bytes() == (Path(snapshot) / name).read_bytes()
			shortcut = next((root / "favorites" / "Local").rglob("*.url"))
			shortcut.unlink()
			assert run("favorites", "diff")["warning"]
			run("favorites", "restore", "current")
			assert not shortcut.exists()
			run("favorites", "restore", "current", "--apply")
			assert shortcut.is_file()
			assert db.read_bytes() == before
			assert (appdata / "VRCX" / "VRCX.sqlite3").read_bytes() == before
			assert (appdata / "VRCX-0" / "VRCX-0.sqlite3").read_bytes() == before
			result = run("mock", "demo")
			assert result["Verified"] and result["Recovered"] and result["Worlds"] == 2 and result["Operations"] == 4
			assert (Path(result["Root"]) / "data" / "sync" / "mock-journal.json").is_file()
			run("raw", "verify", result["Snapshot"])
			assert (Path(result["Root"]) / "data" / "sync" / "verified-baseline.json").is_file()
			# 模擬試験の合成 PNG を使い、配布画像 EXE と既存参照修復を確認する。
			image = Path(result["Root"]) / "data" / "worlds" / id1 / "images" / "thumbnail" / "original.png"
			run("image", "save", id1, "thumbnail", str(image))
			icon = Path(run("image", "icon", id1))
			assert icon.is_file()
			run("favorites", "repair-icons", "--apply")
			assert str(icon) in shortcut.read_text(encoding="utf-8")
			assert not run("favorites", "unassigned")
			assert len(run("favorites", "scan")["entries"]) == 1
			# 必要時は旧試験も含めて全番号を検証する。
			p = subprocess.run([str(exe), "--root", str(root), "check", "--full", "--no-explorer"], cwd=tmp, env=env, capture_output=True, encoding="utf-8", timeout=240, check=True)
			all_numbers = sorted(check_numbers + regression_numbers)
			assert f"PASS={len(all_numbers)} FAIL=0 SKIP=0" in p.stdout, p.stdout
			reports = list((root / "data" / "check-runs").glob("check-*"))
			assert len(reports) == 2
			for report in reports:
				results = json.loads((report / "summary.json").read_text(encoding="utf-8"))
				assert [r["number"] for r in results] in (sorted(check_numbers), all_numbers)
				assert all(r["status"] == "PASS" for r in results)
			assert shortcut.is_file()
			assert (appdata / "VRCX" / "VRCX.sqlite3").read_bytes() == before
			assert (appdata / "VRCX-0" / "VRCX-0.sqlite3").read_bytes() == before
			# 新規展開から実データ相当の操作フォルダを一括準備する。
			library = Path(tmp) / "実用フォルダ"
			with zipfile.ZipFile(target) as z:
				z.extractall(library)
			cache = appdata / "VRCX" / "ImageCache" / "file_00000000-0000-0000-0000-000000000001" / "3.png"
			cache.parent.mkdir(parents=True)
			shutil.copy2(image, cache)
			cache_bytes = cache.read_bytes()
			def prepare():
				p = subprocess.run(["cmd.exe", "/d", "/c", "call", str(library / "12 - prepare-local.bat")], cwd=tmp, env=env, capture_output=True, encoding="utf-8", timeout=120, check=True)
				assert "ERRORLEVEL=0" in p.stderr.splitlines()
				return json.loads(p.stdout)
			r = prepare()
			assert r["Worlds"] == 1 and r["Shortcuts"]["Added"] == 1 and r["Icons"] == 1 and r["MissingImages"] == 0, r
			link = next((library / "favorites" / "Local").rglob("*.url"))
			assert link.name == "星空.url", link
			assert "IconFile=" in link.read_text(encoding="utf-8")
			moved = library / "favorites" / "Local" / "moved.url"
			link.rename(moved)
			r = prepare()
			assert r["Shortcuts"]["Added"] == 0 and r["Shortcuts"]["AlreadyClassified"] == 1 and moved.is_file(), r
			assert len(list((library / "favorites").rglob("*.url"))) == 1
			assert cache.read_bytes() == cache_bytes
			assert (appdata / "VRCX" / "VRCX.sqlite3").read_bytes() == before
			# 画像がキャッシュにない場合も分類は準備できる。
			cache.unlink()
			missing_root = Path(tmp) / "missing image"
			missing_root.mkdir()
			r = run("prepare-local", "--source", "vrcx0", work_root=missing_root)
			assert r["Shortcuts"]["Added"] == 1 and r["Icons"] == 0 and r["MissingImages"] == 1, r
			# 14 の既定動作は外部通信を行わず、対象数だけを返す。
			p = subprocess.run(["cmd.exe", "/d", "/c", "call", str(library / "14 - fetch-thumbnails.bat")], cwd=tmp, env=env, capture_output=True, encoding="utf-8", timeout=120, check=True)
			assert "ERRORLEVEL=0" in p.stderr.splitlines()
			r = json.loads(p.stdout)
			assert r["Existing"] == 1 and r["Requests"] == 0 and r["Eligible"] == 0, r
			r = run("fetch-thumbnails", work_root=missing_root)
			assert r["Eligible"] == 1 and r["Requests"] == 0 and r["Deferred"] == 1, r
			assert not (missing_root / "data" / "worlds" / id1 / "images").exists()
			print("Extracted ZIP end-to-end offline and mock workflow passed")
	print(target)


if __name__ == "__main__":
	main()
