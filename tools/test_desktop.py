"""Offline GUI regression: real Go service, real CLI tools, synthetic SQLite only."""
import argparse
import json
import mimetypes
import os
from pathlib import Path
import sqlite3
import subprocess
import tempfile
import zipfile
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


def install_groups(root, worlds):
    """Real local files for menu, Explorer swap and ZIP restore, no live service."""
    slots=[]
    groups=[]
    members=[]
    remote=root/"favorites"/"VRChat"
    for i in (4,2,1,3):
        for kind, prefix in (("vrcPlusWorld","vrcPlusWorlds"),("world","worlds")):
            index=i+(4 if kind=="vrcPlusWorld" else 0)
            label=("VRC+ " if kind=="vrcPlusWorld" else "グループ ")+str(i)
            path=f"VRChat/{index:02}_{label}"
            (root/"favorites"/path).mkdir()
            slots.append({"path":path,"remoteType":kind,"remoteGroup":prefix+str(i)})
            groups.append({"type":kind,"name":prefix+str(i),"capacity":100})
    for i,wid in enumerate(worlds):
        shortcut=next(p for p in (root/"favorites"/"Local").rglob("*.url") if wid.encode() in p.read_bytes())
        shortcut.rename(remote/"01_グループ 1"/shortcut.name)
        members.append({"id":f"fvrt_00000000-0000-0000-0000-{i+1:012}","world":wid,"group":"world:worlds1"})
    baseline={"SchemaVersion":1,"Remote":{"account":"usr_00000000-0000-0000-0000-000000000001",
              "complete":True,"favorites":members,"groups":groups}}
    (root/"data"/"groups.json").write_text(json.dumps({"schemaVersion":1,"groups":slots}),encoding="utf8")
    (root/"data"/"sync").mkdir(exist_ok=True)
    (root/"data"/"sync"/"verified-baseline.json").write_text(json.dumps(baseline),encoding="utf8")
    return remote


