"""Offline GUI regression: real Go service, real CLI tools, synthetic SQLite only."""
import argparse
import json
import mimetypes
import os
from pathlib import Path
import sqlite3
import subprocess
import tempfile
from urllib.parse import urlsplit

from playwright.sync_api import sync_playwright, expect

REPO = Path(__file__).resolve().parents[1]
UI = REPO / "cmd" / "vrcws-gui" / "ui"
ORIGIN = "https://vrcws.invalid/"
NAMES = ["水鏡の庭", "夜行列車 Midnight", "Orbit Station", "黎明の岬", "Nebula Room", "温室の午後", "Blue Terrace", "雨の喫茶店", "遠い夏の海", "静寂の森", "Atelier 12", "凪の音", "月面キャンプ", "冬の図書室", "花火大会", "おやすみラウンジ", "月の裏側", "旅人の宿", "カフェ & バー", "風の通り道", "屋上庭園", "雪の街", "Mirror <img src=x onerror=alert(1)>"]


def fixture(appdata):
    file = appdata / "VRCX" / "VRCX.sqlite3"
    file.parent.mkdir(parents=True, exist_ok=True)
    db = sqlite3.connect(file)
    db.executescript("""
        CREATE TABLE favorite_world(id INTEGER PRIMARY KEY,created_at TEXT,world_id TEXT,group_name TEXT,sort_order INTEGER);
        CREATE TABLE cache_world(id TEXT PRIMARY KEY,added_at TEXT,author_id TEXT,author_name TEXT,created_at TEXT,description TEXT,image_url TEXT,name TEXT,release_status TEXT,thumbnail_image_url TEXT,updated_at TEXT,version INTEGER);
    """)
    for i, name in enumerate(NAMES):
        wid = f"wrld_00000000-0000-0000-0000-{i+1:012}"
        group = ["景色・写真", "チル", "音楽", "ゲーム"][i % 4]
        author = ["minato", "Aoi", "lumen", "Shiori", "凪", "アトリエ 03"][i % 6]
        db.execute("INSERT INTO favorite_world VALUES(?,?,?,?,?)", (i+1, f"2026-10-{30-i:02}T01:00:00Z", wid, group, i))
        db.execute("INSERT INTO cache_world(id,name,author_name,description,release_status,thumbnail_image_url,updated_at) VALUES(?,?,?,?,?,?,?)",
                   (wid, name, author, f"静かな時間を過ごすためのワールドです。\n{group} / サンプル {i+1}", "public" if i != 7 else "private",
                    f"https://api.vrchat.cloud/api/1/image/file_00000000-0000-0000-0000-{i+1:012}/3/256", "2026-09-14T12:00:00Z"))
    db.commit()
    db.close()
    return file


