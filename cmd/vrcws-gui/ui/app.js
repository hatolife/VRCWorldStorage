'use strict'
const $ = selector => document.querySelector(selector)
const esc = s => String(s ?? '').replace(/[&<>"']/g, c => ({'&':'&amp;','<':'&lt;','>':'&gt;','"':'&quot;',"'":'&#39;'}[c]))
const number = n => n.toLocaleString('ja-JP')
const fold = s => String(s || '').normalize('NFKC').toLocaleLowerCase('ja-JP')
const collator = new Intl.Collator('ja', {numeric:true,sensitivity:'base'})
const date = s => {
  if (!s) return '—'
  const d = new Date(s)
  return isNaN(d) ? String(s).slice(0,10) : d.toLocaleDateString('ja-JP',{year:'numeric',month:'2-digit',day:'2-digit'})
}
const label = (name, fallback='情報なし') => esc(name || fallback)
const button = (action,text,key='',cls='',extra='') => `<button type="button" data-action="${action}" class="${cls}" ${extra}>${key?icon(key):''}${esc(text)}</button>`
const mini = (action,title,key,extra='',cls='') => button(action,'',key,'icon '+cls,`aria-label="${esc(title)}" title="${esc(title)}" ${extra}`)
const option = (val,name,current) => `<option value="${esc(val)}" ${val===current?'selected':''}>${esc(name)}</option>`
const hint = (txt,kind='info') => `<div class="hint ${kind}">${icon(kind)}<span>${esc(txt)}</span></div>`
const empty = (key,title,body,actions='') => `<div class="empty"><span class="empty-icon">${icon(key,30)}</span><h2>${esc(title)}</h2><p>${esc(body)}</p>${actions}</div>`
const urlFor = id => 'https://vrchat.com/home/world/'+id
const sourceNames = {vrcx:'VRCX',vrcx0:'VRCX-0',vrchat:'VRChat'}
const sorts = {recent:'追加が新しい順',oldest:'追加が古い順',name:'名前順',author:'作者名順',updated:'更新日順',pinned:'ピン留め優先',folder:'フォルダー順',tag:'タグ順'}
const filterNames = {all:'すべて',public:'公開',private:'非公開',unknown:'公開状況不明',image:'画像あり',missing:'画像なし',memo:'メモあり'}
const states = {public:'公開',private:'非公開',hidden:'限定公開'}
const generations = {current:'最新の保存状態',previous:'ひとつ前の状態',daily:'前日以前の状態'}
const areas = {all:'すべてのワールド',pinned:'ピン留め',unassigned:'未分類',VRChat:'VRChat',Local:'ローカル'}
const resolveStatus = w => states[w.status] || '公開状況不明'
const modal = $('#modal')
const shell = $('#shell')
const reqs = new Map()
let counter=0, busy=false, toastTimer, db, dirty=false
let downloading=null
let refinement=null, menuOrigin=null
const menu=$('#folderMenu')
let area='all', term='', filter='all', tag='', selected='', picked=new Set(), many=false, visible=[], collapsed=new Set(['Local/Imported/vrcx','Local/Imported/vrcx0']), byID=new Map(), byPath=new Map(), folderCounts=new Map()
let onSubmit=null, afterClose=null, lastFocus=null, loaded=0
const post = message => window.chrome.webview.postMessage(message)
function rpc(action,fields={}) {
  const seq=++counter
  return new Promise((resolve,reject)=>{
    const mayOpenLogin=['login','official','worldTags'].includes(action)
    reqs.set(seq,{resolve,reject,mayOpenLogin})
    post(JSON.stringify({seq,action,...fields}))
  })
}
window.receiveDesktop = r => {
  if(typeof r.nativeModal==='boolean'){
    // Keep the existing backdrop, form values and focus target under the
    // native login dialog. Other Windows dialogs do not affect this state.
    const login=[...reqs.values()].some(q=>q.mayOpenLogin)
    document.body.classList.toggle('native-modal',r.nativeModal&&login)
    return
  }
  if(r.imageProgress){onImageProgress(r.imageProgress);return}
  if(r.tagProgress){onTagProgress(r.tagProgress);return}
  if (r.progress) {
    const status=$('#progressText')
    if(status&&!status.dataset.stopping) status.textContent=r.progress
    return
  }
  const pending=reqs.get(r.seq)
  if(!pending)return
  reqs.delete(r.seq)
  if(pending.mayOpenLogin)document.body.classList.remove('native-modal')
  if(r.error)pending.reject(new Error(r.error));else pending.resolve(r.result)
}
function setDirty(v){
  dirty=v
  post(v?'dirty':'clean')
}
function toast(message,error=false) {
  const el=$('#toast')
  el.className=error?'visible error':'visible'
  el.innerHTML=icon(error?'warn':'check')+`<span>${esc(message)}</span>`
  clearTimeout(toastTimer)
  toastTimer=setTimeout(()=>el.className='',error?7000:3300)
}
function errorText(e){
  return e instanceof Error ? e.message : String(e)
}
function showError(e){
  const el=$('#dialogError')
  if(modal.open&&el){el.textContent=errorText(e);el.hidden=false;el.scrollIntoView({block:'nearest'})}
  else toast(errorText(e),true)
}
async function run(message,fn){
  if(busy)return
  busy=true
  const progress=document.createElement('div')
  progress.className='progress'
  progress.setAttribute('role','status')
  progress.innerHTML=`<div><span class="spinner"></span><strong id="progressText">${esc(message)}</strong><small>処理中はアプリを閉じないでください</small></div>`
  const timer=setTimeout(()=>{(modal.open?modal:document.body).append(progress)},280)
  try{await fn()}catch(e){showError(e)}finally{
    clearTimeout(timer);progress.remove();busy=false
  }
}
function closeDialog(){
  setDirty(false)
  if(modal.open)modal.close()
  modal.innerHTML=''
  onSubmit=null
  if(lastFocus?.isConnected)lastFocus.focus({preventScroll:true})
  lastFocus=null
  const cb=afterClose
  afterClose=null
  if(cb)cb()
}
function dismiss(){
  if(busy)return
  if(dirty){
    const strip=$('#discard')
    strip.hidden=false
    strip.querySelector('button').focus()
    return
  }
  closeDialog()
}
function dialog(title,body,submit='',callback=null,opts={}){
  modal.dataset.progress=''
  if(!modal.open)lastFocus=document.activeElement
  setDirty(false)
  onSubmit=callback
  afterClose=opts.afterClose || null
  modal.className=opts.wide?'wide':''
  modal.setAttribute('aria-labelledby','dialogTitle')
  modal.innerHTML=`<form id="dialogForm">
    <header><h2 id="dialogTitle">${esc(title)}</h2>${mini('closeDialog','閉じる','close')}</header>
    <div class="dialog-body">${body}<div id="dialogError" role="alert" hidden></div></div>
    <div id="discard" hidden>未保存の変更を破棄しますか？${button('keepEditing','編集を続ける')}${button('discard','破棄する','','danger')}</div>
    <footer><div>${opts.left||''}</div>${button('closeDialog',submit?'キャンセル':'閉じる')}${submit?`<button type="submit" class="${opts.danger?'danger':'primary'}">${esc(submit)}</button>`:''}</footer>
  </form>`
  if(!modal.open)modal.showModal()
  modal.querySelector('.dialog-body').scrollTop=0
  const first=modal.querySelector('[autofocus]')
  if(first)first.focus()
}
modal.addEventListener('cancel',e=>{e.preventDefault();dismiss()})
modal.addEventListener('submit',e=>{
  e.preventDefault()
  if(onSubmit&&!busy)run(modal.dataset.progress||'変更を確認しています',()=>onSubmit(new FormData(e.target)))
})
modal.addEventListener('input',e=>{if(e.target.matches('[data-track]'))setDirty(true)})
function compareFolders(a,b){
  // Use the group's type before comparing display names. The Japanese
  // collator by itself puts the Latin VRC+ prefix ahead of グループ.
  if(a.group&&b.group){
    if(/^VRChat\/\d+_/.test(a.path)&&/^VRChat\/\d+_/.test(b.path))return collator.compare(a.path,b.path)
    const order=Number(a.group.startsWith('vrcPlusWorld:'))-Number(b.group.startsWith('vrcPlusWorld:'))
    if(order)return order
    return collator.compare(folderName(a.path),folderName(b.path))
  }
  if(a.group||b.group)return a.group?-1:1
  return collator.compare(trail(a.path),trail(b.path))
}
function folderName(p){
  if(!p)return '未分類'
  if(areas[p])return areas[p]
  const f=byPath.get(p)
  if(f?.group&&/^VRChat\/\d+_/.test(p))return p.replace(/^VRChat\/\d+_/,'')
  if(p.includes(':')){
    const group=db.folders.find(item=>item.group===p)
    if(group?.officialName)return group.officialName
  }
  const key=f?.group||p
  const match=key.match(/^(world|vrcPlusWorld):(?:worlds|vrcPlusWorlds)(\d+)$/)
  if(match)return (match[1]==='world'?'グループ ':'VRC+ ')+match[2]
  if(key.includes(':'))return key.split(':').at(-1)
  if(p==='Local/Imported')return '取り込み済み'
  if(/^Local\/Imported\/vrcx0?$/.test(p))return sourceNames[p.split('/').at(-1)]
  const name=p.split('/').at(-1)
  return /^Local\/Imported\/vrcx0?\/[^/]+$/.test(p)?name.replace(/-[0-9a-f]{16}$/,''):name
}
function trail(p){
  if(!p)return '未分類'
  if(p.includes(':'))return 'VRChat / '+folderName(p)
  return p.split('/').map((_,i,parts)=>folderName(parts.slice(0,i+1).join('/'))).join(' / ')
}
function currentTitle(){return tag?'#'+tag:folderName(area)}
const lightMode=window.matchMedia('(prefers-color-scheme: light)')
function setTheme(){
  const theme=db.preferences.theme==='system'?(lightMode.matches?'light':'dark'):db.preferences.theme
  if(document.documentElement.dataset.theme===theme)return
  document.documentElement.dataset.theme=theme
  post('theme-'+theme)
}
lightMode.addEventListener('change',()=>{if(db)setTheme()})
function indexWorld(w){
 w.search=fold([w.name,w.author,w.description,w.id,w.memo,...w.tags,...w.worldTags,trail(w.folder)].join('\n'))
 w.firstTag=[...w.worldTags,...w.tags].sort(collator.compare)[0]||''
}
async function reload({preserve=true}={}){
  const scroll=preserve?($('#scroll')?.scrollTop||0):0
  const sideScroll=preserve?($('#tree')?.scrollTop||0):0
  hideFolderMenu()
  const next=await rpc('library')
  db=next
  refinement=null
  setTheme()
  byID=new Map(db.worlds.map(w=>[w.id,w]))
  byPath=new Map(db.folders.map(f=>[f.path,f]))
  folderCounts=new Map([['all',db.worlds.length],['pinned',0],['unassigned',0]])
  const count=k=>folderCounts.set(k,(folderCounts.get(k)||0)+1)
  for(const w of db.worlds){
    w.tags=w.tags||[]
    w.worldTags=w.worldTags||[]
    if(w.pinned)count('pinned')
    if(!w.folder)count('unassigned')
    else w.folder.split('/').forEach((_,i,p)=>count(p.slice(0,i+1).join('/')))
    indexWorld(w)
  }
  if(!areas[area]&&!byPath.has(area))area='all'
  if(!byID.has(selected))selected=''
  if(tag&&!db.worlds.some(w=>w.tags.includes(tag)))tag=''
  picked.clear()
  many=false
  loaded=Date.now()
  render()
  $('#scroll').scrollTop=scroll
  $('#tree').scrollTop=sideScroll
}
function sidebar(){
  const navigate=(key,name,symbol,level=0,expand=false,extra='')=>{
    const n=folderCounts.get(key)||0
    const active=!tag&&area===key
    const f=byPath.get(key)
    const remote=key==='VRChat'||!!f?.group
    const caption=f?.group?key+' → '+trail(f.group):trail(key)
    const remoteAttrs=remote?'data-remote="'+esc(key)+'"':''
    return `<div ${remoteAttrs} class="nav-row depth${Math.min(level,4)} ${active?'active':''}" ${f?'data-drop="'+esc(key)+'"':''}>
     ${expand?mini('collapse',collapsed.has(key)?'展開':'折りたたむ',collapsed.has(key)?'next':'down',`data-path="${esc(key)}" aria-expanded="${!collapsed.has(key)}"`,'branch'):''}
     <button data-action="navigate" data-path="${esc(key)}" title="${esc(caption)}"  ${remote?'aria-haspopup="menu"':''} ${active?'aria-current="page"':''}>${icon(symbol,17)}<span>${esc(name)}</span><small>${number(n)}${f?.capacity?'/'+f.capacity:''}</small></button>${extra}</div>`
  }
  const children=new Map()
  for(const f of db.folders){
    const parent=f.path.split('/').slice(0,-1).join('/')
    if(!children.has(parent))children.set(parent,[])
    children.get(parent).push(f)
  }
  const subtree=(p,level)=>{
    if(collapsed.has(p))return ''
    return (children.get(p)||[]).sort(compareFolders).map(f=>{
      const key=f.path
      return navigate(key,folderName(key),f.group?'globe':'folder',level,children.has(key))+subtree(key,level+1)
    }).join('')
  }
  const tags=new Map()
  db.worlds.forEach(w=>w.tags.forEach(t=>tags.set(t,(tags.get(t)||0)+1)))
  return `<div class="brand"><img src="mark.svg" alt=""><strong>VRC<span>WorldStorage</span></strong></div>
    <nav id="tree" aria-label="フォルダー">
     <div class="section">フォルダー${mini('newFolder','フォルダーを作成','plus','','tiny')}</div>
     ${navigate('VRChat','VRChat','globe',0,children.has('VRChat'),mini('folderMenu','VRChat の操作','more','aria-haspopup="menu" aria-expanded="false"','tiny menu-button'))}${subtree('VRChat',1)}
     ${navigate('Local','ローカル','computer',0,children.has('Local'))}${subtree('Local',1)}
     ${tags.size?`<div class="section">個人タグ</div>`+[...tags].sort((a,b)=>collator.compare(a[0],b[0])).map(([t,n])=>`<div class="nav-row ${tag===t?'active':''}"><button data-action="tag" data-tag="${esc(t)}">${icon('tag',16)}<span>${esc(t)}</span><small>${n}</small></button></div>`).join(''):''}
    </nav>
    <nav class="library-nav" aria-label="ライブラリ">
     <div class="section">ライブラリ</div>
     ${navigate('all',areas.all,'all')}${navigate('pinned','ピン留め','pin')}${navigate('unassigned','未分類','tray')}
    </nav>
    <div class="sidebar-footer">
      ${button('backup','バックアップ','backup','nav','title="ライブラリ全体を ZIP に保存"')}
      ${button('history','履歴・復元','time','nav')}
      ${button('session','ログイン管理','account','nav')}
      ${button('settings','設定','settings','nav')}
    </div>`
}
function render(){
  shell.innerHTML=`<aside id="sidebar">${sidebar()}</aside>
    <section id="workspace">
     <header class="topbar">
       ${mini('toggleSidebar','サイドバーの表示切替','panel')}
       <div class="search">${icon('search')}<input id="search" type="search" aria-label="ワールドを検索" placeholder="ワールド名、作者、タグを検索" value="${esc(term)}" autocomplete="off"><kbd>Ctrl K</kbd></div>
       <div class="top-actions">
        ${button('refresh','再読み込み','refresh','','title="再読み込み（F5）"')}
        ${button('openFavorites','フォルダーを開く','folderOpen','','title="エクスプローラーで開く"')}
        ${button('import','取り込み','import')}
        ${button('compare','差分を確認','compare')}
        <button data-action="sync" class="primary">${icon('upload')}VRChat に反映${db.pending?'<b>!</b>':db.changes.length?`<b>${db.changes.length}</b>`:''}</button>
       </div>
     </header>
     <div id="download" hidden></div>
     ${db.pending?`<div class="alert">${icon('warn')}VRChat への反映が途中です。${button('sync','処理を確認')}</div>`:''}
     ${db.notices.map(s=>`<div class="alert" title="${esc(s)}">${icon('warn')}<span>${esc(s)}</span>${button('openFavorites','保存場所を開く')}</div>`).join('')}
     <div class="split"><main>
       <div id="toolbar"></div><div id="batch"></div>
       <div id="scroll" tabindex="-1"></div>
       <div id="status"></div>
     </main>
     <aside id="detail" aria-label="ワールド詳細" hidden></aside></div>
    </section>`
  draw()
}
function toolbar(){
 const count=folderCounts.get(area)||0
 const canRemove=area.startsWith('Local/')&&!count&&!db.folders.some(f=>f.path.startsWith(area+'/'))
 return `<div class="heading"><h1 title="${esc(currentTitle())}">${esc(currentTitle())}</h1>
   <span id="total">${number(visible.length)} 件</span>${byPath.has(area)?mini('showFolder','このフォルダーを開く','folderOpen'):''}${canRemove?mini('removeFolder','空フォルダーを削除','trash'):''}</div>
   <div class="tools">
   ${button('classify','条件で分類','tag','compact classify',visible.length?'':'disabled')}
   ${mini('many',many?'選択を終了':'複数選択','select',`aria-pressed="${many}"`)}
   <label class="select ${filter!=='all'?'active':''}">${icon('filter',16)}<select id="filter" aria-label="絞り込み">${Object.entries(filterNames).map(([k,v])=>option(k,v,filter)).join('')}</select>${icon('down',13)}</label>
   <label class="select">${icon('sort',16)}<select id="sort" aria-label="並べ替え">${Object.entries(sorts).map(([k,v])=>option(k,v,db.preferences.sort)).join('')}</select>${icon('down',13)}</label>
   <div class="segmented">${['grid','list'].map(k=>mini(k,k==='grid'?'カード表示':'リスト表示',k==='grid'?'all':'list',`aria-pressed="${db.preferences.view===k}"`)).join('')}</div>
   </div>`
}
function query(){
 const terms=fold(term).trim().split(/\s+/).filter(Boolean)
 const compare=(a,b)=>collator.compare(a.name,b.name)||a.id.localeCompare(b.id)
 const stamp=w=>Date.parse(w.added)||Date.parse(w.firstSeen)||0
 const recent=(a,b)=>stamp(b)-stamp(a)||compare(a,b)
 const folder=w=>w.folder.startsWith('VRChat/')?'0'+w.folder:w.folder?'1'+w.folder:'2'
 const firstTag=w=>w.firstTag
 const sorting={folder:(a,b)=>collator.compare(folder(a),folder(b))||compare(a,b),
 tag:(a,b)=>Number(!firstTag(a))-Number(!firstTag(b))||collator.compare(firstTag(a),firstTag(b))||compare(a,b),recent,oldest:(a,b)=>stamp(a)-stamp(b)||compare(a,b),name:compare,author:(a,b)=>collator.compare(a.author||'〜',b.author||'〜')||compare(a,b),updated:(a,b)=>(Date.parse(b.updated)||0)-(Date.parse(a.updated)||0)||compare(a,b),pinned:(a,b)=>Number(b.pinned)-Number(a.pinned)||recent(a,b)}
 visible=db.worlds.filter(w=>{
  if(refinement&&!refinement.ids.has(w.id))return false
  if(tag&&!w.tags.includes(tag))return false
  if(area==='pinned'&&!w.pinned||area==='unassigned'&&w.folder)return false
  if(!['all','pinned','unassigned'].includes(area)&&w.folder!==area&&!w.folder.startsWith(area+'/'))return false
  if(filter==='image'&&!w.image||filter==='missing'&&w.image||filter==='memo'&&!w.memo)return false
  if(['public','private'].includes(filter)&&filter!==w.status||filter==='unknown'&&states[w.status])return false
  return terms.every(t=>w.search.includes(t))
 }).sort(sorting[db.preferences.sort])
 if(!visible.some(w=>w.id===selected))selected=''
 const ids=new Set(visible.map(w=>w.id))
 for(const id of picked)if(!ids.has(id))picked.delete(id)
}

// Missing covers use a visibly abstract placeholder, never a remote image.
function fallback(id,large=false){
 let seed=29
 for(const char of id)seed=(Math.imul(seed,31)+char.charCodeAt(0))>>>0
 const random=()=>((seed=(Math.imul(seed,1664525)+1013904223)>>>0)/4294967296)
 const palette=[['#193949','#39847f','#aeead4'],['#342b5c','#8066a4','#f6c6e3'],['#23324e','#4873af','#99d5fe'],['#3b2f49','#a46070','#ffcf9e'],['#163047','#377a90','#cbefed'],['#1e3948','#52817b','#f9dfaa'],['#303057','#5665ab','#e6cbfb']][seed%7]
 const [dark,mid,glow]=palette
 const key=(large?'d':'g')+id
 const x=Math.round(48+random()*220),y=Math.round(35+random()*35)
 const line=(height,amp)=>{
  const p=()=>Math.round(height-random()*amp)
  return `M0 ${p()} Q34 ${p()} 76 ${p()} T150 ${p()} T225 ${p()} T320 ${p()}V170H0Z`
 }
 let dots=''
 for(let i=0;i<13;i++) dots+=`<circle cx="${Math.floor(random()*320)}" cy="${Math.floor(random()*96)}" r="${i%4?0.75:1.2}" opacity="${i%4?.5:.95}"/>`
 return `<svg class="placeholder" aria-hidden="true" viewBox="0 0 320 168" preserveAspectRatio="xMidYMid slice">
  <defs><linearGradient id="${key}" x1=".2" y1="0" x2=".65" y2="1"><stop stop-color="${dark}"/><stop offset=".68" stop-color="${mid}"/><stop offset="1" stop-color="${glow}"/></linearGradient></defs>
  <path d="M0 0H320V168H0Z" fill="url(#${key})"/>
  <g fill="${glow}">${dots}<circle cx="${x}" cy="${y}" r="${16+Math.round(random()*16)}" opacity=".84"/></g>
  <g fill="none" stroke="${glow}" stroke-width=".7" opacity=".48"><ellipse cx="${x}" cy="${y}" rx="69" ry="14" transform="rotate(-19 ${x} ${y})"/><circle cx="${x}" cy="${y}" r="46" opacity=".4"/></g>
  <path d="${line(118,36)}" opacity=".65" fill="${dark}"/><path d="${line(139,36)}" fill="${dark}"/>
  <path d="${line(163,28)}" fill="#0a162a" opacity=".6"/>
 </svg>`
}
const missingArt=new Map()
function missingLabel(w){
 const reason=w.imageMissing?'画像なし（404）':w.canFetch?'画像未取得':!w.folder?'未分類':w.status!=='public'?'公開対象外':'取得先なし'
 return `<span class="no-photo" title="${reason}" aria-label="${reason}">${icon('photo',14)}${reason}</span>`
}
function cover(w,large=false){
 if(w.image)return `<div class="cover"><img class="thumb" data-id="${w.id}" src="image/${w.id}?v=${loaded}" loading="${large?'eager':'lazy'}" alt=""></div>`
 const notFound=missingLabel(w)
 if(large){
  const retrieve=w.canFetch?button('imageOne',w.imageMissing?'再試行':'画像を取得','import','compact fetch-cover'):''
  return `<div class="cover">${fallback(w.id,true)}${notFound}${retrieve}</div>`
 }
 return `<div class="cover" data-art="${w.id}">${notFound}</div>`
}
const artwork=new IntersectionObserver(entries=>{
 for(const item of entries){
  if(!item.isIntersecting)continue
  const el=item.target
  artwork.unobserve(el)
  if(!el.isConnected||el.firstElementChild?.classList.contains('placeholder'))continue
  const id=el.dataset.art
  if(!missingArt.has(id))missingArt.set(id,fallback(id))
  el.insertAdjacentHTML('afterbegin',missingArt.get(id))
 }
},{rootMargin:'300px'})
document.addEventListener('error',e=>{
 const img=e.target
 if(img.matches?.('.thumb')){
   const parent=img.parentElement
   parent.innerHTML=fallback(img.dataset.id,!!parent.closest('#detail'))+'<span class="no-photo" title="保存画像を読み取れません">'+icon('warn',14)+'</span>'
 }
},true)
function worldCard(w){
 const isPicked=picked.has(w.id),showCheck=many||isPicked
 const active=selected===w.id
 return `<article class="card${active?' active':''}${isPicked?' picked':''}" data-id="${w.id}" draggable="true">
  <button type="button" class="card-main" data-action="world" aria-pressed="${active||isPicked}" aria-label="${esc(w.name)}">
   ${cover(w)}
   <span class="card-body">
    <strong title="${esc(w.name)}">${esc(w.name)}</strong>
    <span class="author" title="${esc(w.author)}">${label(w.author,'作者情報なし')}</span>
   </span>
   <span class="location ${w.folder.startsWith('VRChat/')?'online':''}" title="${esc(trail(w.folder))}">
    ${icon(w.folder.startsWith('VRChat/')?'globe':w.folder?'folder':'tray',14)}<span>${esc(folderName(w.folder))}</span>${w.memo?icon('note',14):''}
   </span>
   <span class="list-date">${esc(date(w.added||w.firstSeen))}</span>
  </button>
  ${mini('pick',isPicked?'選択を解除':'選択','check',`aria-pressed="${isPicked}"`,'pick'+(showCheck?' show':''))}
  ${mini('pin',w.pinned?'ピン留めを解除':'ピン留め','pin',`aria-pressed="${w.pinned}"`,'pin'+(w.pinned?' on':''))}
 </article>`
}
function batch(){
 const n=picked.size
 $('#batch').innerHTML=(refinement?`<div class="refinement">${icon('filter',14)}<span>${esc(refinement.label)}</span>${button('clearMatches','抽出を解除','close','text-button')}</div>`:'')+(!many?'':`<div class="batch">
  ${button('selectAll',n===visible.length&&n?'選択を解除':'すべて選択','select','compact')}
  <strong>${number(n)} 件を選択</strong><div class="spacer"></div>
  ${button('detach','分類から外す','unassign','compact',n?'':'disabled')}
  ${button('move','移動','move','primary compact',n?'':'disabled')}
  ${mini('endMany','選択を終了','close')}</div>`)
}
function welcome(){
 return `<div class="welcome">
   <div class="intro-art" aria-hidden="true">${fallback('wrld_00000000-0000-0000-0000-000000000001',true)}<img src="mark.svg" alt=""></div>
   <h2>ワールドを取り込む</h2>
   <p>お気に入りをこの PC に保存して、いつでも検索・整理できます。</p>
   <div class="sources">${sourceButtons()}</div>
   ${button('settings','取り込み元の設定','settings','text-button')}
  </div>`
}
function sourceButtons(){
 return ['vrcx','vrcx0','vrchat'].map(key=>`<button class="source" data-action="source" data-source="${key}">
 <span class="source-icon">${icon(key==='vrchat'?'globe':'database',22)}</span>
 <span><strong>${sourceNames[key]}</strong><small>${key==='vrchat'?'公式アカウントから取得・要認証':db.sources[key]?'この PC のデータベースから取り込み':'データベースの場所を設定'}</small></span>${icon('next',16)}</button>`).join('')
}
function emptyResults(){
 if(term||filter!=='all'||tag||refinement)return empty('search','一致するワールドがありません','キーワードや絞り込み条件を変更してください。',button('clearFilter','条件をクリア'))
 if(area==='VRChat'&&!db.hasBaseline)return empty('globe','VRChat と接続','公式のお気に入りを読み取ると、グループ別に整理できます。',button('official','取得内容を確認','import','primary'))
 if(!db.worlds.length&&area==='all')return welcome()
 if(area==='pinned')return empty('pin','ピン留めしたワールドはありません','カードのピンを押すと、ここからすぐに開けます。',button('home','ワールド一覧へ'))
 if(area==='unassigned')return empty('tray','未分類のワールドはありません','分類から外しても、ワールドの保存情報とメモはここに残ります。')
 return empty('folder','このフォルダーは空です','ワールドを左のフォルダーにドラッグするか、詳細から移動できます。',button('home','ワールド一覧へ'))
}
function draw(reset=false){
 query()
 const scroll=$('#scroll')
 const top=reset?0:scroll.scrollTop
 $('#toolbar').innerHTML=toolbar()
 batch()
 artwork.disconnect()
 scroll.innerHTML=visible.length?`<div class="cards ${db.preferences.view}">${visible.map(worldCard).join('')}</div>`:emptyResults()
 scroll.scrollTop=top
 scroll.querySelectorAll('[data-art]').forEach(el=>artwork.observe(el))
 imageStatus()
 detail()
}
function detail(){
 const w=byID.get(selected)
 const el=$('#detail')
 el.hidden=!w
 if(!w){el.innerHTML='';return}
 const info=[['公開状況',resolveStatus(w)],['取得元',sourceNames[w.source]||w.source||'—'],['ワールド更新日',date(w.updated)],['初回保存日',date(w.firstSeen)],['お気に入り登録日',date(w.added)]]
 el.innerHTML=`<header><strong>ワールド詳細</strong><div class="spacer"></div>
 ${mini('pin',w.pinned?'ピン留めを解除':'ピン留め','pin',`aria-pressed="${w.pinned}"`)}
 ${mini('closeDetail','詳細を閉じる','close')}</header>
 <div class="detail-scroll">
  ${cover(w,true)}
  <h2>${esc(w.name)}</h2>
  <div class="byline">${label(w.author,'作者情報なし')}</div>
  <div class="pair actions">${button('url','公式ページを開く','link','primary')}${mini('copy','URL をコピー','copy')}</div>
  <section class="block">
    <div class="row"><h3>所属</h3>${button('move','移動','move','compact')}</div>
    <div class="current-folder">${icon(w.folder.startsWith('VRChat/')?'globe':w.folder?'folder':'tray',16)}<span>${esc(trail(w.folder))}</span></div>
    ${w.folder?button('detach','分類から外す','unassign','text-button subtle'):''}
  </section>
  <section class="block">
   <div class="row"><h3>メモ・タグ</h3>${button('editNote','編集','note','compact')}</div>
   ${w.tags.length?`<div class="chips">${w.tags.map(t=>`<button data-action="tag" data-tag="${esc(t)}"># ${esc(t)}</button>`).join('')}</div>`:''}
   ${w.memo?`<p>${esc(w.memo)}</p>`:'<span class="muted">メモはありません</span>'}
  </section>
  ${w.worldTags.length?`<section class="block"><h3>ワールドタグ</h3><div class="chips">${w.worldTags.map(t=>`<button data-action="worldTag" data-tag="${esc(t)}"># ${esc(t)}</button>`).join('')}</div></section>`:''}
  <section class="block"><h3>ワールド情報</h3>
    <p>${label(w.description,'説明はありません')}</p>
    <dl>${info.map(([key,value])=>`<dt>${key}</dt><dd>${esc(value)}</dd>`).join('')}</dl>
    <div class="id-line"><code>${esc(w.id)}</code>${mini('copyId','ID をコピー','copy')}</div>
    ${button('record','保存フォルダーを開く','folderOpen','text-button')}
  </section>
 </div>`
 el.querySelector('.detail-scroll').scrollTop=0
}
function switchArea(key,t=''){
 area=key;tag=t;refinement=null
 if(t)area='all'
 selected='';picked.clear();many=false;term='';filter='all'
 $('#search').value=''
 refreshNav()
 draw(true)
}
function refreshNav(){
 const pos=$('#tree').scrollTop
 $('#sidebar').innerHTML=sidebar()
 $('#tree').scrollTop=pos
}
function selectWorld(id){
 selected=selected===id?'':id
 document.querySelectorAll('.card.active').forEach(c=>{c.classList.remove('active');c.querySelector('.card-main').setAttribute('aria-pressed','false')})
 if(selected){
  const el=$(`.card[data-id="${selected}"]`)
  el?.classList.add('active')
  el?.querySelector('.card-main').setAttribute('aria-pressed','true')
 }
 detail()
 if(selected)$(`.card[data-id="${selected}"]`)?.scrollIntoView({block:'nearest'})
}
function pick(id){
 many=true;selected=''
 if(picked.has(id))picked.delete(id);else picked.add(id)
 draw()
}
function editNote(){
 const w=byID.get(selected)
 dialog('メモ・タグ',`<p class="subtitle">${esc(w.name)}</p>
 <label class="field">個人メモ<textarea name="memo" maxlength="8000" data-track autofocus rows="6" placeholder="雰囲気や、また訪れたい理由など">${esc(w.memo)}</textarea></label>
 <label class="field">タグ<input name="tags" data-track value="${esc(w.tags.join('、'))}" placeholder="景色、写真撮影、夜景"><small>「、」またはカンマで区切って20個まで</small></label>
 ${hint('この PC にのみ保存します。VRChat には送信しません。')}`,'保存',async form=>{
  const tags=String(form.get('tags')).split(/[,、]/).map(x=>x.trim()).filter(Boolean)
  const allowed=new Set(tags.map(fold))
  if(allowed.size!==tags.length)throw Error('同じタグが複数あります。')
  const memo=String(form.get('memo'))
  await annotate(w,{memo,tags})
  closeDialog()
  toast('メモとタグを保存しました')
 })
}
async function annotate(w,patch){
 const note={memo:w.memo,pinned:w.pinned,tags:w.tags,...patch}
 db.personalRevision=await rpc('annotate',{revision:db.personalRevision,id:w.id,note})
 Object.assign(w,note)
 folderCounts.set('pinned',db.worlds.filter(item=>item.pinned).length)
 indexWorld(w)
 if(tag&&!db.worlds.some(w=>w.tags.includes(tag)))tag=''
 refreshNav();draw()
}
async function prefs(change){
 const preferences={...db.preferences,...change}
 db.personalRevision=await rpc('preferences',{revision:db.personalRevision,preferences})
 db.preferences=preferences
 setTheme()
 draw()
}

function classify(){
 const scope=visible.slice()
 if(!scope.length)return
 const choices={world:'ワールドタグ',personal:'個人タグ',author:'作者',text:'名前・説明・メモ'}
 const fields={world:w=>w.worldTags,personal:w=>w.tags,author:w=>w.author?[w.author]:[]}
 const catalogs={}
 for(const [key,values] of Object.entries(fields)){
  const items=new Map()
  for(const w of scope)for(const value of new Set(values(w)))items.set(value,(items.get(value)||0)+1)
  catalogs[key]=[...items].sort((a,b)=>b[1]-a[1]||collator.compare(a[0],b[0]))
 }
 const missing=scope.filter(w=>w.needsTags)
 let mode=catalogs.world.length||missing.length?'world':catalogs.personal.length?'personal':'text'
 let result=[],exact=false
 dialog('条件で分類',`<p class="subtitle">表示中の ${number(scope.length)} 件から抽出します。移動先には既存のフォルダーか、新しいローカルフォルダーを選べます。</p>
 <div class="match-mode" role="group" aria-label="分類条件">${Object.entries(choices).map(([k,v])=>`<button type="button" data-mode="${k}">${v}</button>`).join('')}</div>
 ${missing.length?`<div id="missingTags" class="row"><small>公開ワールドのタグ未取得　${number(missing.length)} 件</small>
 <button type="button" class="text-button" id="getTags">${icon('import',15)}ワールドタグを取得</button></div>`:''}
 <label class="field"><span id="matchTitle"></span><input id="matchWord" type="search" autocomplete="off" maxlength="200" autofocus></label>
 <div id="suggestions" class="chips"></div>
 <div id="matchPreview" aria-live="polite"></div>`,
 '移動先を選ぶ',()=>{
   if(result.length)chooseMove(result.map(w=>w.id))
 },{wide:true,left:'<button type="button" id="showMatches">抽出して選択</button>'})
 const input=$('#matchWord'),chips=$('#suggestions'),show=$('#showMatches'),submit=modal.querySelector('[type=submit]')
 function renderResults(){
  const str=fold(input.value).trim()
  const words=str.split(/\s+/).filter(Boolean)
  result=str?scope.filter(w=>{
   if(mode==='text'){
    const fields=fold([w.name,w.description,w.memo].join(' '))
    return words.every(word=>fields.includes(word))
   }
   return fields[mode](w).some(v=>exact?fold(v).trim()===str:fold(v).includes(str))
  }):[]
  show.disabled=submit.disabled=!result.length
  chips.hidden=mode==='text'
  if(!chips.hidden){
   const options=catalogs[mode].filter(([v])=>fold(v).includes(str)).slice(0,12)
   chips.innerHTML=options.map(([v,n])=>`<button type="button" data-value="${esc(v)}" aria-pressed="${exact&&v===input.value}">${esc(v)} <small>${number(n)}</small></button>`).join('')||
    `<span class="muted">${catalogs[mode].length?'一致する候補はありません。':mode==='world'?'この一覧には保存済みのワールドタグがありません。作者や説明文でも抽出できます。':'この一覧にはまだ登録されていません。'}</span>`
  }
  $('#matchPreview').innerHTML=!str?hint('候補を選ぶと完全一致、入力すると部分一致で抽出します。'):
   `<div class="row"><strong>該当するワールド　${number(result.length)} 件</strong><small>${exact?'完全一致':'部分一致'}</small></div>
   ${result.length?`<div class="matches">${result.map(w=>`<div title="${esc(w.name)}"><span>${esc(w.name)}</span><small>${esc(trail(w.folder))}</small></div>`).join('')}</div>`:''}`
 }
 function setMode(key){
  mode=key
  if(missing.length)$('#missingTags').hidden=key!=='world'
  exact=false
  input.value=''
  for(const b of modal.querySelectorAll('[data-mode]'))b.setAttribute('aria-pressed',b.dataset.mode===key)
  $('#matchTitle').textContent=choices[key]
  input.placeholder=mode==='text'?'キーワードを空白で区切って検索':'入力するか、下の候補を選択'
  renderResults()
  input.focus()
 }
 for(const b of modal.querySelectorAll('[data-mode]'))b.addEventListener('click',()=>setMode(b.dataset.mode))
 chips.addEventListener('click',e=>{
  const item=e.target.closest('[data-value]')
  if(item){input.value=item.dataset.value;exact=true;renderResults()}
 })
 input.addEventListener('input',()=>{exact=false;renderResults()})
 $('#getTags')?.addEventListener('click',()=>tagOptions(missing))
 show.addEventListener('click',()=>{
  if(!result.length)return
  refinement={ids:new Set(result.map(w=>w.id)),label:choices[mode]+'「'+input.value.trim()+'」'}
  closeDialog()
  selected='';many=true;picked=new Set(refinement.ids)
  draw(true)
 })
 setMode(mode)
}

function targetOptions(current,localOnly){
 const options=db.folders.filter(f=>!localOnly||!f.group)
 return options.sort(compareFolders).map(f=>option(f.path,trail(f.path)+(f.capacity?` (${folderCounts.get(f.path)||0}/${f.capacity})`:''),current)).join('')
}
function changesHTML(changes,mode='local'){
 if(!changes.length)return ''
 const name=s=>s?trail(s):mode==='local'?'未分類':'公式未登録'
 return `<div class="changes">${changes.map(c=>`<div class="change"><strong>${esc(byID.get(c.id)?.name||c.id)}</strong><span>${esc(name(c.from))}${icon('arrow',14)}${esc(name(c.to))}</span></div>`).join('')}</div>`
}
function chooseMove(ids,create=false){
 if(!create&&!ids.length)return
 const start=area.startsWith('Local')?area:'Local'
 const heading=create?'フォルダーを作成':`${ids.length} 件の移動`
 dialog(heading,`<label class="field">${create?'親フォルダー':'移動先'}
 <select name="destination">${targetOptions(start,create)}</select></label>
 <label class="field">${create?'フォルダー名':'新しいフォルダーを作る場合のみ入力'}<input name="folder" ${create?'autofocus required':''} maxlength="64" placeholder="${create?'例：写真撮影':'ローカルにのみ作成できます'}"></label>
 ${create?'':hint('移動はこの PC 内で行います。公式との違いは「差分を確認」で確認できます。')}`, '内容を確認',form=>previewEdit({ids,destination:form.get('destination'),folder:String(form.get('folder')).trim()}))
}
async function previewEdit(params,action='move'){
 const p=await rpc(action,{revision:db.revision,...params})
 const folders=(p.added||[]).map(f=>`<p>作成　${esc(trail(f))}</p>`).join('')+
   (p.removed||[]).map(f=>`<p>整理　${esc(trail(f))}</p>`).join('')
 const restoring=action==='restore'
 const detach=action==='move'&&!params.destination
 const removing=action==='removeFolder'
 const title=restoring?'分類を復元':removing?'空フォルダーを削除':detach?'分類から外す':'分類の変更を確認'
 const actionName=restoring?'復元する':removing?'削除する':detach?'分類から外す':p.changes.length?'移動する':'作成する'
 dialog(title,`<p class="subtitle">${p.changes.length?`${number(p.changes.length)} 件のワールドの所属を変更します。`:''}</p>
 ${folders}${changesHTML(p.changes)}
 ${p.warning&&!removing?hint('変更範囲にご注意ください。多数のワールドの変更またはフォルダーの整理を含みます。','warn'):''}
 ${p.official?hint('VRChat のグループを含みます。公式の変更は「VRChat に反映」で別途確認してください。','warn'):''}
 ${hint(detach?'保存情報とメモは残ります。「未分類」から再登録できます。':restoring?'ローカルの分類を復元します。メモや画像、公式アカウントは変更しません。':'変更前の分類は復元ポイントに保存します。')}`,
 actionName,async()=>{
  await applyRefresh('applyEdit',{token:p.token},n=>n?'分類を更新し、中身のあるフォルダーを残しました':'分類を更新しました')
 },{danger:detach||removing,wide:p.changes.length>0})
}
function hideFolderMenu(restore=false){
 if(menu.hidden)return
 menu.hidden=true
 menuOrigin?.setAttribute('aria-expanded','false')
 if(restore)menuOrigin?.focus({preventScroll:true})
 menuOrigin=null
}
function showFolderMenu(anchor,x,y){
 if(busy||modal.open)return
 hideFolderMenu()
 const row=anchor.closest('[data-remote]')
 if(!row)return
 const path=row.dataset.remote
 menuOrigin=anchor
 anchor.setAttribute('aria-expanded','true')
 const item=(a,t,i,attr='')=>button(a,t,i,'',`role="menuitem" ${attr}`)
 menu.innerHTML=`${item('openGroup','フォルダーを開く','folderOpen','data-path="'+esc(path)+'"')}
  <hr>
  ${item('official','VRChat から読み込む','import')}
  ${item('backup','VRChat 全体を ZIP に保存','backup','data-scope="VRChat"')}
  ${item('history','履歴・復元','time')}
  <hr>
  ${item('compare','差分を確認','compare')}
  ${item('sync','VRChat に反映','upload')}
  <hr>
  ${item('session','ログイン管理','account')}`
 menu.hidden=false
 const r=anchor.getBoundingClientRect()
 menu.style.left=Math.max(6,Math.min(x??r.right-10,innerWidth-menu.offsetWidth-8))+'px'
 menu.style.top=Math.max(6,Math.min(y??r.bottom,innerHeight-menu.offsetHeight-8))+'px'
 menu.querySelector('button').focus({preventScroll:true})
}
document.addEventListener('contextmenu',e=>{
 const row=e.target.closest('[data-remote]')
 if(!row)return
 e.preventDefault()
 showFolderMenu(row.querySelector('[data-action=navigate]'),e.clientX,e.clientY)
})
document.addEventListener('pointerdown',e=>{
 if(!menu.contains(e.target)&&!e.target.closest('[data-action=folderMenu]'))hideFolderMenu()
})
document.addEventListener('keydown',e=>{
 const anchor=e.target.closest('button[data-action=navigate][aria-haspopup=menu]')
 if(anchor&&(e.key==='ContextMenu'||(e.shiftKey&&e.key==='F10'))){
  e.preventDefault()
  showFolderMenu(anchor)
  return
 }
 if(menu.hidden)return
 if(e.key==='Escape'||e.key==='Tab'){
  if(e.key==='Escape')e.preventDefault()
  hideFolderMenu(true)
  e.stopImmediatePropagation()
  return
 }
 const choices=[...menu.querySelectorAll('button')]
 const index=choices.indexOf(document.activeElement)
 const keys={Home:0,End:choices.length-1,ArrowDown:(index+1)%choices.length,ArrowUp:(index+choices.length-1)%choices.length}
 if(Object.hasOwn(keys,e.key)){e.preventDefault();choices[keys[e.key]].focus()}
 else if(e.key!=='Enter'&&e.key!==' ')hideFolderMenu(true)
 e.stopImmediatePropagation()
})
window.addEventListener('blur',()=>hideFolderMenu())
window.addEventListener('resize',()=>hideFolderMenu())
document.addEventListener('scroll',e=>{if(!menu.contains(e.target))hideFolderMenu()},true)

async function saveBackup(scope){
 const item=await rpc('backup',{source:scope})
 const label=scope==='VRChat'?'VRChat':'ライブラリ全体'
 toast(`${label}の ${number(item.count)} 件を ZIP に保存しました。履歴・復元から開けます。`)
}
async function history(){
 const archives=await rpc('listBackups')
 const points=db.points.map(p=>`<div class="point"><div><strong>${generations[p.key]}</strong><small>${esc(new Date(p.at).toLocaleString('ja-JP'))} ・ ${p.count} 件</small></div>${button('restore','復元内容を確認','time','compact',`data-key="${p.key}"`)}</div>`).join('')
 const zips=archives.map(item=>`<div class="point"><div title="${esc(item.name)}"><strong>${item.scope==='VRChat'?'VRChat':'ライブラリ全体'}　${esc(new Date(item.at).toLocaleString('ja-JP'))}</strong><small>ZIP ・ ${(item.bytes/1048576).toFixed(2)} MB</small></div>${button('restore','復元内容を確認','time','compact',`data-key="${esc(item.name)}"`)}</div>`).join('')
 dialog('履歴・復元',`<p>保存時の分類をこの PC に戻します。実行前に戻す内容を確認できます。</p>
 <h3>手動で保存した ZIP</h3>${zips?`<div class="archives">${zips}</div>`:'<p class="muted">左下の「バックアップ」でライブラリ全体を保存できます。</p>'}
 <h3>分類の復元ポイント</h3>${points||'<p class="muted">まだ復元ポイントがありません。</p>'}
 ${hint('分類の復元ではメモ、画像、VRChat の登録内容を変更しません。ZIP に含まれるデータはフォルダーから確認できます。')}`,'',null,{wide:true,left:button('backups','ZIP の保存先を開く','folderOpen','compact')})
}
function importDialog(){
 dialog('取り込み',`<p>取得元を選択してください。取り込み済みのワールドは ID で照合します。</p><div class="sources">${sourceButtons()}</div>`, '',null,{left:button('images','画像を取得','photo','compact')})
}
function importFrom(key){
 if(key==='vrchat')return official()
 if(!db.sources[key])return settings(true)
 dialog(`${sourceNames[key]} から取り込み`,`<p>ローカルのお気に入りとキャッシュ済みの情報を読み取ります。新しいワールドは取得元のフォルダーに振り分けます。</p>
 <div class="file-path">${esc(db.config.import[key==='vrcx'?'vrcxPath':'vrcx0Path'])}</div>
 ${hint('元のデータベースは読み取り専用です。既存の分類は維持し、未分類のワールドも取得元にあれば再分類します。')}
 ${imageOption('Local')}`,'取り込む',async form=>{
  const want=form.has('download')
  const ok=await applyRefresh('import',{source:key,revision:db.revision},r=>`${r.Worlds} 件を照合し、${r.Shortcuts.Added} 件を分類しました。${want?'':imageReminder('Local')}`)
  if(!ok)return
  switchArea('all')
  if(want)downloadArea('Local')
 })
 modal.dataset.progress='ローカルのお気に入りを取り込んでいます'
}
const downloadConflicts=new Set(['newFolder','removeFolder','move','detach','restore','history','backup','compare','classify','refresh','source','import','images','imageOne','sync','official','session','settings','logout'])
const inArea=key=>db.worlds.filter(w=>w.folder===key||w.folder.startsWith(key+'/'))
const available=worlds=>worlds.filter(w=>w.canFetch&&!w.image)
const fresh=worlds=>available(worlds).filter(w=>!w.imageMissing)
function imageStatus(){
 const have=visible.filter(w=>w.image).length
 const count=fresh(visible).length
 $('#status').innerHTML=`<span>${icon('database',14)}保存済み ${number(db.worlds.length)} 件</span>
 <span title="表示中のワールドに保存した画像">${icon('photo',14)}画像 ${number(have)} / ${number(visible.length)}</span>
 <div class="spacer"></div>
 ${downloading?'':button('images',count?'画像を取得（'+number(count)+'）':'画像の確認','import','text-button')}`
}
function imageOption(key){
 return `<div class="image-option"><label class="checkbox"><input type="checkbox" name="download">
 ${areas[key]}の未取得の公開画像も取得する</label>
 <small>VRChat の画像配信先に接続します。上限400件。前回404の画像は除きます。取得中も閲覧や中止ができます。</small></div>`
}
function imageReminder(key){
 const n=fresh(inArea(key)).length
 return n?`${areas[key]}の公開画像 ${number(n)} 件は、一覧下部から取得できます。`:''
}
function downloadArea(key){
 const worlds=fresh(inArea(key))
 if(!worlds.length){toast('新たに取得できる公開画像はありません');return}
 beginDownload(worlds.slice(0,400))
}
function images(id='',choice=''){
 const scopes=[]
 if(id){
  const w=byID.get(id)
  scopes.push(['one',w.name,[w]])
 }else{
  if(picked.size)scopes.push(['selected','選択したワールド',visible.filter(w=>picked.has(w.id))])
  if(area!=='all'||refinement||term||tag||filter!=='all')scopes.push(['visible','表示中の一覧（'+currentTitle()+'）',visible])
  scopes.push(['all','すべてのワールド',area==='all'&&!refinement&&!term&&!tag&&filter==='all'?visible:db.worlds])
  for(const key of ['Local','VRChat']){
   const items=inArea(key)
   if(items.length)scopes.push([key,areas[key]+' 全体',items])
  }
 }
 const [scope,name,items]=scopes.find(([key])=>key===choice)||scopes[0]
 const retry=available(items).filter(w=>w.imageMissing)
 const candidates=id?available(items):fresh(items),n=candidates.length,limit=Math.min(400,n)
 const existing=items.filter(w=>w.image).length
 const selector=id?`<p>「${esc(name)}」の公開画像だけを対象にします。</p>`:
  `<label class="field">取得範囲<select name="imageScope">${scopes.map(([key,text,worlds])=>option(key,text+' ・ '+number(worlds.length)+' 件',scope)).join('')}</select></label>`
 dialog('ワールド画像を取得',`${selector}
 <dl class="summary"><dt>取得候補</dt><dd>${number(n)} 件</dd><dt>画像あり</dt><dd>${number(existing)} 件</dd>
 ${!id&&retry.length?`<dt>前回 404</dt><dd>${number(retry.length)} 件</dd>`:''}
 <dt>対象外・未分類</dt><dd>${number(items.length-existing-n-(id?0:retry.length))} 件</dd></dl>
 ${retry.length?hint('前回の取得時に画像が見つかりませんでした（404）。'+(id?'同じ取得先に再接続します。':'一括取得から除外しています。ワールド詳細から個別に再試行できます。')):''}
 ${n&&!id?`<label class="field">今回の取得件数<input type="number" name="limit" min="1" max="${limit}" value="${limit}" required><small id="estimate"></small></label>`:''}
 ${n?hint('VRChat の公開画像をこの PC に保存します。取得中も一覧を閲覧できます。'):hint('この範囲に追加で取得できる公開画像はありません。')}`,
 n?'取得する':'',form=>{
  const length=id?1:Number(form.get('limit'))
  if(!Number.isInteger(length)||length<1||length>limit)throw Error('取得件数を確認してください。')
  closeDialog()
  beginDownload(candidates.slice(0,length))
 })
 modal.querySelector('[name=imageScope]')?.addEventListener('change',e=>images('',e.target.value))
 const count=modal.querySelector('[name=limit]')
 if(count){
  const estimate=()=>{
   const v=count.valueAsNumber
   $('#estimate').textContent=count.validity.valid?
     (v>=60?'約'+Math.ceil(v/60)+'分〜':'約'+v+'秒〜')+'（1秒に1件が目安）'+(n>400?'　1回400件まで':''):''
  }
  estimate()
  count.addEventListener('input',estimate)
 }
}
function tagOptions(worlds,scope=picked.size&&worlds.some(w=>picked.has(w.id))?'selected':'visible'){
 const selection=worlds.filter(w=>picked.has(w.id))
 const targets=scope==='selected'?selection:worlds
 const limit=Math.min(400,targets.length)
 dialog('ワールドタグを取得',`<p>タグが未取得の公開ワールドを対象にします。VRChat にログインして対象のワールド ID を送信し、タグをこの PC に保存します。お気に入りや分類は変更しません。</p>
 ${selection.length?`<label class="field">取得範囲<select name="tagScope">
 ${option('selected','選択中 ・ '+number(selection.length)+' 件',scope)}
 ${option('visible','表示中 ・ '+number(worlds.length)+' 件',scope)}
 </select></label>`:`<p>表示中の取得候補　${number(worlds.length)} 件</p>`}
 <label class="field">今回の取得件数<input name="limit" type="number" min="1" max="${limit}" value="${limit}" required>
 <small>一覧の順に 1 秒に 1 件程度、1 回 400 件まで。途中で中止できます。</small></label>
 ${hint('本人利用向けの試験機能です。利用条件を確認し、ログインを求められたらダイアログに入力してください。')}`,
 '取得する',form=>{
  const count=Number(form.get('limit'))
  if(!Number.isInteger(count)||count<1||count>limit)throw Error('取得件数を確認してください。')
  closeDialog()
  beginDownload(targets.slice(0,count),'worldTags')
 },{left:button('session','ログイン管理','account','compact')})
 modal.querySelector('[name=tagScope]')?.addEventListener('change',e=>tagOptions(worlds,e.target.value))
}
function beginDownload(worlds,kind='thumbnails'){
 if(downloading||!worlds.length)return
 if(!db.revision||db.pending){toast('フォルダーと途中の反映を確認してください。',true);return}
 const ids=worlds.map(w=>w.id)
 const tags=kind==='worldTags',label=tags?'タグ':'画像'
 downloading={kind,ids:new Set(ids),stopping:false}
 const bar=$('#download')
 bar.hidden=false
 bar.innerHTML=`${icon(tags?'tag':'photo',17)}<strong id="downloadLabel" role="status">${tags?'タグ取得の準備中・必要に応じてログイン':'画像の準備中'}　${ids.length} 件</strong>
 <progress value="0" max="${ids.length}" aria-label="取得の進捗"></progress>
 ${button('cancelDownload',label+'の取得を中止','','compact')}`
 imageStatus()
 rpc(kind,{revision:db.revision,ids,limit:ids.length}).then(r=>{
   if(tags){
    toast((r.cancelled?'取得を中止しました。':'')+'タグ情報を '+number(r.saved)+' 件保存しました。'+(r.skipped?'取得対象外 '+number(r.skipped)+' 件。':'')+'「条件で分類」から確認できます。')
    return
   }
   const msg=r.Cancelled?'取得を中止しました。':''
   const skipped=r.NotFound>0?'　取得先なし '+number(r.NotFound)+' 件':''
   toast(msg+'画像を '+number(r.Downloaded)+' 件保存しました。'+skipped)
 },err=>toast(errorText(err),true)).finally(()=>{
   downloading=null
   bar.hidden=true
   bar.innerHTML=''
   if(tags)draw()
   else imageStatus()
 })
}
async function cancelDownload(){
 if(!downloading||downloading.stopping)return
 const task=downloading
 task.stopping=true
 const stop=$('#download button')
 stop.disabled=true
 $('#downloadLabel').textContent='取得を中止しています'
 try{
  if(!await rpc('cancelDownload')&&downloading===task){
   task.stopping=false
   stop.disabled=false
   $('#downloadLabel').textContent='取得状況を確認しています'
  }
 }catch(e){task.stopping=false;stop.disabled=false;showError(e)}
}
function onTagProgress(p){
 if(downloading?.kind!=='worldTags')return
 if(!downloading.stopping){
  $('#downloadLabel').textContent=`タグを取得中　${p.current} / ${p.total}　保存 ${p.saved} 件`
  $('#download progress').value=p.current
 }
 if(!p.savedId||!downloading.ids.has(p.savedId))return
 const w=byID.get(p.savedId)
 if(!w)return
 w.worldTags=p.tags||[]
 w.needsTags=false
 indexWorld(w)
 if(selected===w.id)detail()
}
function onImageProgress(p){
 if(downloading?.kind!=='thumbnails')return
 if(!downloading.stopping){
  $('#downloadLabel').textContent=`画像を取得中　${p.current} / ${p.total}　保存 ${p.downloaded} 件`
  const meter=$('#download progress')
  meter.max=Math.max(1,p.total)
  meter.value=p.savedId||p.missingId?p.current:Math.max(0,p.current-1)
 }
 const id=p.savedId||p.missingId
 if(!id||!downloading.ids.has(id))return
 const w=byID.get(id)
 if(!w)return
 w.image=!!p.savedId
 w.canFetch=!!p.missingId
 w.imageMissing=!!p.missingId
 if(w.image&&(filter==='image'||filter==='missing')){draw();return}
 const card=$(`.card[data-id="${w.id}"] .cover`)
 if(card&&w.image){artwork.unobserve(card);card.outerHTML=cover(w)}
 if(card&&w.imageMissing){
  const label=card.querySelector('.no-photo')
  if(label)label.outerHTML=missingLabel(w)
 }
 if(selected===w.id){
  const large=$('#detail .cover')
  if(large)large.outerHTML=cover(w,true)
 }
 imageStatus()
}
async function applyRefresh(action,data,message){
 let result
 try{result=await rpc(action,data)}catch(e){
  closeDialog()
  try{await reload()}catch{}
  dialog('処理結果の確認',hint(errorText(e),'warn')+(db.pending?button('sync','途中の反映を確認','sync'):'')+button('logs','ログフォルダーを開く','folderOpen','text-button'))
  return
 }
 closeDialog()
 await reload()
 toast(message(result))
 return true
}
function settings(pathsOnly=false){
 const c=db.config
 const levels=k=>['trace','debug','info','warn','error','off'].map(s=>option(s,s,c.log[k].toLowerCase())).join('')
 dialog('設定',`
 <div class="row"><h3>表示テーマ</h3><label><select name="theme" data-track>${[['dark','ダーク'],['light','ライト'],['system','システム設定']].map(([id,n])=>option(id,n,db.preferences.theme)).join('')}</select></label></div>
 <h3>取り込み元</h3>
 ${pathsOnly?hint('データベースの絶対パスを指定してください。空欄で標準の場所に戻せます。'):''}
 ${['vrcx','vrcx0'].map((k,i)=>`<label class="field">${sourceNames[k]} のデータベース　${db.sources[k]?'（検出済み）':'（未検出）'}<input name="${k}" value="${esc(c.import[i?'vrcx0Path':'vrcxPath'])}" data-track></label>`).join('')}
 <details><summary>ログと診断</summary>
 <div class="pair"><label class="field">コンソール<select name="console" data-track>${levels('consoleLevel')}</select></label>
 <label class="field">ファイル<select name="file" data-track>${levels('fileLevel')}</select></label></div>
 <label class="checkbox"><input type="checkbox" name="logging" data-track ${c.log.fileEnabled?'checked':''}>ファイルにログを保存</label>
 ${button('logs','ログを開く','folderOpen','text-button')}<small>ログの変更は次回起動時に反映します。</small></details>
 <h3>保存先</h3><div class="file-path">${esc(db.root)}</div>
 <div class="row">${button('root','保存先を開く','folderOpen','compact')}<small>${esc(db.build)}</small></div>
 `,'設定を保存',async form=>{
  const config={schemaVersion:1,import:{vrcxPath:form.get('vrcx').trim(),vrcx0Path:form.get('vrcx0').trim()},log:{consoleLevel:form.get('console'),fileLevel:form.get('file'),fileEnabled:form.has('logging')}}
  await rpc('config',{config,revision:db.configRevision})
  if(form.get('theme')!==db.preferences.theme)await prefs({theme:form.get('theme')})
  closeDialog()
  await reload()
  toast('設定を保存しました')
  if(pathsOnly)importDialog()
 },{wide:true,left:button('session','ログイン管理','account','compact')})
}
async function session(){
 const status=await rpc('session')
 const logged=status.state==='authenticated'
 const connected=status.state!=='disconnected'
 const old=connected&&!status.window
 const standalone=connected&&status.window&&!status.ownedWindow
 dialog('ログイン管理',`<div class="point account-state">${icon('account',21)}<strong>VRChat</strong><span class="spacer"></span><strong>${logged?'ログイン済み':connected?'未ログイン':'未接続'}</strong></div>
 ${old?hint('以前の常駐認証に接続しています。現在のセッションはそのまま使えます。新しいログイン画面、グループの表示名、ワールドタグを使うには、ログアウトしてからここで再度ログインしてください。','warn'):''}
 ${standalone?hint(logged?'以前の認証プログラムに接続中です。今のログイン状態はそのまま使えます。ここでログアウトしてからログインすると、本体の中央にログイン画面が開きます。':'以前の認証プログラムに接続中です。「常駐認証を終了」を選んでからログインすると、本体の中央にログイン画面が開きます。'):''}
 ${logged?hint('アプリを閉じてもログイン状態は維持されます。'):hint('本人利用向けの試験機能です。利用条件を確認し、ご本人のアカウントでご利用ください。')}
 ${!logged?`<p>${old?'認証用コンソール':'ログインダイアログ'}に入力してください。ログインだけではお気に入りを読み取ったり変更したりしません。</p>`:''}
 ${connected?button('logout',logged?'ログアウトして常駐認証を終了':'常駐認証を終了','logout','compact'):''}`,
 logged?'':'ログイン',async()=>{await rpc('login');await session()})
 modal.dataset.progress='VRChat のログイン状態を確認しています'
}
async function compareDialog(){
 await reload()
 if(db.pending){dialog('差分を確認',hint('VRChat への反映が途中です。「VRChat に反映」で処理状況を確認してください。','warn'));return}
 if(!db.revision){dialog('差分を確認',hint('フォルダーと保存状態を確認し、再読み込みしてください。','warn'));return}
 const n=db.changes.length
 dialog('差分を確認',`<p class="subtitle">前回確認した VRChat の所属と、この PC の「VRChat」フォルダーを比較します。</p>
 ${db.hasBaseline?`<div class="point"><strong>前回の所属 → この PC の分類</strong><b>${n} 件</b></div>${changesHTML(db.changes,'remote')||hint('保存済みの所属と一致しています。')}`:
 hint('まだ公式の所属を保存していません。「取り込み」から VRChat を読み込んでください。')}
 ${hint('ここまでの確認はオフラインです。最新の情報を読み取っても、公式への変更は行いません。')}`,
 db.hasBaseline?'最新の VRChat と比較':'',()=>official('compare'),{wide:true})
}
async function syncDialog(){
 await reload()
 if(db.pending)return recovery()
 if(!db.revision){dialog('VRChat に反映',hint('フォルダーの構成を確認してください。反映を開始できません。','warn'));return}
 const n=db.changes.length
 dialog('VRChat に反映',`<p>この PC の「VRChat」フォルダーの分類を、公式のお気に入りに反映します。「ローカル」のワールドは追加しません。</p>
 ${db.hasBaseline?`<div class="point"><strong>保存済みの所属からの変更</strong><b>${n} 件</b></div>${changesHTML(db.changes,'remote')}`:hint('まず、公式のお気に入りとグループを読み込んでください。')}
 ${n>1?hint('反映できるのは 1 ワールドずつです。変更を 1 件に絞ってください。','warn'):''}
 ${hint('「VRChat」から外したワールドは公式のお気に入りからも外れます。反映の前に最新の情報を読み取り、変更内容を再確認します。')}`,
 '公式から取得して比較',()=>official('apply'),{wide:true,left:button('session','ログイン管理','account','compact')})
}
function official(mode='read'){
 if(db.pending){toast('「VRChat に反映」で途中の処理を確認してください。',true);return}
 dialog('公式のお気に入りを読み取る',`<p>VRChat に接続し、本人のグループ・所属・ワールド情報をこの PC に保存します。認証が必要な場合はログインダイアログが開きます。</p>
 ${!db.hasBaseline?hint('初回は、ローカルに同じワールドがある場合に公式の分類へ移します。','warn'):''}
 ${hint('本人利用向けの試験機能です。利用条件上許容される場合のみ実行してください。公式側の書き込みは行いません。')}
 ${imageOption('VRChat')}`,
 '読み取りを開始',async form=>{
  const want=form.has('download')
  let r
  try{r=await rpc('official',{revision:db.revision,source:mode==='apply'?'apply':''})}catch(e){
    closeDialog()
    await reload()
    dialog('読み取り結果',hint(errorText(e),'warn')+button('logs','ログを開く','folderOpen','text-button'))
    return
  }
  const desc=`${r.groups} グループ・${r.favorites} 件を取得しました。${r.unavailable?`詳細を取得できないワールドが ${r.unavailable} 件あります。`:''}`
  if(r.count&&mode!=='apply'){
   closeDialog()
   await reload()
   dialog('最新の VRChat との差分',`<p>${esc(desc)}</p>${changesHTML(r.changes,'remote')}
   ${hint('読み取りが完了しました。VRChat は変更していません。変更する場合は一覧上部の「VRChat に反映」を選んでください。')}`,'',null,{wide:true,afterClose:want?()=>downloadArea('VRChat'):null})
   return
  }
  if(!r.count){
   closeDialog()
   await reload()
   if(want){toast(desc+'所属の差分はありません。');downloadArea('VRChat')}
   else dialog('公式との比較が完了',`<p>${esc(desc)}</p>${hint('所属の差分はありません。'+imageReminder('VRChat'))}`)
   return
  }
  dialog('公式への変更予定',`<p>${esc(desc)}</p>${changesHTML(r.changes,'remote')}
  ${want?hint('この画面を閉じた後、選択済みの公開画像の取得を開始します。'):''}
  ${!r.token?hint('複数ワールドまたは大きな変更を含むため、この計画は適用できません。','warn'):
   hint('この操作で公式のお気に入りが変わります。解除・再登録により、登録IDや順序が変わる場合があります。','warn')}
  ${r.token?'<label class="checkbox"><input type="checkbox" required>上記の1ワールドに限り、VRChat への変更を許可する</label>':''}`,
  r.token?`公式に反映（${r.count} 操作）`:'',async()=>{
    afterClose=null
    const ok=await applyRefresh('sync',{token:r.token},()=> '公式への反映と再取得による照合が完了しました')
    if(ok&&want)downloadArea('VRChat')
  },{danger:true,wide:true,afterClose:()=>run('分類を再読み込みしています',async()=>{
    await reload()
    if(want)downloadArea('VRChat')
  })})
  modal.dataset.progress='公式の所属を確認して反映しています'
 })
 modal.dataset.progress='VRChat に接続しています'
}
async function recovery(){
 const p=await rpc('recovery')
 const title=p.restoring?'元の所属への復元を再開':'途中の反映を確認'
 dialog(title,`<p>確定済み ${p.done} / ${p.count} 操作${p.unknown?' ・ 応答が未確定の操作があります':''}</p>
 <h3>進行中の計画</h3>${changesHTML(p.changes,'remote')}
 ${p.unconfirmed?`<h3>結果が未確定の操作</h3>${changesHTML([p.unconfirmed],'remote')}${hint('このワールドの元の状態は「'+(p.original?trail(p.original):'公式未登録')+'」です。実行時に公式の状態を確認します。','warn')}`:''}
 ${p.restoring?'':`<h3>確定済みの変更から元の所属へ復元する場合</h3>${changesHTML(p.rollback,'remote')||'<p>確認済みの範囲に差分はありません。</p>'}`}
 ${hint('適用前に公式側を再照合します。復元しても登録 ID と順序は元に戻らない場合があります。ローカルの分類は変更しません。','warn')}
 <label class="field">処理方法<select name="mode">${option('resume','中断した処理を再開','resume')}${p.restoring?'':option('rollback','元の所属へ復元','')}</select></label>
 <label class="checkbox"><input type="checkbox" required>上記の処理による公式への変更を許可する</label>`,
 '実行',form=>applyRefresh(form.get('mode'),{token:p.token},()=> '反映の復旧と照合が完了しました'),{wide:true,danger:true,left:button('session','ログイン管理','account','compact')})
 modal.dataset.progress='同期記録を照合しています'
}

async function copyText(content){
 try{await navigator.clipboard.writeText(content)}
 catch{
  const temp=document.createElement('textarea')
  temp.value=content
  document.body.append(temp)
  temp.select()
  const ok=document.execCommand('copy')
  temp.remove()
  if(!ok)throw Error('コピーできません。テキストを選択してください。')
 }
 toast('クリップボードにコピーしました')
}
const actions={
 navigate:b=>switchArea(b.dataset.path),
 home:()=>switchArea('all'),
 tag:b=>switchArea('all',b.dataset.tag),
 worldTag:b=>{
  const value=b.dataset.tag
  switchArea('all')
  refinement={label:'ワールドタグ「'+value+'」',ids:new Set(db.worlds.filter(w=>w.worldTags.includes(value)).map(w=>w.id))}
  draw(true)
 },
 clearMatches:()=>{refinement=null;many=false;picked.clear();draw(true)},
 classify,
 toggleSidebar:()=>{
  if(selected&&window.innerWidth<=1050){selectWorld(selected);shell.classList.remove('nav-hidden')}
  else shell.classList.toggle('nav-hidden')
 },
 collapse:b=>{
   const key=b.dataset.path
   if(collapsed.has(key))collapsed.delete(key);else collapsed.add(key)
   refreshNav()
 },
 many:()=>{many=!many;picked.clear();selected='';draw()},
 endMany:()=>{many=false;picked.clear();draw()},
 selectAll:()=>{picked=picked.size===visible.length?new Set():new Set(visible.map(w=>w.id));draw()},
 pick:(_,id)=>pick(id),
 world:(_,id,e)=>many||e.ctrlKey||e.metaKey?pick(id):selectWorld(id),
 closeDetail:()=>{if(selected)selectWorld(selected)},
 clearFilter:()=>switchArea(area),
 refresh:()=>run('保存情報を再読み込みしています',async()=>{await reload();toast('再読み込みしました')}),
 openFavorites:()=>rpc('open',{source:'favorites'}),
 root:()=>rpc('open',{source:'root'}),
 logs:()=>rpc('open',{source:'logs'}),
 backups:()=>rpc('open',{source:'backups'}),
 showFolder:()=>rpc('open',{source:'folder',destination:area,revision:db.revision}),
 folderMenu:b=>menu.hidden?showFolderMenu(b):hideFolderMenu(true),
 openGroup:b=>rpc('open',{source:'folder',destination:b.dataset.path,revision:db.revision}),
 record:()=>rpc('open',{source:'record',id:selected}),
 url:()=>rpc('open',{source:'url',id:selected}),
 copy:()=>copyText(urlFor(selected)),
 copyId:()=>copyText(selected),
 pin:(_,id)=>run('保存しています',async()=>{const w=byID.get(id);await annotate(w,{pinned:!w.pinned})}),
 editNote,
 list:()=>run('表示を切り替えています',()=>prefs({view:'list'})),
 grid:()=>run('表示を切り替えています',()=>prefs({view:'grid'})),
 move:()=>chooseMove(many?[...picked]:[selected]),
 detach:()=>run('差分を確認しています',()=>previewEdit({ids:many?[...picked]:[selected],destination:''})),
 newFolder:()=>chooseMove([],true),
 removeFolder:()=>run('フォルダーを確認しています',()=>previewEdit({destination:area},'removeFolder')),
 import:importDialog,
 source:b=>importFrom(b.dataset.source),
 compare:()=>run('保存済みの所属と比較しています',compareDialog),
 sync:()=>run('VRChat への反映内容を確認しています',syncDialog),
 official:()=>run('読み取りの準備をしています',()=>official()),
 session:()=>run('認証状態を確認しています',session),
 logout:()=>dialog('常駐認証の終了',hint('この PC のほかの配布ビルドも含め、次回の公式接続時に再認証が必要になります。','warn'),'ログアウトして終了',async()=>{
    await rpc('logout');closeDialog();toast('ログアウトして常駐認証を終了しました')
 },{danger:true}),
 backup:b=>run('ZIP を作成して内容を検証しています',()=>saveBackup(b.dataset.scope||'Library')),
 history:()=>run('履歴を読み込んでいます',history),
 restore:b=>run('復元対象を確認しています',()=>previewEdit({generation:b.dataset.key},'restore')),
 settings:()=>settings(),
 images:()=>run('保存画像を調べています',images),
 imageOne:()=>run('保存画像を調べています',()=>images(selected)),
 cancelDownload,
 closeDialog:dismiss,
 keepEditing:()=>{$('#discard').hidden=true},
 discard:closeDialog,
 retry:()=>start()
}
document.addEventListener('click',async e=>{
 const b=e.target.closest('button[data-action]')
 if(!b||busy||b.disabled)return
 const action=b.dataset.action
 if(action!=='folderMenu')hideFolderMenu(true)
 if(downloading&&downloadConflicts.has(action)){toast('取得の完了後に操作できます。先に取得を中止することもできます。');return}
 if(dirty&&action==='session'){showError(Error('設定を保存するか、編集を終了してください。'));return}
 try{
  await actions[action]?.(b,b.closest('[data-id]')?.dataset.id||selected,e)
 }catch(err){showError(err)}
})
document.addEventListener('input',e=>{
 if(e.target.id==='search'){term=e.target.value;draw(true)}
})
document.addEventListener('change',e=>{
 const el=e.target
 if(el.id==='filter'){filter=el.value;draw(true)}
 if(el.id==='sort')run('並べ替えています',()=>prefs({sort:el.value}))
})
document.addEventListener('keydown',e=>{
 if(modal.open||busy||!db||e.isComposing)return
 if(e.ctrlKey&&e.key.toLowerCase()==='k'){e.preventDefault();$('#search').focus();$('#search').select();return}
 if(e.key==='F5'){e.preventDefault();if(!downloading)actions.refresh();else toast('取得後に再読み込みできます');return}
 if(e.key==='Escape'){
  if(document.activeElement===$('#search')&&term){term='';$('#search').value='';draw(true)}
  else if(many)actions.endMany()
  else if(selected)actions.closeDetail()
 }
 if(e.target.matches('input,select,textarea'))return
 if(e.ctrlKey&&e.key.toLowerCase()==='a'&&visible.length){
   e.preventDefault();many=true;selected='';picked=new Set(visible.map(w=>w.id));draw()
 }
 if(['ArrowLeft','ArrowRight'].includes(e.key)&&selected){
  const next=visible[visible.findIndex(w=>w.id===selected)+(e.key==='ArrowLeft'?-1:1)]
  if(next){e.preventDefault();selectWorld(next.id)}
 }
})
let dragging=null
document.addEventListener('dragstart',e=>{
 const card=e.target.closest('.card')
 if(!card||busy||downloading){e.preventDefault();return}
 const id=card.dataset.id
 dragging=picked.has(id)?[...picked]:[id]
 e.dataTransfer.setData('text/plain','VRCWorldStorage')
 e.dataTransfer.effectAllowed='move'
})
document.addEventListener('dragover',e=>{
 const target=e.target.closest('[data-drop]')
 document.querySelector('.over')?.classList.remove('over')
 if(!dragging||!target)return
 e.preventDefault()
 target.classList.add('over')
})
document.addEventListener('dragend',()=>{dragging=null;document.querySelector('.over')?.classList.remove('over')})
document.addEventListener('drop',e=>{
 e.preventDefault()
 const destination=e.target.closest('[data-drop]')?.dataset.drop
 if(!dragging||!destination||busy)return
 const ids=dragging
 dragging=null
 document.querySelector('.over')?.classList.remove('over')
 run('移動先を確認しています',()=>previewEdit({ids,destination}))
})
async function start(){
 try{
  await reload({preserve:false})
  if(window.vrcwsSmoke){
   if(db.worlds.length&&!$('.card'))throw Error('ワールドを表示できません。')
   const first=db.worlds.find(w=>w.image)
   if(first){
    const img=new Image()
    img.src=`image/${first.id}?v=${loaded}`
    await img.decode()
    post('image-ready')
   }
  }
  post('ready')
 }catch(err){
  shell.innerHTML=empty('warn','ライブラリを開けません',errorText(err),button('retry','再試行','refresh'))
  post('ui-error')
 }
}
start()
