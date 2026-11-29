package vrchatapi

import (
	"context"
	"io"
	"net/http"
	"strings"
	"testing"
)

type transportFunc func(*http.Request)(*http.Response,error)
func(f transportFunc)RoundTrip(r *http.Request)(*http.Response,error){return f(r)}

func TestProbe(t *testing.T){
	calls:=0
	status:=401
	transport:=transportFunc(func(r *http.Request)(*http.Response,error){
		calls++
		if r.URL.String()!=Endpoint||r.Method!="GET"||r.Header.Get("Authorization")!=""||r.Header.Get("Cookie")!=""||r.Header.Get("User-Agent")!=userAgent{t.Fatal("invalid request")}
		return &http.Response{StatusCode:status,Header:http.Header{"Set-Cookie":{"auth=synthetic"},"Location":{"https://example.invalid/"}},Body:io.NopCloser(strings.NewReader("synthetic secret"))},nil
	})
	ctx:=context.Background()
	r,err:=probe(ctx,false,transport)
	if err!=nil||r.Requests!=0||calls!=0||r.Authenticated||r.State!=AuthUnknown{t.Fatal(r,err)}
	r,err=probe(ctx,true,transport)
	if err!=nil||r.Requests!=1||calls!=1||r.HTTPStatus!=401||!r.AuthenticationRequired||r.Authenticated||r.State!=AuthRequired{t.Fatal(r,err)}
	for _,v:=range []int{200,302,403,429,503}{
		status=v
		r,err=probe(ctx,true,transport)
		if err==nil||r.HTTPStatus!=v||r.Authenticated||r.AuthenticationRequired||r.Requests!=1{t.Fatal(r,err)}
	}
	if calls!=6{t.Fatal("unexpected retry or redirect",calls)}
}
