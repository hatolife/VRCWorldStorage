package remote

import (
	"context"
	"fmt"
	"regexp"
	"sort"
	"strings"
)

var worldID=regexp.MustCompile("^wrld_[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$")
var accountID=regexp.MustCompile("^usr_[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$")
var favoriteID=regexp.MustCompile("^fvrt_[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$")

type Group struct{
	Type string `json:"type"`
	Name string `json:"name"`
	Capacity int `json:"capacity"`
}

func (g Group)Key()string{return g.Type+":"+g.Name}

type Favorite struct{
	ID string `json:"id"`
	World string `json:"world"`
	Group string `json:"group"`
}

type State struct{
	Account string `json:"account"`
	Complete bool `json:"complete"`
	Groups []Group `json:"groups"`
	Favorites []Favorite `json:"favorites"`
}

type World struct{
	ID string `json:"id"`
	Name string `json:"name"`
	ImageURL string `json:"imageUrl"`
	ThumbnailURL string `json:"thumbnailUrl"`
}

type Client interface{
	Read(context.Context)(State,error)
	World(context.Context,string)(World,error)
	Add(context.Context,string,string)(Favorite,error)
	Delete(context.Context,string)error
}

func ValidWorld(id string)bool{return worldID.MatchString(id)}

func Validate(s State)error{
	if !s.Complete||!accountID.MatchString(s.Account)||s.Groups==nil||s.Favorites==nil{return fmt.Errorf("incomplete remote state")}
	groups,counts:=map[string]int{},map[string]int{}
	for _,g:=range s.Groups{
		if (g.Type!="world"&&g.Type!="vrcPlusWorld")||strings.TrimSpace(g.Name)==""||strings.ContainsAny(g.Name,":/\\\r\n")||g.Capacity<=0||g.Capacity>100000||groups[g.Key()]!=0{return fmt.Errorf("invalid remote group")}
		groups[g.Key()]=g.Capacity
	}
	ids,worlds:=map[string]bool{},map[string]bool{}
	for _,f:=range s.Favorites{
		if !favoriteID.MatchString(f.ID)||!ValidWorld(f.World)||ids[f.ID]||worlds[f.World]||groups[f.Group]==0{return fmt.Errorf("invalid or duplicate remote favorite")}
		ids[f.ID],worlds[f.World]=true,true
		counts[f.Group]++
		if counts[f.Group]>groups[f.Group]{return fmt.Errorf("remote group capacity exceeded")}
	}
	return nil
}

func Normalize(s State)State{
	s.Groups=append([]Group{},s.Groups...)
	s.Favorites=append([]Favorite{},s.Favorites...)
	sort.Slice(s.Groups,func(i,j int)bool{return s.Groups[i].Key()<s.Groups[j].Key()})
	sort.Slice(s.Favorites,func(i,j int)bool{return s.Favorites[i].World<s.Favorites[j].World})
	return s
}

func Membership(s State)map[string]string{
	m:=map[string]string{}
	for _,f:=range s.Favorites{m[f.World]=f.Group}
	return m
}
