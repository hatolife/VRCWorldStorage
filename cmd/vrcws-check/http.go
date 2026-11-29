package main

import (
	"bufio"
	"context"
	"fmt"
	"html"
	"io"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/hatolife/VRCWorldStorage/internal/config"
)

type uiSession struct {
	base, origin, token string
	client *http.Client
}

func (u uiSession) request(method,action,origin string,form url.Values)(int,string,http.Header,error){
	var body io.Reader
	if form!=nil{body=strings.NewReader(form.Encode())}
	req,err:=http.NewRequest(method,u.base+action,body)
	if err!=nil{return 0,"",nil,fmt.Errorf("invalid local UI request")}
	if form!=nil{req.Header.Set("Content-Type","application/x-www-form-urlencoded")}
	if origin!=""{req.Header.Set("Origin",origin)}
	resp,err:=u.client.Do(req)
	if err!=nil{return 0,"",nil,fmt.Errorf("local UI HTTP request failed")}
	defer resp.Body.Close()
	data,err:=io.ReadAll(io.LimitReader(resp.Body,1<<20))
	return resp.StatusCode,string(data),resp.Header,err
}

func (s *suite) withUI(label,root string,check func(uiSession)error) (result error) {
	ctx,cancel:=context.WithTimeout(context.Background(),45*time.Second)
	defer cancel()
	log,err:=os.Create(filepath.Join(s.dir,label+".stderr.txt"))
	if err!=nil{return err}
	defer log.Close()
	// 直接起動し、タイムアウト時にも待受プロセスが残らないようにする。
	cmd:=exec.CommandContext(ctx,s.tool("config"),"--root",root,"--log-level","debug","--file-log-level","trace","--file-log=true","ui")
	cmd.Env=s.env
	cmd.Stderr=log
	stdout,err:=cmd.StdoutPipe()
	if err!=nil{return err}
	if err:=cmd.Start();err!=nil{return err}
	waited:=false
	var waitErr error
	defer func(){
		if !waited{cancel();waitErr=cmd.Wait()}
		code:=0
		if waitErr!=nil{code=1;if cmd.ProcessState!=nil&&cmd.ProcessState.ExitCode()>=0{code=cmd.ProcessState.ExitCode()}}
		if err:=os.WriteFile(filepath.Join(s.dir,label+".exit.txt"),[]byte(fmt.Sprintf("ERRORLEVEL=%d\n",code)),0600);err!=nil&&result==nil{result=err}
	}()
	type line struct{value string;err error}
	lines:=make(chan line,1)
	go func(){
		r:=bufio.NewReader(stdout)
		v,e:=r.ReadString('\n')
		lines<-line{strings.TrimSpace(v),e}
		_,_=io.Copy(io.Discard,r)
	}()
	var address string
	select{case l:=<-lines:if l.err!=nil{return fmt.Errorf("UI did not print startup URL")};address=l.value;case <-ctx.Done():return fmt.Errorf("UI startup timeout")}
	u,err:=url.Parse(address)
	if err!=nil||u.Scheme!="http"||u.Hostname()!="127.0.0.1"||u.Port()==""||u.User!=nil||u.RawQuery!=""||u.Fragment!=""{return fmt.Errorf("unexpected UI address")}
	token:=strings.Trim(u.Path,"/")
	if len(token)!=64||u.Path!="/"+token+"/"{return fmt.Errorf("invalid UI session")}
	client:=&http.Client{Timeout:10*time.Second,Transport:&http.Transport{Proxy:nil},CheckRedirect:func(*http.Request,[]*http.Request)error{return http.ErrUseLastResponse}}
	defer client.CloseIdleConnections()
	session:=uiSession{address,"http://"+u.Host,token,client}
	if err:=check(session);err!=nil{return err}
	code,_,_,err:=session.request("POST","stop",session.origin,url.Values{"token":{session.token}})
	if err!=nil||code!=200{return fmt.Errorf("UI stop failed: HTTP %d",code)}
	waitErr=cmd.Wait()
	waited=true
	if waitErr!=nil{return fmt.Errorf("UI process failed to stop normally")}
	return nil
}

// HTTP で保存・再起動・リセット・終了を確認する。実ブラウザーの挙動は CI で別途検証する。
func (s *suite) checkUI()(string,error){
	root:=filepath.Join(s.dir,"ui")
	if err:=os.Mkdir(root,0700);err!=nil{return "",err}
	path:=filepath.Join(root,"custom.sqlite3")
	checkPage:=func(u uiSession,want config.Config) error{
		status,body,headers,err:=u.request("GET","","",nil)
		if err!=nil||status!=200{return fmt.Errorf("UI GET failed: HTTP %d",status)}
		if headers.Get("Referrer-Policy")!="same-origin"{return fmt.Errorf("UI referrer policy mismatch")}
		for _,p:=range []string{want.Import.VRCXPath,want.Import.VRCX0Path}{
			if !strings.Contains(body,"value=\""+html.EscapeString(p)+"\""){return fmt.Errorf("UI database field mismatch")}
		}
		return nil
	}
	err:=s.withUI("03-save",root,func(u uiSession)error{
		if err:=checkPage(u,config.Default());err!=nil{return err}
		cfg,err:=config.Load(root)
		if err!=nil{return err}
		form:=url.Values{"token":{u.token},"revision":{cfg.Revision},"consoleLevel":{"debug"},"fileLevel":{"trace"},"fileEnabled":{"true"},"vrcxPath":{path},"vrcx0Path":{cfg.Config.Import.VRCX0Path}}
		for _,origin:=range []string{"","null","http://example.invalid"}{
			code,_,_,err:=u.request("POST","save",origin,form)
			if err!=nil||code!=403{return fmt.Errorf("invalid origin was not rejected")}
		}
		bad:=form.Get("token");form.Set("token","invalid")
		code,_,_,err:=u.request("POST","save",u.origin,form)
		if err!=nil||code!=403{return fmt.Errorf("invalid CSRF token was not rejected")}
		form.Set("token",bad)
		cfg2,err:=config.Load(root)
		if err!=nil||cfg2.Revision!=cfg.Revision{return fmt.Errorf("rejected request modified config")}
		code,_,_,err=u.request("POST","save",u.origin,form)
		if err!=nil||code!=303{return fmt.Errorf("UI save failed: HTTP %d",code)}
		cfg,err=config.Load(root)
		if err!=nil||cfg.Config.Log.ConsoleLevel!="debug"||cfg.Config.Import.VRCXPath!=path{return fmt.Errorf("UI save did not persist")}
		return checkPage(u,cfg.Config)
	})
	if err!=nil{return "",err}
	err=s.withUI("03-reset",root,func(u uiSession)error{
		cfg,err:=config.Load(root)
		if err!=nil||cfg.Config.Log.ConsoleLevel!="debug"||cfg.Config.Import.VRCXPath!=path{return fmt.Errorf("UI restart did not preserve config")}
		if err:=checkPage(u,cfg.Config);err!=nil{return err}
		code,_,_,err:=u.request("POST","reset",u.origin,url.Values{"token":{u.token},"revision":{cfg.Revision}})
		if err!=nil||code!=303{return fmt.Errorf("UI reset failed: HTTP %d",code)}
		cfg,err=config.Load(root)
		if err!=nil||cfg.Config!=config.Default(){return fmt.Errorf("UI defaults not restored")}
		return checkPage(u,cfg.Config)
	})
	if err!=nil{return "",err}
	return "GET, Origin/CSRF rejection, save, restart, reset, stop verified; browser interaction not tested locally",nil
}
