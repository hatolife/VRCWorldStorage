package worldimage

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"image"
	"image/color"
	_ "image/jpeg"
	"image/png"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"time"

	"github.com/hatolife/VRCWorldStorage/internal/safepath"
)

const maxBytes = 32 << 20
const maxPixels = 16 << 20

var worldID = regexp.MustCompile("^wrld_[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$")

type Record struct {
	SchemaVersion int       `json:"schemaVersion"`
	Format string           `json:"format"`
	SHA256 string           `json:"sha256"`
	AcquiredAt time.Time    `json:"acquiredAt"`
	Source string `json:"source"`
}

func worldDir(root,id string)(string,error){
	if !worldID.MatchString(id){return "",fmt.Errorf("invalid world ID")}
	p:=filepath.Join(root,"data","worlds",id)
	if err:=safepath.Check(filepath.Join(p,"world.json"));err!=nil{return "",err}
	info,err:=os.Lstat(filepath.Join(p,"world.json"))
	if err!=nil||!info.Mode().IsRegular(){return "",fmt.Errorf("invalid world record")}
	return p,nil
}

func readFile(path string, limit int64)([]byte,error){
	if err:=safepath.Check(path);err!=nil{return nil,err}
	info,err:=os.Lstat(path)
	if err!=nil{return nil,err}
	if !info.Mode().IsRegular()||info.Size()>limit{return nil,fmt.Errorf("invalid file or size")}
	f,err:=os.Open(path)
	if err!=nil{return nil,err}
	defer f.Close()
	b,err:=io.ReadAll(io.LimitReader(f,limit+1))
	if err!=nil{return nil,err}
	if int64(len(b))>limit{return nil,fmt.Errorf("file exceeds limit")}
	return b,nil
}

// サイズと実際のデコード結果を検証する。
func decode(b []byte)(image.Image,string,error){
	cfg,format,err:=image.DecodeConfig(bytes.NewReader(b))
	if err!=nil{return nil,"",fmt.Errorf("invalid image configuration")}
	if (format!="jpeg"&&format!="png")||cfg.Width<=0||cfg.Height<=0||int64(cfg.Width)>maxPixels/int64(cfg.Height){return nil,"",fmt.Errorf("unsupported image format or dimensions")}
	img,actual,err:=image.Decode(bytes.NewReader(b))
	if err!=nil||actual!=format||img.Bounds().Dx()!=cfg.Width||img.Bounds().Dy()!=cfg.Height{return nil,"",fmt.Errorf("invalid image data")}
	return img,format,nil
}

func digest(b []byte)string{h:=sha256.Sum256(b);return hex.EncodeToString(h[:])}

func writeFile(path string,b []byte)error{
	f,err:=os.OpenFile(path,os.O_CREATE|os.O_EXCL|os.O_WRONLY,0600)
	if err!=nil{return err}
	if _,err:=f.Write(b);err!=nil{f.Close();return err}
	if err:=f.Sync();err!=nil{f.Close();return err}
	return f.Close()
}

func load(dir string)(image.Image,Record,error){
	var r Record
	b,err:=readFile(filepath.Join(dir,"record.json"),4096)
	if err!=nil{return nil,r,err}
	d:=json.NewDecoder(bytes.NewReader(b))
	d.DisallowUnknownFields()
	if err:=d.Decode(&r);err!=nil{return nil,r,err}
	if d.Decode(new(any))!=io.EOF||r.SchemaVersion!=1||r.AcquiredAt.IsZero()||(r.Source!="local"&&r.Source!="mock"&&r.Source!="vrcx-cache"&&r.Source!="vrcx0-cache"&&r.Source!="public-thumbnail")||(r.Format!="jpeg"&&r.Format!="png"){return nil,r,fmt.Errorf("invalid image record")}
	b,err=readFile(filepath.Join(dir,"original."+r.Format),maxBytes)
	if err!=nil{return nil,r,err}
	if digest(b)!=r.SHA256{return nil,r,fmt.Errorf("image digest mismatch")}
	img,format,err:=decode(b)
	if err!=nil||format!=r.Format{return nil,r,fmt.Errorf("invalid stored image")}
	return img,r,nil
}

// 最初の正常な画像だけを確定し、異なる画像による上書きを拒否する。
func Save(ctx context.Context,root,id,kind,source string)(Record,error){
	b,err:=readFile(source,maxBytes)
	if err!=nil{return Record{},err}
	return SaveBytes(ctx,root,id,kind,"local",b)
}

