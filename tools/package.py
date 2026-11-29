#!/usr/bin/env python3
"""Windows 用開発 ZIP を作成する。"""
import datetime
import json
import os
from pathlib import Path
import shutil
import subprocess
import tempfile
import zipfile


def main():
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
		for cmd in sorted((repo / "cmd").iterdir()):
			if cmd.is_dir() and (cmd / "main.go").exists():
				subprocess.run(["go", "build", "-trimpath", "-ldflags", ldflags, "-o", str(app / (cmd.name + ".exe")), "./cmd/" + cmd.name], cwd=repo, env=env, check=True)
		shutil.copy2(repo / "LICENSE", app / "LICENSE")
		shutil.copytree(repo / "docs", app / "docs")
		(app / "build-info.json").write_text(json.dumps({"version": version, "timestamp": stamp.isoformat(), "commit": sha, "os": "windows", "arch": "amd64", "identifier": identifier}, indent="\t") + "\n", encoding="utf-8")
		(root / "README.txt").write_text("Development build. v0.0.1. No backward compatibility.\nRun 01 - doctor.bat to inspect the environment. Run 02 - config-init.bat to create settings. Run 03 - config-ui.bat and open the printed URL.\n", encoding="utf-8")
		(root / "01 - doctor.bat").write_bytes(b'@echo off\r\n"%~dp0_app\\vrcws.exe" --root "%~dp0." doctor\r\nexit /b %errorlevel%\r\n')
		(root / "02 - config-init.bat").write_bytes(b'@echo off\r\n"%~dp0_app\\vrcws.exe" --root "%~dp0." config init\r\nexit /b %errorlevel%\r\n')
		(root / "03 - config-ui.bat").write_bytes(b'@echo off\r\n"%~dp0_app\\vrcws.exe" --root "%~dp0." config ui\r\nexit /b %errorlevel%\r\n')
		with zipfile.ZipFile(target, "x", compression=zipfile.ZIP_DEFLATED) as z:
			for path in sorted(root.rglob("*")):
				if path.is_file():
					z.write(path, path.relative_to(root).as_posix())
	print(target)


if __name__ == "__main__":
	main()