def test(page, proc, root, screenshots):
    errors = []
    requests = []
    simulated = []
    themes = []
    legacy_window = False
    pending = False
    with_groups = False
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
        if name.startswith("image/wrld_00000000-0000-0000-0000-"):
            route.fulfill(path=str(UI/"mark.svg"), content_type="image/svg+xml")
            return
        if name not in ("index.html", "icons.js", "app.js", "mark.svg", "app.css"):
            route.fulfill(status=404, body="Not found")
            return
        mime = mimetypes.guess_type(name)[0]
        if name.endswith(".js"):
            mime = "text/javascript"
        route.fulfill(path=str(UI/name), content_type=mime+"; charset=utf-8", headers={"Content-Security-Policy": "default-src 'none'; script-src 'self'; style-src 'self'; img-src 'self' data:; connect-src 'none'; base-uri 'none'; form-action 'none'"})

    def call(msg):
        if msg in ("theme-dark","theme-light"):
            themes.append(msg)
            return None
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
            if action=="official" and with_groups:
                result={"changes":[],"count":0,"favorites":2,"groups":8}
            elif action=="official":
                result={"changes":[move],"token":"fake-plan","count":2,"favorites":1,"groups":2}
            elif action=="recovery":
                result={"changes":[move],"token":"fake-journal","unknown":True,"done":0,"count":2,
                        "unconfirmed":dict(move,to=""),"original":move["from"],"rollback":[]}
            elif action=="session":
                result={"window":True,"ownedWindow":not legacy_window,"state":"authenticated" if any(x["action"]=="login" for x in simulated) else "disconnected"}
            else:
                result=True
            return {"seq":q["seq"],"result":result}
        proc.stdin.write(msg+"\n")
        proc.stdin.flush()
        response=json.loads(proc.stdout.readline())
        if action=="library" and "result" in response:
            for world in response["result"]["worlds"]:
                if world["name"] in NAMES[:2]:
                    world["worldTags"]=["星空","夜景"]
                elif world["name"] in NAMES[2:5]:
                    world["worldTags"]=["宇宙","探索"]
                elif world["name"] in NAMES[5:8]:
                    world["worldTags"]=["チル"]
                if world["worldTags"]:
                    world["needsTags"]=False
        if action=="library" and pending:
            response["result"]["pending"]={"done":0,"count":2,"unknown":True,"changes":[move]}

        return response

    page.route("**/*", serve)
    page.expose_function("guiFixtureCall", call)
    page.add_init_script("""
        window.chrome=window.chrome||{};
        let download, saved;
        window.testDownloads=[];
        window.tagDownloads=[];
        window.saveNext=()=>{
            const savedId=download.ids[saved++]
            window.receiveDesktop({imageProgress:{current:saved,total:download.limit,downloaded:saved,savedId}})
        }
        window.chrome.webview={postMessage:message=>{
            if(message.startsWith('{')){
                const q=JSON.parse(message)
                if(q.action==='login'){
                    window.receiveDesktop({nativeModal:true})
                    window.finishNativeLogin=()=>{
                        window.receiveDesktop({nativeModal:false})
                        window.guiFixtureCall(message).then(window.receiveDesktop)
                    }
                    return
                }
                if(q.action==='thumbnails'&&q.limit>0){
                    download=q; saved=0; window.testDownloads.push(q); return
                }
                if(q.action==='worldTags'&&q.limit>0){
                    download=q; saved=0; window.tagDownloads.push(q); return
                }
                if(q.action==='cancelDownload'&&download){
                    window.receiveDesktop({seq:q.seq,result:true})
                    window.receiveDesktop({seq:download.seq,result:download.action==='worldTags'?{cancelled:true,saved:1,skipped:0}:{Cancelled:true,Downloaded:saved}})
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
        expect(page.locator("input[name=download]")).not_to_be_checked()
        submit("取り込む")
        closed()
        cards = page.locator(".card")
        expect(cards).to_have_count(len(NAMES))
        expect(page.locator(".card-body strong").first).to_have_text(NAMES[0])
        shot("library")
        expect(page.locator('.top-actions button')).to_have_text(["再読み込み","フォルダーを開く","取り込み","差分を確認","VRChat に反映"])
        expect(page.locator('#tree .depth0 button[data-action=navigate] span')).to_have_text(["VRChat","ローカル"])
        expect(page.locator('.library-nav button span')).to_have_text(["すべてのワールド","ピン留め","未分類"])
        page.locator("#search").fill("星空")
        expect(cards).to_have_count(2)
        page.locator("#search").fill("")
        click("classify")
        heading("条件で分類")
        page.locator('#suggestions button[data-value="夜景"]').click()
        expect(page.locator("#matchPreview")).to_contain_text("2 件")
        shot("classify")
        page.locator("#showMatches").click()
        expect(cards).to_have_count(2)
        expect(page.locator("#batch")).to_contain_text("2 件を選択")
        click("clearMatches")
        expect(cards).to_have_count(len(NAMES))
        click("classify")
        page.locator('[data-mode=author]').click()
        page.locator("#matchWord").fill("minato")
        expect(page.locator(".matches>div")).to_have_count(4)
        submit("移動先を選ぶ")
        heading("4 件の移動")
        click("closeDialog")
        click("classify")
        page.locator('[data-mode=text]').click()
        page.locator("#matchWord").fill("夜行  列車")
        expect(page.locator(".matches>div")).to_have_count(1)
        click("closeDialog")
        page.locator("#search").fill("Ａｏｉ  列車")
        expect(cards).to_have_count(1)
        expect(page.locator("#status")).to_contain_text("画像 0 / 1")
        click("images")
        scope=page.locator("select[name=imageScope]")
        limit=page.locator("input[name=limit]")
        expect(scope).to_have_value("visible")
        expect(limit).to_have_value("1")
        scope.select_option("all")
        expect(limit).to_have_value("22")
        click("closeDialog")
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
        expect(page.locator('#detail [data-action=tag]')).to_have_count(2)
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
        click("images")
        expect(scope).to_have_value("selected")
        expect(limit).to_have_value("2")
        click("closeDialog")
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
        heading("履歴・復元")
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
        assert themes[-1]=="theme-light"
        shot("light")
        click("images")
        heading("ワールド画像")
        expect(limit).to_have_value("22")
        expect(page.locator("#estimate")).to_contain_text("約22秒")
        assert page.evaluate("window.testDownloads")==[]
        submit("取得する")
        closed()
        download=page.evaluate("window.testDownloads[0]")
        ids=cards.evaluate_all("els=>els.map(el=>el.dataset.id)")
        assert download["ids"]==[wid for wid in ids if not wid.endswith("000000000008")]
        click("world")
        page.evaluate("window.saveNext()")
        expect(page.locator("#downloadLabel")).to_contain_text("1 / 22")
        expect(page.locator("#status")).to_contain_text("画像 1 / 23")
        page.wait_for_function("() => ['.card.active','#detail'].every(sel=>document.querySelector(sel+' .thumb')?.naturalWidth>0)")
        click("closeDetail")
        page.locator("#search").fill("列車")
        page.evaluate("window.saveNext()")
        expect(page.locator("#status")).to_contain_text("画像 1 / 1")
        page.locator("#search").fill("")
        page.evaluate("window.saveNext()")
        page.get_by_role("button",name="画像の取得を中止").click()
        closed()
        expect(page.locator("#toast")).to_contain_text("3 件")
        click("sync")
        heading("VRChat に反映")
        submit("公式から取得")
        heading("読み取る")
        expect(page.locator("input[name=download]")).not_to_be_checked()
        click("closeDialog")
        assert not simulated
        click("import")
        page.locator('#modal button[data-source=vrchat]').click()
        submit("読み取りを開始")
        heading("最新の VRChat との差分")
        expect(page.locator('#modal button[type=submit]')).to_have_count(0)
        assert simulated[-1]["source"]==""
        click("closeDialog")
        click("sync")
        click("session","#modal")
        heading("ログイン管理")
        submit("ログイン")
        expect(page.locator("#modal")).to_have_css("opacity","0")
        assert page.locator("#modal").evaluate("el=>getComputedStyle(el,'::backdrop').backgroundColor")!="rgba(0, 0, 0, 0)"
        page.evaluate("window.finishNativeLogin()")
        expect(page.locator("#modal")).to_have_css("opacity","1")
        expect(page.locator("#modal")).to_contain_text("ログイン済み")
        expect(page.locator("#modal")).not_to_contain_text("以前の認証プログラム")
        click("logout")
        heading("常駐認証の終了")
        click("closeDialog")
        assert [x["action"] for x in simulated]==["official","session","login","session"]
        legacy_window = True
        click("session")
        heading("ログイン管理")
        expect(page.locator("#modal")).to_contain_text("以前の認証プログラム")
        expect(page.locator("#modal")).to_contain_text("今のログイン状態はそのまま使えます")
        click("closeDialog")
        assert simulated[-1]["action"]=="session"
        legacy_window = False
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
        assert simulated[-1]["source"]=="apply"
        assert not any(x["action"]=="sync" for x in simulated)
        pending=True
        page.reload()
        click("sync",".alert")
        heading("途中の反映を確認")
        expect(page.locator("#modal")).to_contain_text("結果が未確定")
        expect(page.locator("#modal")).to_contain_text("元の状態は「VRChat / グループ 1」")
        page.locator("select[name=mode]").select_option("rollback")
        submit("実行")
        heading("途中の反映を確認")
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
        with_groups=True
        remote=install_groups(root,ids[:2])
        page.set_viewport_size({"width":1390,"height":850})
        page.reload()
        expected=[f"{label} {i}" for label in ("グループ","VRC+") for i in range(1,5)]
        expect(page.locator('button[data-action=navigate][data-path^="VRChat/"] span')).to_have_text(expected)
        page.locator('button[data-action=collapse][data-path=Local]').click()
        page.locator('button[data-path="VRChat/01_グループ 1"]').click()
        expect(cards).to_have_count(2)
        shot("groups")
        vr=page.locator('button[data-action=navigate][data-path=VRChat]')
        vr.click(button="right")
        folder_menu=page.locator('#folderMenu')
        expect(folder_menu).to_be_visible()
        assert 200<=folder_menu.bounding_box()["width"]<=260
        shot("menu")
        page.keyboard.press("Escape")
        expect(folder_menu).not_to_be_visible()
        vr.focus()
        page.keyboard.press("Shift+F10")
        expect(folder_menu).to_be_visible()
        page.keyboard.press("Escape")
        click("folderMenu")
        expect(folder_menu).to_be_visible()
        generations=root/"data"/"recovery"/"favorites"/"generations.json"
        checkpoint=generations.read_bytes()
        old_calls=len(simulated)
        click("backup","#folderMenu")
        closed()
        expect(page.locator("#toast")).to_contain_text("2 件を ZIP")
        assert checkpoint==generations.read_bytes() and len(simulated)==old_calls
        zips=root/"data"/"backups"
        archive=next(zips.glob("VRChat-*.zip"))
        with zipfile.ZipFile(archive) as z:
            assert z.testzip() is None
            assert len([p for p in z.namelist() if p.endswith(".url")])==2
            assert "data/sync/verified-baseline.json" in z.namelist()
        (remote/"01_グループ 1").rename(remote/"02_グループ 1")
        (remote/"02_グループ 2").rename(remote/"01_グループ 2")
        click("compare")
        heading("差分を確認")
        expect(page.locator(".change")).to_have_count(2)
        expect(page.locator(".change").first).to_contain_text("グループ 2")
        assert len(simulated)==old_calls and checkpoint==generations.read_bytes()
        shot("compare")
        click("closeDialog")
        click("history")
        heading("履歴・復元")
        shot("history")
        click("restore",".archives")
        heading("分類を復元")
        expect(page.locator(".change")).to_have_count(2)
        submit("復元する")
        closed()
        assert len(list((remote/"01_グループ 2").glob("*.url")))==2
        assert len(list((remote/"02_グループ 1").glob("*.url")))==0
        (remote/"01_グループ 2").rename(remote/"01_グループ 1")
        (remote/"02_グループ 1").rename(remote/"02_グループ 2")
        click("refresh")
        expect(page.locator("#toast")).to_contain_text("再読み込みしました")
        click("compare")
        expect(page.locator("#modal")).to_contain_text("保存済みの所属と一致")
        click("closeDialog")
        click("backup",".sidebar-footer")
        expect(page.locator("#toast")).to_contain_text("23 件を ZIP")
        assert len(list(zips.glob("Library-*.zip")))==1 and len(simulated)==old_calls
        page.locator('button[data-path=all]').click()
        order=page.locator("#sort")
        order.select_option("tag")
        page.wait_for_function("""names=>[...document.querySelectorAll('.card-body strong')].slice(0,8).every(el=>names.includes(el.textContent))""",arg=NAMES[:8])
        assert set(page.locator(".card-body strong").all_text_contents()[:8])==set(NAMES[:8])
        order.select_option("folder")
        page.wait_for_function("""names=>[...document.querySelectorAll('.card-body strong')].slice(0,2).every(el=>names.includes(el.textContent))""",arg=NAMES[:2])
        assert set(page.locator(".card-body strong").all_text_contents()[:2])==set(NAMES[:2])
        order.select_option("recent")
        expect(page.locator(".card-body strong").first).to_have_text(NAMES[0])
        click("classify")
        page.locator('#suggestions button[data-value="宇宙"]').click()
        expect(page.locator("#matchPreview")).to_contain_text("3 件")
        submit("移動先を選ぶ")
        heading("3 件の移動")
        page.locator('input[name=folder]').fill("宇宙の旅")
        submit("内容を確認")
        expect(page.locator(".change")).to_have_count(3)
        submit("移動する")
        closed()
        classified=root/"favorites"/"Local"/"宇宙の旅"
        assert len(list(classified.glob("*.url")))==3
        click("history")
        page.locator('.archives button[data-key^="Library-"]').click()
        heading("分類を復元")
        expect(page.locator(".change")).to_have_count(3)
        submit("復元する")
        closed()
        assert not list(classified.glob("*.url")) and len(simulated)==old_calls
        page.locator('button[data-path="VRChat/01_グループ 1"]').click()
        expect(cards).to_have_count(2)
        click("world")
        click("move","#detail")
        destinations=page.locator('select[name=destination] option[value^="VRChat/"]')
        assert [s.split(" (")[0] for s in destinations.all_text_contents()]==["VRChat / "+s for s in expected]
        click("closeDialog")
        click("closeDetail")
        click("images")
        expect(scope).to_have_value("visible")
        expect(limit).to_have_value("2")
        scope.select_option("Local")
        expect(limit).to_have_value("20")
        click("closeDialog")
        click("sync")
        submit("公式から取得")
        page.locator("input[name=download]").check()
        submit("読み取りを開始")
        expect(page.locator("#download")).to_be_visible()
        assert set(page.evaluate("window.testDownloads[0].ids"))==set(ids[:2])
        failed_id=page.evaluate("window.testDownloads[0].ids[0]")
        failed_card=page.locator(f'.card[data-id="{failed_id}"]')
        failed_card.locator(".card-main").click()
        page.evaluate("id=>window.receiveDesktop({imageProgress:{current:1,total:2,downloaded:0,missingId:id}})",failed_id)
        expect(failed_card).to_contain_text("画像なし（404）")
        expect(page.locator("#detail")).to_contain_text("再試行")
        click("cancelDownload")
        expect(page.locator("#download")).not_to_be_visible()
        click("images")
        expect(limit).to_have_value("1")
        expect(page.locator("#modal")).to_contain_text("前回 404")
        click("closeDialog")
        click("imageOne","#detail")
        expect(page.locator("#modal")).to_contain_text("同じ取得先に再接続")
        click("closeDialog")
        click("closeDetail")
        click("import")
        click("source","#modal")
        page.locator("input[name=download]").check()
        submit("取り込む")
        expect(page.locator("#download")).to_be_visible()
        assert set(page.evaluate("window.testDownloads[1].ids"))==set(download["ids"])-set(ids[:2])
        click("cancelDownload")
        expect(page.locator("#download")).not_to_be_visible()
        page.locator('button[data-path=all]').click()
        cards.nth(8).locator('.card-main').click(modifiers=["Control"])
        click("classify")
        page.locator("#getTags").click()
        heading("ワールドタグを取得")
        expect(limit).to_have_value("1")
        page.locator('select[name=tagScope]').select_option("visible")
        expect(limit).to_have_value("15")
        assert page.evaluate("window.tagDownloads")==[]
        shot("tag-fetch")
        limit.fill("3")
        submit("取得する")
        expect(page.locator("#download")).to_be_visible()
        req=page.evaluate("window.tagDownloads[0]")
        assert req["ids"]==ids[8:11]
        page.evaluate("""id=>window.receiveDesktop({tagProgress:{current:1,total:3,saved:1,savedId:id,tags:['海岸']}})""",req["ids"][0])
        expect(page.locator("#downloadLabel")).to_contain_text("1 / 3")
        click("cancelDownload")
        expect(page.locator("#download")).not_to_be_visible()
        page.locator("#search").fill("海岸")
        expect(cards).to_have_count(1)
        expect(page.locator(".card-body strong").first).to_have_text(NAMES[8])
        click("classify")
        expect(page.locator("#getTags")).to_have_count(0)
        page.locator('#suggestions button[data-value="海岸"]').click()
        expect(page.locator("#matchPreview")).to_contain_text("1 件")
        click("closeDialog")
        assert not any(x["action"]=="sync" for x in simulated)
        assert not errors, errors
        assert not requests, requests
        print("Desktop fixture passed: import, search, edit, move, restore, settings, layout, field filters, numbered group order, context menu, ZIP backup and restore, separate comparison and apply, scoped image retrieval, progress, cancellation and offline boundary.")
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
