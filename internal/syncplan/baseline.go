package syncplan

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"reflect"

	"github.com/hatolife/VRCWorldStorage/internal/remote"
	"github.com/hatolife/VRCWorldStorage/internal/safepath"
)

type Baseline struct{
	SchemaVersion int
	Remote remote.State
}

func readBaseline(path string)(Baseline,[]byte,error){
	var b Baseline
	if err:=safepath.Check(path);err!=nil{return b,nil,err}
	info,err:=os.Lstat(path)
	if err!=nil{return b,nil,err}
	if !info.Mode().IsRegular()||info.Size()>32<<20{return b,nil,fmt.Errorf("invalid baseline file")}
	f,err:=os.Open(path)
	if err!=nil{return b,nil,err}
	defer f.Close()
	data,err:=io.ReadAll(io.LimitReader(f,(32<<20)+1))
	if err!=nil{return b,nil,err}
	if len(data)>32<<20{return b,nil,fmt.Errorf("baseline too large")}
	d:=json.NewDecoder(bytes.NewReader(data))
	d.DisallowUnknownFields()
	if err:=d.Decode(&b);err!=nil{return b,nil,err}
	if d.Decode(new(any))!=io.EOF||b.SchemaVersion!=1{return b,nil,fmt.Errorf("invalid baseline format")}
	if err:=remote.Validate(b.Remote);err!=nil{return b,nil,err}
	b.Remote=remote.Normalize(b.Remote)
	return b,data,nil
}

func LoadBaseline(path string)(remote.State,error){
	b,_,err:=readBaseline(path)
	return b.Remote,err
}

// SaveVerifiedBaseline は完全な再取得が期待状態と一致した時だけ基準を更新する。
func SaveVerifiedBaseline(ctx context.Context,c remote.Client,path string,expected remote.State)error{
	if err:=remote.Validate(expected);err!=nil{return err}
	if err:=safepath.EnsureDir(filepath.Dir(path));err!=nil{return err}
	lock:=path+".lock"
	l,err:=os.OpenFile(lock,os.O_CREATE|os.O_EXCL|os.O_WRONLY,0600)
	if err!=nil{return err}
	defer os.Remove(lock)
	if err:=l.Close();err!=nil{return err}
	b,old,err:=readBaseline(path)
	if err!=nil&&!os.IsNotExist(err){return err}
	expected=remote.Normalize(expected)
	if old!=nil&&(b.Remote.Account!=expected.Account||!reflect.DeepEqual(b.Remote.Groups,expected.Groups)){return fmt.Errorf("baseline account or group mismatch")}
	s,err:=c.Read(ctx)
	if err!=nil{return err}
	if err:=remote.Validate(s);err!=nil{return err}
	if !reflect.DeepEqual(remote.Normalize(s),expected){return fmt.Errorf("baseline verification mismatch")}
	data,err:=json.MarshalIndent(Baseline{1,expected},"","\t")
	if err!=nil{return err}
	tmp,err:=os.CreateTemp(filepath.Dir(path),".baseline-")
	if err!=nil{return err}
	defer os.Remove(tmp.Name())
	if _,err:=tmp.Write(append(data,'\n'));err!=nil{tmp.Close();return err}
	if err:=tmp.Sync();err!=nil{tmp.Close();return err}
	if err:=tmp.Close();err!=nil{return err}
	if err:=ctx.Err();err!=nil{return err}
	if err:=safepath.Check(filepath.Dir(path));err!=nil{return err}
	if old==nil{return safepath.PublishNew(tmp.Name(),path)}
	_,current,err:=readBaseline(path)
	if err!=nil{return err}
	if !bytes.Equal(old,current){return fmt.Errorf("baseline changed")}
	return os.Rename(tmp.Name(),path)
}


// InitializeCapturedBaseline は二重取得・照合済みの初回原本専用。既存基準を更新しない。
func InitializeCapturedBaseline(path string,state remote.State)error{
	if err:=remote.Validate(state);err!=nil{return err}
	if err:=safepath.EnsureDir(filepath.Dir(path));err!=nil{return err}
	lock:=path+".lock"
	l,err:=os.OpenFile(lock,os.O_CREATE|os.O_EXCL|os.O_WRONLY,0600)
	if err!=nil{return err}
	defer os.Remove(lock)
	if err:=l.Close();err!=nil{return err}
	b,err:=json.MarshalIndent(Baseline{1,remote.Normalize(state)},"","\t")
	if err!=nil{return err}
	f,err:=os.CreateTemp(filepath.Dir(path),".baseline-")
	if err!=nil{return err}
	defer os.Remove(f.Name())
	if _,err:=f.Write(append(b,'\n'));err!=nil{f.Close();return err}
	if err:=f.Sync();err!=nil{f.Close();return err}
	if err:=f.Close();err!=nil{return err}
	if err:=safepath.Check(filepath.Dir(path));err!=nil{return err}
	return safepath.PublishNew(f.Name(),path)
}
