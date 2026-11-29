package officialsync

import (
	"context"
	"testing"
)

func TestSyncCheck(t *testing.T){
	for _,recoverOriginal:=range []bool{false,true}{
		if err:=Check(context.Background(),t.TempDir(),recoverOriginal);err!=nil{t.Fatal(recoverOriginal,err)}
	}
}
