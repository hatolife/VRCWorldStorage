package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"time"

	"github.com/hatolife/VRCWorldStorage/internal/app"
	"github.com/hatolife/VRCWorldStorage/internal/diagnostic"
	"github.com/hatolife/VRCWorldStorage/internal/vrchatapi"
)

func main(){os.Exit(run())}

func run()(code int){
	exe,err:=os.Executable()
	if err!=nil{fmt.Fprintln(os.Stderr,err);return 1}
	c,args,err:=app.Parse(os.Args[1:],exe)
	if err!=nil{fmt.Fprintln(os.Stderr,err);return 2}
	flags:=flag.NewFlagSet("api-probe",flag.ContinueOnError)
	apply:=flags.Bool("apply",false,"send one unauthenticated request to VRChat")
	if err:=flags.Parse(args);err!=nil||flags.NArg()!=0{return 2}
	l,err:=c.Logger("vrcws-api-probe",os.Stderr)
	if err!=nil{fmt.Fprintln(os.Stderr,"WARN:",err)}
	if l==nil{return 1}
	start:=time.Now()
	defer func(){l.Log(diagnostic.Info,"exit=%d elapsed=%s",code,time.Since(start));if err:=l.Close();err!=nil{fmt.Fprintln(os.Stderr,err)}}()
	ctx,stop:=signal.NotifyContext(context.Background(),os.Interrupt)
	defer stop()
	l.Log(diagnostic.Info,"unauthenticated API probe endpoint=%s apply=%t",vrchatapi.Endpoint,*apply)
	r,err:=vrchatapi.Probe(ctx,*apply)
	if err!=nil{r.Stopped=err.Error();l.Log(diagnostic.Error,"%v",err)}
	l.Log(diagnostic.Info,"requests=%d status=%d authentication_required=%t authenticated=false",r.Requests,r.HTTPStatus,r.AuthenticationRequired)
	if err:=json.NewEncoder(os.Stdout).Encode(r);err!=nil{return 1}
	if r.Stopped!=""{return 1}
	return 0
}
