package main

import (
	"bytes"
	"context"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"testing"

	"github.com/hatolife/VRCWorldStorage/internal/favorites"
	"github.com/hatolife/VRCWorldStorage/internal/layout"
	"github.com/hatolife/VRCWorldStorage/internal/worldimage"
)

func TestPreviewIcons(t *testing.T){
	dir:=t.TempDir()
	root:=filepath.Join(dir,"library")
	if err:=layout.Init(root);err!=nil{t.Fatal(err)}
	s:=suite{dir:dir,library:root}
	var img bytes.Buffer
	if err:=png.Encode(&img,image.NewRGBA(image.Rect(0,0,16,16)));err!=nil{t.Fatal(err)}
	ids:=[]string{testID,"wrld_00000000-0000-0000-0000-000000000002"}
	for i,id:=range ids{
		world:=filepath.Join(root,"data","worlds",id)
		if err:=os.MkdirAll(world,0700);err!=nil{t.Fatal(err)}
		if err:=os.WriteFile(filepath.Join(world,"world.json"),[]byte("{}"),0600);err!=nil{t.Fatal(err)}
		if i==0{
			if _,err:=worldimage.SaveBytes(context.Background(),root,id,"thumbnail","local",img.Bytes());err!=nil{t.Fatal(err)}
			if _,err:=worldimage.Generate(root,id);err!=nil{t.Fatal(err)}
		}
		if _,err:=favorites.Add(root,"Test",id,"World");err!=nil{t.Fatal(err)}
	}
	state,err:=favorites.Scan(root)
	if err!=nil||len(state.Entries)!=2{t.Fatal(state,err)}
	count,err:=s.previewIcons()
	if err!=nil||count!=1{t.Fatal(count,err)}
	items,err:=os.ReadDir(filepath.Join(dir,"icon-preview"))
	if err!=nil||len(items)!=1{t.Fatal(items,err)}
	got,err:=os.ReadFile(filepath.Join(dir,"icon-preview",items[0].Name()))
	if err!=nil{t.Fatal(err)}
	want,err:=os.ReadFile(filepath.Join(root,"favorites",filepath.FromSlash(state.Entries[0].Path)))
	if err!=nil||!bytes.Equal(got,want){t.Fatal("preview differs from original",err)}
	state,err=favorites.Scan(root)
	if err!=nil||len(state.Entries)!=2{t.Fatal("classification changed",state,err)}
}
