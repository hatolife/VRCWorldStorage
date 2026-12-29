package vrchatapi

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"regexp"
	"strings"

	"github.com/hatolife/VRCWorldStorage/internal/remote"
)

var favoriteIDPattern=regexp.MustCompile("^fvrt_[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$")

// SyncClient は既存の差分実行器用。認証済みアカウントに限定する。
// 読み取り用セッションを作るだけでは変更できない。
type SyncClient struct{
	session *Session
	account string
	writeAllowed bool
	last remote.State
}

var _ remote.Client=(*SyncClient)(nil)

// 書き込み権限は明示許可を受けた実行側からのみ渡す。
func NewSyncClient(s *Session,account string,writeAllowed bool)(*SyncClient,error){
	if s==nil||!userIDPattern.MatchString(account)||s.State()!=AuthAuthenticated||s.account!=account{return nil,fmt.Errorf("同期対象アカウントが一致しません。")}
	return &SyncClient{session:s,account:account,writeAllowed:writeAllowed},nil
}

func(c *SyncClient) check()error{
	if c.session.State()!=AuthAuthenticated||c.session.account!=c.account{return fmt.Errorf("同期対象アカウントの認証が無効です。")}
	return nil
}

// 実行器の操作前後で完全な所属状態を取得し、アカウントを照合する。
func(c *SyncClient) Read(ctx context.Context)(remote.State,error){
	c.last=remote.State{}
	if err:=c.check();err!=nil{return remote.State{},err}
	state,err:=c.session.readFavorites(ctx,nil)
	if err!=nil{return remote.State{},err}
	if err:=c.session.Check(ctx);err!=nil{return remote.State{},err}
	if err:=c.check();err!=nil{return remote.State{},err}
	if state.Account!=c.account{return remote.State{},fmt.Errorf("同期対象アカウントが変化しました。")}
	c.last=state
	return state,nil
}

func(c *SyncClient) World(ctx context.Context,id string)(remote.World,error){
	if err:=c.check();err!=nil{return remote.World{},err}
	w,ok,err:=c.session.ReadWorld(ctx,id)
	if err!=nil{return remote.World{},err}
	if !ok{return remote.World{},fmt.Errorf("ワールド詳細を取得できません。")}
	result:=remote.World{ID:id,Name:*w.Name}
	if w.ImageURL!=nil{result.ImageURL=*w.ImageURL}
	if w.ThumbnailImageURL!=nil{result.ThumbnailURL=*w.ThumbnailImageURL}
	return result,nil
}

// 書き込み直前に最後に確認した所属と対象を照合する。
func(c *SyncClient) writable()error{
	if !c.writeAllowed{return fmt.Errorf("実同期の明示許可がありません。")}
	if err:=c.check();err!=nil{return err}
	if c.last.Account!=c.account||!c.last.Complete{return fmt.Errorf("書き込み前の所属確認がありません。")}
	return nil
}

func(c *SyncClient) mutation(ctx context.Context,method,path string,body []byte)([]byte,error){
	c.last=remote.State{}
	status,b,err:=c.session.request(ctx,method,path,body,"","")
	if err!=nil{return nil,err}
	if status==401||status==403||status==429{
		_ = c.session.flow.observeStatus(status)
		c.session.account=""
	}
	// 既存実行器に停止対象の HTTP 状態を伝える。
	if status!=200{return nil,remote.StatusError{Code:status}}
	return b,nil
}

func(c *SyncClient) Add(ctx context.Context,id,group string)(remote.Favorite,error){
	var r remote.Favorite
	if err:=c.writable();err!=nil{return r,err}
	kind,name,ok:=strings.Cut(group,":")
	if !remote.ValidWorld(id)||!ok||(kind!="world"&&kind!="vrcPlusWorld")||name==""{return r,fmt.Errorf("追加対象が不正です。")}
	if remote.Membership(c.last)[id]!=""{return r,fmt.Errorf("追加対象は既に公式分類に属しています。")}
	capacity,count:=0,0
	for _,g:=range c.last.Groups{if g.Key()==group{capacity=g.Capacity}}
	for _,f:=range c.last.Favorites{if f.Group==group{count++}}
	if capacity<=count{return r,fmt.Errorf("追加先の空き容量がありません。")}
	b,err:=json.Marshal(struct{
		Type string `json:"type"`
		FavoriteID string `json:"favoriteId"`
		Tags []string `json:"tags"`
	}{kind,id,[]string{name}})
	if err!=nil{return r,err}
	response,err:=c.mutation(ctx,http.MethodPost,"/favorites",b)
	if err!=nil{return r,err}
	var f apiFavorite
	if json.Unmarshal(response,&f)!=nil||!favoriteIDPattern.MatchString(f.ID)||f.FavoriteID!=id||f.Type!=kind||len(f.Tags)!=1||f.Tags[0]!=name{return r,fmt.Errorf("追加応答が不正です。再取得で結果を確認します。")}
	return remote.Favorite{ID:f.ID,World:id,Group:group},nil
}

func(c *SyncClient) Delete(ctx context.Context,id string)error{
	if err:=c.writable();err!=nil{return err}
	if !favoriteIDPattern.MatchString(id){return fmt.Errorf("解除対象 ID が不正です。")}
	found:=false
	for _,f:=range c.last.Favorites{if f.ID==id{found=true;break}}
	if !found{return fmt.Errorf("解除対象は確認済み公式所属にありません。")}
	_,err:=c.mutation(ctx,http.MethodDelete,"/favorites/"+id,nil)
	return err
}
