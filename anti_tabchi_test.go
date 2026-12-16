package main

import "testing"

func TestAntiTabchiScore(t *testing.T) {
	tests := []struct {
		name string
		text string
		advertiser bool
		want int
	}{
		{name:"ordinary message",text:"سلام دوستان، روز بخیر",want:0},
		{name:"invite link",text:"https://t.me/+abcdef",want:4},
		{name:"advertising link",text:"برای خرید با تخفیف ویژه وارد کانال ما شوید https://example.com",advertiser:true,want:5},
		{name:"two links",text:"https://example.com https://example.org",want:2},
	}
	for _, tt := range tests {
		t.Run(tt.name,func(t *testing.T){
			got,_:=antiTabchiScore(tt.text,tt.advertiser)
			if got!=tt.want { t.Fatalf("antiTabchiScore()=%d, want %d",got,tt.want) }
		})
	}
}
