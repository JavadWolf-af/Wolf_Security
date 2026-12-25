package entertainment

import "testing"

func TestVideoStickerSizeLimit(t *testing.T) {
	if MaxVideoStickerBytes != 256*1024 {
		t.Fatalf("video sticker size limit = %d, want %d", MaxVideoStickerBytes, 256*1024)
	}
	if MaxStaticStickerBytes != 512*1024 {
		t.Fatalf("static sticker size limit = %d, want %d", MaxStaticStickerBytes, 512*1024)
	}
}
