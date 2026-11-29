package worldimage

import (
	"bytes"
	"context"
	"encoding/binary"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"testing"
)

func TestSaveGenerate(t *testing.T){
	root:=t.TempDir()
	id:="wrld_01234567-89ab-cdef-0123-456789abcdef"
	world:=filepath.Join(root,"data","worlds",id)
	if err:=os.MkdirAll(world,0700);err!=nil{t.Fatal(err)}
	if err:=os.WriteFile(filepath.Join(world,"world.json"),[]byte("{}"),0600);err!=nil{t.Fatal(err)}
	source:=filepath.Join(root,"画像.png")
	img:=image.NewNRGBA(image.Rect(0,0,120,60))
	img.SetNRGBA(0,0,color.NRGBA{255,0,0,255})
	var b bytes.Buffer
	if err:=png.Encode(&b,img);err!=nil{t.Fatal(err)}
	if err:=os.WriteFile(source,b.Bytes(),0600);err!=nil{t.Fatal(err)}
	r,err:=Save(context.Background(),root,id,"thumbnail",source)
	if err!=nil{t.Fatal(err)}
	again,err:=Save(context.Background(),root,id,"thumbnail",source)
	if err!=nil||again!=r{t.Fatalf("repeat: %v %v",again,err)}
	path,err:=Generate(root,id)
	if err!=nil{t.Fatal(err)}
	got,err:=os.ReadFile(path)
	if err!=nil{t.Fatal(err)}
	if len(got)<22||binary.LittleEndian.Uint16(got[2:])!=1||binary.LittleEndian.Uint32(got[18:])!=22||int(binary.LittleEndian.Uint32(got[14:]))!=len(got)-22{t.Fatal("invalid ICO")}
	decoded,err:=png.Decode(bytes.NewReader(got[22:]))
	if err!=nil||decoded.Bounds()!=image.Rect(0,0,64,64){t.Fatal("invalid ICO image",err)}
	if err:=os.Remove(path);err!=nil{t.Fatal(err)}
	if _,err:=Generate(root,id);err!=nil{t.Fatal(err)}
	if _,err:=Generate(root,id);err!=nil{t.Fatal(err)}
	img.SetNRGBA(0,0,color.NRGBA{0,255,0,255})
	b.Reset()
	if err:=png.Encode(&b,img);err!=nil{t.Fatal(err)}
	if err:=os.WriteFile(source,b.Bytes(),0600);err!=nil{t.Fatal(err)}
	if _,err:=Save(context.Background(),root,id,"thumbnail",source);err==nil{t.Fatal("overwritten first image")}
	if err:=os.WriteFile(source,[]byte("not an image"),0600);err!=nil{t.Fatal(err)}
	if _,err:=Save(context.Background(),root,id,"image",source);err==nil{t.Fatal("invalid image accepted")}
	if _,err:=Save(context.Background(),root,"../bad","image",source);err==nil{t.Fatal("invalid ID accepted")}
	original:=filepath.Join(world,"images","thumbnail","original.png")
	if err:=os.WriteFile(original,[]byte("corrupt"),0600);err!=nil{t.Fatal(err)}
	if _,err:=Generate(root,id);err==nil{t.Fatal("corrupt image accepted")}
}