def test(page, proc, root, screenshots):
    errors = []
    requests = []
    simulated = []
    pending = False
    sample_id = "wrld_00000000-0000-0000-0000-000000000001"
    move = {"id":sample_id, "from":"world:worlds1", "to":"world:worlds2"}
    page.on("pageerror", lambda error: errors.append(str(error)))
    page.on("dialog", lambda dialog: (errors.append("unexpected dialog"), dialog.dismiss()))
    page.set_default_timeout(12000)
    page.set_viewport_size({"width": 1390, "height": 850})

    def serve(route):
        req = route.request
        if not req.url.startswith(ORIGIN):
            requests.append(req.url)
            route.abort()
            return
        name = urlsplit(req.url).path[1:] or "index.html"
        if name not in ("index.html", "icons.js", "app.js", "mark.svg", "app.css"):
            route.fulfill(status=404, body="Not found")
            return
        mime = mimetypes.guess_type(name)[0]
        if name.endswith(".js"):
            mime = "text/javascript"
        route.fulfill(path=str(UI/name), content_type=mime+"; charset=utf-8", headers={"Content-Security-Policy": "default-src 'none'; script-src 'self'; style-src 'self'; img-src 'self' data:; connect-src 'none'; base-uri 'none'; form-action 'none'"})

    def call(msg):
        if msg in ("ready", "dirty", "clean"):
            return None
        if msg == "ui-error":
            errors.append(msg)
            return None
        q=json.loads(msg)
        action=q["action"]
        # Simulate the prompts only. The Go fixture itself cannot access a live broker.
        if action in ("official","sync","session","login","logout","resume","rollback","recovery"):
            simulated.append(q)
            if action=="official":
                result={"changes":[move],"token":"fake-plan","count":2,"favorites":1,"groups":2}
            elif action=="recovery":
                result={"changes":[move],"token":"fake-journal","unknown":True,"done":0,"count":2,
                        "unconfirmed":dict(move,to=""),"original":move["from"],"rollback":[]}
            elif action=="session":
                result="authenticated" if any(x["action"]=="login" for x in simulated) else "disconnected"
            else:
                result=True
            return {"seq":q["seq"],"result":result}
        proc.stdin.write(msg+"\n")
        proc.stdin.flush()
        response=json.loads(proc.stdout.readline())
        if action=="library" and pending:
            response["result"]["pending"]={"done":0,"count":2,"unknown":True,"changes":[move]}
        return response

    page.route("**/*", serve)
    page.expose_function("guiFixtureCall", call)
    page.add_init_script("""
        window.chrome=window.chrome||{};
        let download;
        window.chrome.webview={postMessage:message=>{
            if(message.startsWith('{')){
                const q=JSON.parse(message)
                if(q.action==='thumbnails'&&q.limit>0){download=q.seq;return}
                if(q.action==='cancelImages'&&download){
                    window.receiveDesktop({seq:q.seq,result:true})
                    window.receiveDesktop({seq:download,result:{Cancelled:true,Downloaded:3}})
                    download=null
                    return
                }
            }
            window.guiFixtureCall(message).then(data=>{if(data)window.receiveDesktop(data)})
        }};
    """)
    def shot(name):
        if screenshots:
            screenshots.mkdir(parents=True, exist_ok=True)
            page.mouse.move(2,2)
            if name!="failed":
                expect(page.locator("#toast.visible")).to_have_count(0)
                page.wait_for_function("""() => Array.from(document.querySelectorAll('[data-art]')).every(el=>{
                    const r=el.getBoundingClientRect()
                    const box=el.closest('#scroll').getBoundingClientRect()
                    return r.top>=box.bottom || r.bottom<=box.top || !r.width || !!el.querySelector('.placeholder')
                })""")
            page.screenshot(path=str(screenshots/(name+".png")), animations="disabled")
    def click(action, parent=""):
        page.locator(f'{parent} [data-action="{action}"]').first.click()

    def submit(text):
        page.locator('#modal button[type=submit]').filter(has_text=text).click()

    def heading(text):
        expect(page.locator("#dialogTitle")).to_contain_text(text)

    def closed():
        expect(page.locator("#modal")).not_to_be_visible()

    try:
        page.goto(ORIGIN)
        expect(page.locator(".welcome")).to_be_visible()
        shot("start")
        click("source",".welcome")
        heading("VRCX")
        submit("取り込む")
        closed()
        cards = page.locator(".card")
        expect(cards).to_have_count(len(NAMES))
        expect(page.locator(".card-body strong").first).to_have_text(NAMES[0])
        shot("library")
        page.locator("#search").fill("Ａｏｉ  列車")
        expect(cards).to_have_count(1)
        page.locator("#search").fill("")
        page.locator("#filter").select_option("private")
        expect(cards).to_have_count(1)
        page.locator("#filter").select_option("all")
        expect(cards).to_have_count(len(NAMES))
        click("world")
        expect(page.locator("#detail h2")).to_have_text(NAMES[0])
        click("pin","#detail")
        expect(page.locator('#detail [data-action=pin]')).to_have_attribute("aria-pressed","true")
        expect(page.locator('button[data-path=pinned] small')).to_have_text("1")
        click("imageOne","#detail")
        heading("ワールド画像")
        expect(page.locator("#modal")).to_contain_text(NAMES[0])
        expect(page.locator(".summary dd").first).to_have_text("1 件")
        expect(page.locator("input[name=limit]")).to_have_count(0)
        click("closeDialog")
        click("editNote")
        page.locator("textarea").fill("秋にまた訪れたい。\n朝焼けの時間に写真を撮る。")
        page.keyboard.press("Escape")
        expect(page.locator("#discard")).to_be_visible()
        click("keepEditing")
        page.locator("input[name=tags]").fill("写真、朝焼け")
        submit("保存")
        closed()
        expect(page.locator('#detail .chips button')).to_have_count(2)
        shot("detail")
        click("editNote")
        page.locator("textarea").fill("秋にまた訪れたい。\n<script>bad()</script>")
        submit("保存")
        closed()
        click("closeDetail")
        click("list")
        expect(page.locator(".cards.list")).to_be_visible()
        shot("list")
        click("grid")
        click("newFolder")
        page.locator("input[name=folder]").fill("週末の候補")
        submit("内容を確認")
        submit("作成する")
        closed()
        expect(page.locator('[data-path="Local/週末の候補"]')).to_be_visible()
        cards.nth(2).drag_to(page.locator('[data-drop="Local/週末の候補"]'))
        heading("分類の変更を確認")
        expect(page.locator(".change")).to_have_count(1)
        click("closeDialog")
        assert not list((root/"favorites"/"Local"/"週末の候補").glob("*.url"))
        page.locator('.card-main').nth(2).click(modifiers=["Control"])
        expect(page.locator("#batch")).to_contain_text("1 件を選択")
        page.keyboard.press("Escape")
        click("many")
        page.locator('.pick').nth(0).click()
        page.locator('.pick').nth(1).click()
        click("move")
        page.locator("select[name=destination]").select_option("Local/週末の候補")
        submit("内容を確認")
        expect(page.locator(".change")).to_have_count(2)
        shot("review")
        submit("移動する")
        closed()
        assert len(list((root/"favorites"/"Local"/"週末の候補").glob("*.url")))==2
        page.locator('button[data-path="Local/週末の候補"]').click()
        expect(cards).to_have_count(2)
        click("world")
        click("detach","#detail")
        submit("分類から外す")
        closed()
        expect(cards).to_have_count(1)
        click("history")
        heading("バックアップ")
        page.locator('button[data-key=previous]').click()
        submit("復元する")
        closed()
        expect(cards).to_have_count(2)
        click("settings")
        page.locator("select[name=theme]").select_option("light")
        submit("設定を保存")
        closed()
        page.locator('button[data-path=all]').click()
        expect(page.locator("html")).to_have_attribute("data-theme","light")
        shot("light")
        click("images")
        heading("ワールド画像")
        expect(page.locator('input[name=limit]')).to_have_value("20")
        submit("取得する")
        page.get_by_role("button",name="画像の取得を中止").click()
        closed()
        expect(page.locator("#toast")).to_contain_text("3 件")
        click("sync")
        heading("同期")
        submit("公式から取得")
        heading("読み取る")
        click("closeDialog")
        assert not simulated
        click("sync")
        click("session")
        heading("認証の管理")
        submit("認証を開始")
        expect(page.locator("#modal")).to_contain_text("認証済み")
        click("logout")
        heading("常駐認証の終了")
        click("closeDialog")
        assert [x["action"] for x in simulated]==["session","login","session"]
        click("sync")
        submit("公式から取得")
        submit("読み取りを開始")
        heading("公式への変更予定")
        expect(page.locator(".change")).to_contain_text("グループ 2")
        submit("公式に反映")
        heading("公式への変更予定")
        click("closeDialog")
        closed()
        assert [x["action"] for x in simulated][-1]=="official"
        assert not any(x["action"]=="sync" for x in simulated)
        pending=True
        page.reload()
        click("sync",".alert")
        heading("未完了の同期を確認")
        expect(page.locator("#modal")).to_contain_text("結果が未確定")
        expect(page.locator("#modal")).to_contain_text("元の状態は「VRChat / グループ 1」")
        page.locator("select[name=mode]").select_option("rollback")
        submit("実行")
        heading("未完了の同期を確認")
        click("closeDialog")
        assert simulated[-1]["action"]=="recovery"
        pending=False
        page.reload()
        expect(cards).to_have_count(len(NAMES))
        page.keyboard.press("Control+k")
        expect(page.locator("#search")).to_be_focused()
        page.locator("#search").fill("朝焼け 秋")
        expect(cards).to_have_count(1)
        click("world")
        expect(page.locator("#detail")).to_contain_text("<script>bad()</script>")
        expect(page.locator("#detail script")).to_have_count(0)
        click("editNote")
        page.locator("textarea").fill("秋にまた訪れたい。\n朝焼けの時間に写真を撮る。")
        submit("保存")
        closed()
        click("closeDetail")
        page.locator("#search").fill("")
        for w,h in [(820,530),(1024,640),(1130,720),(1600,900)]:
            page.set_viewport_size({"width":w,"height":h})
            click("world")
            expect(page.locator("#detail")).to_be_visible()
            shot("size"+str(w))
            assert page.evaluate("""() => ['.topbar','#scroll','#toolbar','.split','.detail-scroll'].every(sel=>{
              const el=document.querySelector(sel);return el.scrollWidth<=el.clientWidth+1
            })"""), f"layout overflowing at {w}"
            click("closeDetail")
        assert not errors, errors
        assert not requests, requests
        print("Desktop fixture passed: import, search, edit, move, restore, settings, reload, layout and offline boundary.")
    except Exception:
        shot("failed")
        print("UI errors",errors)
        print(page.locator("body").inner_text()[-700:])
        raise


