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
	if !(len(args)==1&&(args[0]=="scan"||args[0]=="diff"||args[0]=="checkpoint"||args[0]=="unassigned")||len(args)==2&&args[0]=="checkpoint"&&args[1]=="--allow-large"||(len(args)==1||len(args)==2&&args[1]=="--apply")&&args[0]=="repair-icons"||len(args)==4&&args[0]=="add"||len(args)==2&&args[0]=="import-plan"||(len(args)==3||len(args)==4&&args[3]=="--allow-large")&&args[0]=="import-apply"||(len(args)==2||len(args)==3&&args[2]=="--apply")&&args[0]=="restore"){
		fmt.Fprintln(os.Stderr,"Usage: vrcws-favorites scan | unassigned | repair-icons [--apply] | diff | checkpoint [--allow-large] | add LOCAL_CATEGORY WORLD_ID TITLE | restore current|previous|daily [--apply] | import-plan SNAPSHOT | import-apply SNAPSHOT DIGEST [--allow-large]")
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
	}else if args[0]=="unassigned"{
		result,err=favorites.Unassigned(c.Root)
	}else if args[0]=="repair-icons"{
		result,err=favorites.RepairIcons(c.Root,len(args)==2)
	}else if args[0]=="add"{
		result,err=favorites.Add(c.Root,args[1],args[2],args[3])
	}else if args[0]=="diff"{
		result,err=favorites.Inspect(c.Root)
	}else if args[0]=="checkpoint"{
		result,err=favorites.Checkpoint(c.Root,time.Now(),len(args)==2)
	}else if args[0]=="import-plan"{
		result,err=favorites.PlanImport(c.Root,args[1])
	}else if args[0]=="import-apply"{
		result,err=favorites.ApplyImport(c.Root,args[1],args[2],len(args)==4)
	}else{
		result,err=favorites.Restore(c.Root,args[1],len(args)==3)
	}
	if err!=nil{l.Log(diagnostic.Error,"favorites operation failed: %v",err);if result!=nil{_ = json.NewEncoder(os.Stdout).Encode(result)};return 1}
	if err:=json.NewEncoder(os.Stdout).Encode(result);err!=nil{return 1}
	return 0
}
