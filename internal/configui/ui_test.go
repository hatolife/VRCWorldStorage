package configui

import (
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strings"
	"testing"

	"github.com/hatolife/VRCWorldStorage/internal/config"
)

func TestUI(t *testing.T) {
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
	if got := post("http://example.com","missing"); got != 403 { t.Fatal(got) }
	if got := post("http://"+u.Host,"missing"); got != 303 { t.Fatal(got) }
	if got := post("http://"+u.Host,"missing"); got != 409 { t.Fatal(got) }
	s,err := config.Load(u.Root)
	if err != nil || s.Config.Log.ConsoleLevel != "debug"||s.Config.Import.VRCXPath!=filepath.Join(u.Root,"VRCX.sqlite3") { t.Fatalf("%+v %v",s,err) }
}
