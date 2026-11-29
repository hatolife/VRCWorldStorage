package configui

import (
	"html"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strings"
	"testing"

	"github.com/hatolife/VRCWorldStorage/internal/config"
)

func TestUI(t *testing.T) {
	base := t.TempDir()
	t.Setenv("APPDATA", base)
	t.Setenv("XDG_CONFIG_HOME", base)
	u := &UI{Root:t.TempDir(),Token:"test-token",Host:"127.0.0.1:1234"}
	post := func(origin, revision string) int {
		form := url.Values{"token":{u.Token},"revision":{revision},"consoleLevel":{"debug"},"fileLevel":{"trace"},"fileEnabled":{"true"},"vrcxPath":{filepath.Join(u.Root,"VRCX.sqlite3")}}
		r := httptest.NewRequest("POST","http://"+u.Host+"/"+u.Token+"/save",strings.NewReader(form.Encode()))
		r.Header.Set("Content-Type","application/x-www-form-urlencoded")
		r.Header.Set("Origin",origin)
		w := httptest.NewRecorder()
		u.ServeHTTP(w,r)
		return w.Code
	}
	get := httptest.NewRequest("GET","http://"+u.Host+"/"+u.Token+"/",nil)
	w := httptest.NewRecorder()
	u.ServeHTTP(w,get)
	if w.Code!=200||!strings.Contains(w.Body.String(),`name="consoleLevel"`) { t.Fatal(w.Code) }
	for _, path := range []string{filepath.Join(base, "VRCX", "VRCX.sqlite3"), filepath.Join(base, "VRCX-0", "VRCX-0.sqlite3")} {
		if !strings.Contains(w.Body.String(), `value="`+html.EscapeString(path)+`"`) { t.Fatalf("missing default path: %s", path) }
	}
	if w.Header().Get("Referrer-Policy") != "same-origin" { t.Fatal("form navigation requires a same-origin referrer policy") }
	for _, origin := range []string{"", "null", "http://example.com", "https://"+u.Host, "http://"+u.Host+"/", "http://"+u.Host+"/other", "http://"+u.Host+"?x=1"} {
		if got := post(origin,"missing"); got != 403 { t.Fatalf("accepted invalid origin %q: %d", origin, got) }
	}
	if got := post("http://"+u.Host,"missing"); got != 303 { t.Fatal(got) }
	if got := post("http://"+u.Host,"missing"); got != 409 { t.Fatal(got) }
	s,err := config.Load(u.Root)
	if err != nil || s.Config.Log.ConsoleLevel != "debug"||s.Config.Import.VRCXPath!=filepath.Join(u.Root,"VRCX.sqlite3") { t.Fatalf("%+v %v",s,err) }
}

func TestUIInvalidInputsAndReset(t *testing.T) {
	stopped:=false
	u:=&UI{Root:t.TempDir(),Token:"test-token",Host:"127.0.0.1:1234",Stop:func(){stopped=true}}
	post:=func(host,action,token,revision,level,path string)int{
		t.Helper()
		form:=url.Values{"token":{token},"revision":{revision},"consoleLevel":{level},"fileLevel":{"trace"},"fileEnabled":{"true"},"vrcxPath":{path}}
		r:=httptest.NewRequest("POST","http://"+host+"/"+u.Token+"/"+action,strings.NewReader(form.Encode()))
		r.Header.Set("Content-Type","application/x-www-form-urlencoded")
		r.Header.Set("Origin","http://"+u.Host)
		w:=httptest.NewRecorder()
		u.ServeHTTP(w,r)
		return w.Code
	}
	for _,tc:=range []struct{host,action,token,level,path string;status int}{
		{"example.com","save",u.Token,"debug","",403},
		{u.Host,"save","bad","debug","",403},
		{u.Host,"save",u.Token,"invalid","",400},
		{u.Host,"save",u.Token,"debug","relative.sqlite3",400},
		{u.Host,"unknown",u.Token,"debug","",404},
	}{
		if status:=post(tc.host,tc.action,tc.token,"missing",tc.level,tc.path);status!=tc.status{t.Fatalf("%+v: %d",tc,status)}
	}
	s,err:=config.Load(u.Root)
	if err!=nil||s.Revision!="missing"{t.Fatalf("invalid requests wrote config: %+v %v",s,err)}
	if got:=post(u.Host,"save",u.Token,"missing","debug","");got!=303{t.Fatal(got)}
	s,err=config.Load(u.Root)
	if err!=nil{t.Fatal(err)}
	if got:=post(u.Host,"reset",u.Token,s.Revision,"","");got!=303{t.Fatal(got)}
	s,err=config.Load(u.Root)
	if err!=nil||s.Config!=config.Default(){t.Fatalf("reset: %+v %v",s,err)}
	if got:=post(u.Host,"stop",u.Token,"","","");got!=200||!stopped{t.Fatal("stop failed",got)}
}