def main():
    parser=argparse.ArgumentParser()
    parser.add_argument("--channel",default=None)
    parser.add_argument("--screenshots",type=Path)
    parser.add_argument("--bin",type=Path)
    args=parser.parse_args()
    with tempfile.TemporaryDirectory() as t, sync_playwright() as pw:
        tmp=Path(t)
        files=args.bin.resolve() if args.bin else tmp/"tools"
        if not args.bin:
            files.mkdir()
            subprocess.run(["go","build","-o",str(files/"vrcws-prepare-local.exe"),"./cmd/vrcws-prepare-local"],cwd=REPO,check=True)
        server=tmp/"bridge.exe"
        subprocess.run(["go","build","-o",str(server),"./tools/desktop-fixture"],cwd=REPO,check=True)
        appdata=tmp/"local"
        db=fixture(appdata)
        original=db.read_bytes()
        root=tmp/"GUI test"
        env=dict(os.environ,APPDATA=str(appdata),XDG_CONFIG_HOME=str(appdata),VRCWS_GUI_FIXTURE="1")
        with subprocess.Popen([str(server),str(root),str(files)],env=env,stdin=subprocess.PIPE,stdout=subprocess.PIPE,text=True,encoding="utf-8") as proc:
            assert proc.stdout.readline().strip()=="ready"
            browser=pw.chromium.launch(headless=True, channel=args.channel)
            try:
                test(browser.new_page(locale="ja-JP"),proc,root,args.screenshots)
                assert db.read_bytes()==original
            finally:
                browser.close()
                proc.stdin.close()
                proc.wait(timeout=10)
                assert proc.returncode==0


if __name__ == "__main__":
    main()
