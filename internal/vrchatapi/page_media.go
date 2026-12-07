package vrchatapi

import (
	"net/url"
	"path"
	"strings"
)

// 動画配信サービスと一般的な動画・音声ファイルは参照 URL のみを保持する。
var mediaHosts=[]string{"youtube.com","youtu.be","youtube-nocookie.com","googlevideo.com","vimeo.com","vimeocdn.com","twitch.tv","ttvnw.net"}
var mediaExtensions=[]string{".mp4",".m4v",".webm",".mov",".avi",".mkv",".m3u8",".mpd",".m4s",".ts",".mp3",".m4a",".aac",".ogg",".oga",".ogv",".wav",".flac"}

func mediaURL(address string)bool{
	u,err:=url.Parse(address)
	if err!=nil{return false}
	host:=strings.ToLower(u.Hostname())
	for _,h:=range mediaHosts{if host==h||strings.HasSuffix(host,"."+h){return true}}
	ext:=strings.ToLower(path.Ext(u.Path))
	for _,v:=range mediaExtensions{if ext==v{return true}}
	return false
}

func mediaResource(r pageResource)bool{
	m:=strings.ToLower(strings.TrimSpace(strings.SplitN(r.MIME,";",2)[0]))
	return r.Type=="Media"||strings.HasPrefix(m,"video/")||strings.HasPrefix(m,"audio/")||m=="application/vnd.apple.mpegurl"||m=="application/x-mpegurl"||m=="application/dash+xml"||mediaURL(r.URL)
}

// 既知の動画配信 URL とファイルの読み込みをブラウザー側で省略する。
func mediaBlockPatterns()[]string{
	p:=[]string{}
	for _,h:=range mediaHosts{p=append(p,"*://"+h+"/*","*://*."+h+"/*")}
	for _,ext:=range mediaExtensions{p=append(p,"*"+ext,"*"+ext+"?*")}
	return p
}

type pageMediaReference struct{
	URL string `json:"url"`
	Kind string `json:"kind"`
}

// DOM に残る未ロードの動画参照と実通信に現れた動画参照を集約する。
func collectMediaReferences(dom []pageMediaReference,resources []pageResource)[]pageMediaReference{
	out:=[]pageMediaReference{}
	seen:=map[string]bool{}
	add:=func(v pageMediaReference){
		u,err:=url.Parse(v.URL)
		if err!=nil||(u.Scheme!="https"&&u.Scheme!="http")||u.Host==""||seen[v.URL]{return}
		seen[v.URL]=true
		out=append(out,v)
	}
	for _,v:=range dom{
		if v.Kind=="video"||v.Kind=="audio"||v.Kind=="source"||mediaURL(v.URL){add(v)}
	}
	for _,r:=range resources{if mediaResource(r){add(pageMediaReference{URL:r.URL,Kind:"network"})}}
	return out
}

const mediaDOMExpression=`Array.from(document.querySelectorAll('video, audio, video source, audio source, iframe[src], a[href], embed[src], object[data]')).flatMap(e => {
	const kind=e.tagName.toLowerCase();
	const urls=[e.currentSrc,e.src,e.href,e.data].filter(v=>typeof v==='string' && v.length>0);
	return urls.map(url=>({url,kind}));
})`
