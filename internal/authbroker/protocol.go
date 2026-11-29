package authbroker

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"io"
)

// この通信契約だけは配布ビルド間で維持する。非互換変更では版番号を変更する。
const Protocol = 1
const maxFrame = 32 << 20

type Request struct {
	Version int
	Operation string
	Build string
	Account string
	Write bool
	ID string
	Group string
}

type Response struct {
	Version int
	Build string
	PID int
	Capabilities []string
	State string
	Cancelled bool
	Reused bool
	Error string
	HTTPStatus int
	Data json.RawMessage
}

func readFrame(r io.Reader,out any)error{
	var n uint32
	if err:=binary.Read(r,binary.BigEndian,&n);err!=nil{return err}
	if n==0||n>maxFrame{return fmt.Errorf("認証通信のサイズが不正です。")}
	b:=make([]byte,n)
	if _,err:=io.ReadFull(r,b);err!=nil{return err}
	d:=json.NewDecoder(bytes.NewReader(b))
	d.DisallowUnknownFields()
	if err:=d.Decode(out);err!=nil{return fmt.Errorf("認証通信の形式が不正です。")}
	if d.Decode(new(any))!=io.EOF{return fmt.Errorf("認証通信に余分なデータがあります。")}
	return nil
}

func writeFrame(w io.Writer,v any)error{
	b,err:=json.Marshal(v)
	if err!=nil{return err}
	if len(b)>maxFrame{return fmt.Errorf("認証通信のサイズ上限を超えました。")}
	var header [4]byte
	binary.BigEndian.PutUint32(header[:],uint32(len(b)))
	if _,err:=io.Copy(w,bytes.NewReader(header[:]));err!=nil{return err}
	_,err=io.Copy(w,bytes.NewReader(b))
	return err
}
