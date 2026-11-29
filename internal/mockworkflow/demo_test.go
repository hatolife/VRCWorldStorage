package mockworkflow

import (
	"context"
	"testing"
)

func TestDemo(t *testing.T){
	r,err:=Run(context.Background(),t.TempDir(),func(s string){t.Log(s)})
	if err!=nil||r.Worlds!=2||r.Operations!=4||!r.Verified||!r.Recovered{t.Fatalf("%+v: %v",r,err)}
}
