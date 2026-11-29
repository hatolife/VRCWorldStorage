package remote

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"sync"
)

// Mock は合成データのみを扱う。Fault は変更前の障害を注入する。
type Mock struct{
	mu sync.Mutex
	State State
	Worlds map[string]World
	Images map[string][]byte
	Fault func(method,path string)int
	AfterMutation func()bool
	revision int
	next int
}

func(m *Mock)ServeHTTP(w http.ResponseWriter,r *http.Request){
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.Fault!=nil{if code:=m.Fault(r.Method,r.URL.Path);code!=0{if code==429{w.Header().Set("Retry-After","1")};w.WriteHeader(code);return}}
	w.Header().Set("Content-Type","application/json")
	send:=func(value any){_ = json.NewEncoder(w).Encode(value)}
	s:=Normalize(m.State)
	rev:=strconv.Itoa(m.revision)
	switch{
	case r.Method=="GET"&&r.URL.Path=="/mock/state":
		send(Header{s.Account,rev,s.Groups,len(s.Favorites)})
	case r.Method=="GET"&&r.URL.Path=="/mock/favorites":
		offset,e1:=strconv.Atoi(r.URL.Query().Get("offset"))
		n,e2:=strconv.Atoi(r.URL.Query().Get("n"))
		if e1!=nil||e2!=nil||offset<0||offset>len(s.Favorites)||n<1||n>100{w.WriteHeader(400);return}
		send(Page{rev,offset,len(s.Favorites),s.Favorites[offset:min(len(s.Favorites),offset+n)]})
	case r.Method=="GET"&&strings.HasPrefix(r.URL.Path,"/mock/image/"):
		b,ok:=m.Images[strings.TrimPrefix(r.URL.Path,"/mock/image/")]
		if !ok{w.WriteHeader(404);return}
		w.Header().Set("Content-Type","application/octet-stream")
		_,_=w.Write(b)
	case r.Method=="GET"&&strings.HasPrefix(r.URL.Path,"/mock/world/"):
		id:=strings.TrimPrefix(r.URL.Path,"/mock/world/")
		world,ok:=m.Worlds[id]
		if !ok{w.WriteHeader(404);return}
		send(world)
	case r.Method=="POST"&&r.URL.Path=="/mock/favorites":
		var req struct{World string;Group string}
		d:=json.NewDecoder(http.MaxBytesReader(w,r.Body,4096))
		d.DisallowUnknownFields()
		if d.Decode(&req)!=nil||!ValidWorld(req.World){w.WriteHeader(400);return}
		if _,ok:=m.Worlds[req.World];!ok{w.WriteHeader(403);return}
		m.next++
		id:=fmt.Sprintf("fvrt_ffffffff-0000-0000-0000-%012x",m.next)
		f:=Favorite{id,req.World,req.Group}
		s.Favorites=append(s.Favorites,f)
		if Validate(s)!=nil{w.WriteHeader(409);return}
		m.State=s
		m.revision++
		if m.AfterMutation!=nil&&m.AfterMutation(){w.WriteHeader(503);return}
		send(f)
	case r.Method=="DELETE"&&strings.HasPrefix(r.URL.Path,"/mock/favorites/"):
		id:=strings.TrimPrefix(r.URL.Path,"/mock/favorites/")
		for i,f:=range s.Favorites{
			if f.ID==id{
				s.Favorites=append(s.Favorites[:i],s.Favorites[i+1:]...)
				m.State=s
				m.revision++
				if m.AfterMutation!=nil&&m.AfterMutation(){w.WriteHeader(503);return}
				w.WriteHeader(204)
				return
			}
		}
		w.WriteHeader(404)
	default:w.WriteHeader(404)
	}
}