func SaveBytes(ctx context.Context,root,id,kind,source string,b []byte)(Record,error){
	var r Record
	if len(b)>maxBytes||(source!="local"&&source!="mock"&&source!="vrcx-cache"&&source!="vrcx0-cache"&&source!="public-thumbnail"){return r,fmt.Errorf("invalid image source or size")}
	if kind!="thumbnail"&&kind!="image"{return r,fmt.Errorf("invalid image kind")}
	p,err:=worldDir(root,id)
	if err!=nil{return r,err}
	_,format,err:=decode(b)
	if err!=nil{return r,err}
	if err:=ctx.Err();err!=nil{return r,err}
	base:=filepath.Join(p,"images")
	if err:=safepath.EnsureDir(base);err!=nil{return r,err}
	lock:=filepath.Join(base,".save.lock")
	f,err:=os.OpenFile(lock,os.O_CREATE|os.O_EXCL|os.O_WRONLY,0600)
	if err!=nil{return r,err}
	defer os.Remove(lock)
	if err:=f.Close();err!=nil{return r,err}
	target:=filepath.Join(base,kind)
	if _,err:=os.Lstat(target);err==nil{
		_,old,err:=load(target)
		if err!=nil{return r,err}
		if old.SHA256!=digest(b){return r,fmt.Errorf("first image already exists")}
		return old,nil
	}else if !os.IsNotExist(err){return r,err}
	r=Record{1,format,digest(b),time.Now().UTC(),source}
	stage,err:=os.MkdirTemp(base,".staging-")
	if err!=nil{return r,err}
	defer os.RemoveAll(stage)
	if err:=writeFile(filepath.Join(stage,"original."+format),b);err!=nil{return r,err}
	meta,err:=json.MarshalIndent(r,"","\t")
	if err!=nil{return r,err}
	if err:=writeFile(filepath.Join(stage,"record.json"),append(meta,'\n'));err!=nil{return r,err}
	if err:=ctx.Err();err!=nil{return r,err}
	if err:=safepath.Check(base);err!=nil{return r,err}
	return r,safepath.PublishNew(stage,target)
}

// PNG を格納した 64 ピクセルの ICO を生成する。
func ico(img image.Image)([]byte,error){
	const n=64
	bounds:=img.Bounds()
	w,h:=bounds.Dx(),bounds.Dy()
	dw,dh:=n,n
	if w>h{dh=max(1,n*h/w)}else{dw=max(1,n*w/h)}
	dst:=image.NewNRGBA(image.Rect(0,0,n,n))
	for y:=0;y<dh;y++{
		for x:=0;x<dw;x++{
			dst.SetNRGBA((n-dw)/2+x,(n-dh)/2+y,color.NRGBAModel.Convert(img.At(bounds.Min.X+x*w/dw,bounds.Min.Y+y*h/dh)).(color.NRGBA))
		}
	}
	var payload bytes.Buffer
	if err:=png.Encode(&payload,dst);err!=nil{return nil,err}
	header:=make([]byte,22)
	binary.LittleEndian.PutUint16(header[2:],1)
	binary.LittleEndian.PutUint16(header[4:],1)
	header[6],header[7]=n,n
	binary.LittleEndian.PutUint16(header[10:],1)
	binary.LittleEndian.PutUint16(header[12:],32)
	binary.LittleEndian.PutUint32(header[14:],uint32(payload.Len()))
	binary.LittleEndian.PutUint32(header[18:],22)
	return append(header,payload.Bytes()...),nil
}

// 初回サムネイルからキャッシュを再生成する。サムネイル未取得時は初回画像を使う。
func Generate(root,id string)(string,error){
	p,err:=worldDir(root,id)
	if err!=nil{return "",err}
	base:=filepath.Join(p,"images")
	dir:=filepath.Join(base,"thumbnail")
	if _,err:=os.Lstat(dir);os.IsNotExist(err){dir=filepath.Join(base,"image")}
	img,_,err:=load(dir)
	if err!=nil{return "",err}
	b,err:=ico(img)
	if err!=nil{return "",err}
	cache:=filepath.Join(root,"data","cache","icons")
	if err:=safepath.EnsureDir(cache);err!=nil{return "",err}
	target:=filepath.Join(cache,id+".ico")
	f,err:=os.CreateTemp(cache,".icon-")
	if err!=nil{return "",err}
	defer os.Remove(f.Name())
	if _,err:=f.Write(b);err!=nil{f.Close();return "",err}
	if err:=f.Sync();err!=nil{f.Close();return "",err}
	if err:=f.Close();err!=nil{return "",err}
	if err:=safepath.Check(cache);err!=nil{return "",err}
	if info,err:=os.Lstat(target);err==nil{
		if !info.Mode().IsRegular(){return "",fmt.Errorf("invalid icon target")}
		if err:=safepath.Check(target);err!=nil{return "",err}
		return target,os.Rename(f.Name(),target)
	}else if !os.IsNotExist(err){return "",err}
	return target,safepath.PublishNew(f.Name(),target)
}

func Has(root,id,kind string)(bool,error){
	if kind!="thumbnail"&&kind!="image"{return false,fmt.Errorf("invalid image kind")}
	p,err:=worldDir(root,id)
	if err!=nil{return false,err}
	dir:=filepath.Join(p,"images",kind)
	if _,err:=os.Lstat(dir);os.IsNotExist(err){return false,nil}else if err!=nil{return false,err}
	_,_,err=load(dir)
	return err==nil,err
}
