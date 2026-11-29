package main

import (
	"encoding/json"
	"fmt"
	"os"
	"time"

	"github.com/hatolife/VRCWorldStorage/internal/app"
	"github.com/hatolife/VRCWorldStorage/internal/diagnostic"
	"github.com/hatolife/VRCWorldStorage/internal/favorites"
)

func main(){os.Exit(run())}

func run()(code int){
	exe,err:=os.Executable()
	if err!=nil{fmt.Fprintln(os.Stderr,err);return 1}
	c,args,err:=app.Parse(os.Args[1:],exe)
	if err!=nil{fmt.Fprintln(os.Stderr,err);return 2}
	if !(len(args)==1&&args[0]=="scan"||len(args)==4&&args[0]=="add"){
		fmt.Fprintln(os.Stderr,"Usage: vrcws-favorites scan | add LOCAL_CATEGORY WORLD_ID TITLE")
		return 2
	}
	l,err:=c.Logger("vrcws-favorites",os.Stderr)
	if err!=nil{fmt.Fprintln(os.Stderr,"WARN:",err)}
	if l==nil{return 1}
	start:=time.Now()
	defer func(){l.Log(diagnostic.Info,"exit=%d elapsed=%s",code,time.Since(start));if err:=l.Close();err!=nil{fmt.Fprintln(os.Stderr,err)}}()
	l.Log(diagnostic.Info,"favorites operation=%s",args[0])
	var result any
	if args[0]=="scan"{
		var state favorites.State
		state,err=favorites.Scan(c.Root)
		result=state
		l.Log(diagnostic.Debug,"directories=%d entries=%d mapped_groups=%d",len(state.Directories),len(state.Entries),len(state.Groups))
	}else{
		result,err=favorites.Add(c.Root,args[1],args[2],args[3])
	}
	if err!=nil{l.Log(diagnostic.Error,"favorites operation failed: %v",err);return 1}
	if err:=json.NewEncoder(os.Stdout).Encode(result);err!=nil{return 1}
	return 0
}
