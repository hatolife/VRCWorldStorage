package main

import "testing"

func TestOfficialReadAllowed(t *testing.T){
	for _,tc:=range []struct{live,thumbnailFailed,probeVerified,want bool}{
		{false,false,false,false},
		{false,false,true,false},
		{true,true,false,false},
		{true,true,true,false},
		{true,false,false,false},
		{true,false,true,true},
	}{
		s:=suite{fetchImages:tc.live,thumbnailFailed:tc.thumbnailFailed,probeVerified:tc.probeVerified}
		if s.officialReadAllowed()!=tc.want{t.Fatalf("unexpected permission: %+v",tc)}
	}
}
