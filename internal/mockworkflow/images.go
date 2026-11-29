package mockworkflow

import (
	"context"
	"errors"
	"fmt"

	"github.com/hatolife/VRCWorldStorage/internal/remote"
	"github.com/hatolife/VRCWorldStorage/internal/worldimage"
)

type ImageResult struct{Saved,Skipped,Unavailable int}

// FetchImages は保存済み正常画像を検証してスキップする。失敗時は確定分を残す。
func FetchImages(ctx context.Context,c *remote.HTTP,root string,s remote.State,report func(string))(ImageResult,error){
	var r ImageResult
	if err:=remote.Validate(s);err!=nil{return r,err}
	if report==nil{report=func(string){}}
	for _,f:=range remote.Normalize(s).Favorites{
		for _,kind:=range []string{"thumbnail","image"}{
			if err:=ctx.Err();err!=nil{return r,err}
			has,err:=worldimage.Has(root,f.World,kind)
			if err!=nil{return r,err}
			if has{r.Skipped++;report("image already verified "+f.World+" "+kind);continue}
			b,err:=c.Image(ctx,f.World,kind)
			var status remote.StatusError
			if errors.As(err,&status)&&(status.Code==403||status.Code==404){r.Unavailable++;continue}
			if err!=nil{return r,err}
			if _,err:=worldimage.SaveBytes(ctx,root,f.World,kind,"mock",b);err!=nil{return r,fmt.Errorf("save image %s: %w",f.World,err)}
			r.Saved++
			report("image saved "+f.World+" "+kind)
		}
	}
	return r,nil
}
