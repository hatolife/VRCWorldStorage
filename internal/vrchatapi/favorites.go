package vrchatapi

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"reflect"
	"strconv"

	"github.com/hatolife/VRCWorldStorage/internal/remote"
)

type favoriteLimits struct {
	MaxGroups map[string]int `json:"maxFavoriteGroups"`
	MaxPerGroup map[string]int `json:"maxFavoritesPerGroup"`
}
type apiGroup struct {
	Name string
	Type string
	OwnerID string `json:"ownerId"`
}
type apiFavorite struct {
	ID string
	FavoriteID string `json:"favoriteId"`
	Type string
	Tags []string
}

func(s *Session) get(ctx context.Context,path string,out any)error{
	if s.flow.State!=AuthAuthenticated||s.account==""{return fmt.Errorf("authenticated session required")}
	status,b,err:=s.request(ctx,http.MethodGet,path,nil,"","")
	if err!=nil{return err}
	if status!=200{
		_ = s.flow.observeStatus(status)
		s.account=""
		return HTTPError{status}
	}
	if json.Unmarshal(b,out)!=nil{return fmt.Errorf("invalid API JSON")}
	return nil
}

func getPages[T any](ctx context.Context,s *Session,path,kind string)([]T,error){
	result:=[]T{}
	for offset:=0;offset<10000;offset+=100{
		query:=url.Values{"type":{kind},"n":{"100"},"offset":{strconv.Itoa(offset)}}
		var page []T
		if err:=s.get(ctx,path+"?"+query.Encode(),&page);err!=nil{return nil,err}
		if page==nil||len(page)>100{return nil,fmt.Errorf("invalid API page")}
		result=append(result,page...)
		if len(page)<100{return result,nil}
	}
	return nil,fmt.Errorf("API page limit exceeded")
}

// 公式 API の所属レコードを既存の同期モデルに変換する。未完了状態は返さない。
func(s *Session) readFavorites(ctx context.Context)(remote.State,error){
	r:=remote.State{Account:s.account,Groups:[]remote.Group{},Favorites:[]remote.Favorite{}}
	var limits favoriteLimits
	if err:=s.get(ctx,"/auth/user/favoritelimits",&limits);err!=nil{return remote.State{},err}
	for _,kind:=range []string{"world","vrcPlusWorld"}{
		groups,err:=getPages[apiGroup](ctx,s,"/favorite/groups",kind)
		if err!=nil{return remote.State{},err}
		if len(groups)>limits.MaxGroups[kind]||len(groups)>0&&limits.MaxPerGroup[kind]<=0{return remote.State{},fmt.Errorf("invalid favorite limits")}
		for _,g:=range groups{
			if g.Type!=kind||g.OwnerID!=r.Account{return remote.State{},fmt.Errorf("favorite group owner/type mismatch")}
			r.Groups=append(r.Groups,remote.Group{Type:kind,Name:g.Name,Capacity:limits.MaxPerGroup[kind]})
		}
		items,err:=getPages[apiFavorite](ctx,s,"/favorites",kind)
		if err!=nil{return remote.State{},err}
		for _,f:=range items{
			if f.Type!=kind||len(f.Tags)!=1{return remote.State{},fmt.Errorf("unsupported favorite membership")}
			r.Favorites=append(r.Favorites,remote.Favorite{ID:f.ID,World:f.FavoriteID,Group:kind+":"+f.Tags[0]})
		}
	}
	r.Complete=true
	if err:=remote.Validate(r);err!=nil{return remote.State{},err}
	return remote.Normalize(r),nil
}

// 二回の読み取り結果と認証アカウントを照合してから完全状態として返す。
func(s *Session) ReadFavorites(ctx context.Context)(remote.State,error){
	first,err:=s.readFavorites(ctx)
	if err!=nil{return remote.State{},err}
	last,err:=s.readFavorites(ctx)
	if err!=nil{return remote.State{},err}
	if !reflect.DeepEqual(first,last){return remote.State{},fmt.Errorf("favorites changed during read")}
	if err:=s.Check(ctx);err!=nil{return remote.State{},err}
	if s.flow.State!=AuthAuthenticated||s.account!=first.Account{return remote.State{},fmt.Errorf("authentication changed during read")}
	return first,nil
}
