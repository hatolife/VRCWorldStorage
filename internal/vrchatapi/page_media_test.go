package vrchatapi

import "testing"

func TestMediaReferences(t *testing.T){
	for _,tc:=range []struct{address,kind,mime string;want bool}{
		{"https://www.youtube.com/watch?v=1","Document","text/html",true},
		{"https://youtu.be/test","","",true},
		{"https://r1.googlevideo.com/videoplayback","XHR","application/octet-stream",true},
		{"https://example.invalid/film.MP4?x=1","Fetch","application/octet-stream",true},
		{"https://example.invalid/manifest","XHR","application/dash+xml",true},
		{"https://example.invalid/stream","Media","",true},
		{"https://example.invalid/stream","XHR","video/webm",true},
		{"https://example.invalid/image.png","Image","image/png",false},
		{"https://notyoutube.com/data.json","XHR","application/json",false},
	}{
		if got:=mediaResource(pageResource{URL:tc.address,Type:tc.kind,MIME:tc.mime});got!=tc.want{t.Fatalf("unexpected media detection: %+v",tc)}
	}
	v:=collectMediaReferences([]pageMediaReference{
		{URL:"https://example.invalid/clip",Kind:"video"},
		{URL:"https://youtu.be/example",Kind:"a"},
		{URL:"https://example.invalid/info",Kind:"a"},
		{URL:"blob:https://example.invalid/clip",Kind:"video"},
	},[]pageResource{{URL:"https://youtu.be/example"},{URL:"https://example.invalid/stream",MIME:"video/mp4"}})
	if len(v)!=3||v[0].URL!="https://example.invalid/clip"||v[1].URL!="https://youtu.be/example"||v[2].Kind!="network"{t.Fatalf("unexpected media list: %+v",v)}
}
