package main

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/signal"
	"time"

	"github.com/hatolife/VRCWorldStorage/internal/app"
	"github.com/hatolife/VRCWorldStorage/internal/diagnostic"
	"github.com/hatolife/VRCWorldStorage/internal/worldimage"
)

func main(){os.Exit(run())}

func run()(code int){
	exe,err:=os.Executable()
	if err!=nil{fmt.Fprintln(os.Stderr,err);return 1}
	c,args,err:=app.Parse(os.Args[1:],exe)
	if err!=nil{fmt.Fprintln(os.Stderr,err);return 2}
	if !(len(args)==4&&args[0]=="save"||len(args)==2&&args[0]=="icon"){
		fmt.Fprintln(os.Stderr,"Usage: vrcws-image save WORLD_ID thumbnail|image FILE | icon WORLD_ID")
		return 2
	}
	l,err:=c.Logger("vrcws-image",os.Stderr)
	if err!=nil{fmt.Fprintln(os.Stderr,"WARN:",err)}
	if l==nil{return 1}
	start:=time.Now()
	defer func(){l.Log(diagnostic.Info,"exit=%d elapsed=%s",code,time.Since(start));if err:=l.Close();err!=nil{fmt.Fprintln(os.Stderr,err)}}()
	l.Log(diagnostic.Info,"image operation=%s",args[0])
	ctx,stop:=signal.NotifyContext(context.Background(),os.Interrupt)
	defer stop()
	var result any
	if args[0]=="save"{
		l.Log(diagnostic.Debug,"validating local image kind=%q",args[2])
		result,err=worldimage.Save(ctx,c.Root,args[1],args[2],args[3])
	}else{
		result,err=worldimage.Generate(c.Root,args[1])
	}
	if err!=nil{l.Log(diagnostic.Error,"image operation failed: %v",err);return 1}
	l.Log(diagnostic.Info,"image operation completed")
	if err:=json.NewEncoder(os.Stdout).Encode(result);err!=nil{return 1}
	return 0
}
