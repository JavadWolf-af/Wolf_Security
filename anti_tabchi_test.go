package main

import "testing"

func TestAntiTabchiScore(t *testing.T) {
	tests := []struct {
		name string
		body string
		advertiser bool
		wantDetected bool
	}{
		{name:"invite link", body:"برای عضویت وارد گروه شوید https://t.me/+AbCdEf", wantDetected:true},
		{name:"promotional link", body:"تخفیف ویژه، از لینک خرید کنید https://example.com", advertiser:true, wantDetected:true},
		{name:"ordinary single link without advertiser lock", body:"اطلاعات بیشتر https://example.com", wantDetected:false},
		{name:"ordinary single link with advertiser lock", body:"اطلاعات بیشتر https://example.com", advertiser:true, wantDetected:false},
		{name:"plain message", body:"سلام دوستان روز بخیر", advertiser:true, wantDetected:false},
	}
	for _, tt := range tests {
		t.Run(tt.name,func(t *testing.T) {
			score,_:=antiTabchiScore(tt.body,tt.advertiser)
			if got:=score>=4; got!=tt.wantDetected {
				t.Fatalf("score=%d detected=%v, want %v",score,got,tt.wantDetected)
			}
		})
	}
}
