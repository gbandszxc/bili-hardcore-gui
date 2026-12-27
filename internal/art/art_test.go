package art

import (
	"image"
	"testing"
)

func TestArtwork(t *testing.T) {
	for _, name := range []string{"logo", "动画/漫画", "知识", "影视", "音乐", "鬼畜", "文史", "游戏", "体育"} {
		pic := Icon(name)
		if pic.Bounds() != image.Rect(0, 0, 128, 128) || (name != "logo" && pic == Icon("logo")) {
			t.Errorf("missing or invalid icon %q", name)
		}
	}
	if Banner().Bounds() != image.Rect(0, 0, 720, 380) {
		t.Error("unexpected banner size")
	}
}
