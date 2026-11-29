package vrcx

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"

	"github.com/hatolife/VRCWorldStorage/internal/raw"
)

// VRCX の現行原本だけを変換対象とする。
func Decode(m raw.Manifest,p map[string][]byte)(Export,error){
	var e Export
	b,ok:=p["favorites.json"]
	if (m.Source!="vrcx"&&m.Source!="vrcx0")||!m.Complete||!ok||len(p)!=1 { return e,fmt.Errorf("unsupported VRCX snapshot") }
	d:=json.NewDecoder(bytes.NewReader(b))
	d.DisallowUnknownFields()
	if err:=d.Decode(&e);err!=nil { return e,fmt.Errorf("invalid VRCX data") }
	if err:=d.Decode(new(any));err!=io.EOF { return e,fmt.Errorf("trailing data") }
	if (m.Source=="vrcx"&&e.Source!="VRCX")||(m.Source=="vrcx0"&&e.Source!="VRCX-0"){return e,fmt.Errorf("source mismatch")}
	return e,Validate(e)
}

func Accept(m raw.Manifest,p map[string][]byte)error{
	_,err:=Decode(m,p)
	return err
}
