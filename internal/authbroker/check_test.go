package authbroker

import (
	"context"
	"testing"
)
func TestBrokerProtocol(t *testing.T){
	if err:=Check(context.Background());err!=nil{t.Fatal(err)}
}
