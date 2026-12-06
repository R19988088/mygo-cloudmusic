package app

import (
	"bytes"
	_ "embed"
	"image/png"

	"github.com/egoist/mygo/ui"
)

// cvipBadge is the client's black CVIP pill, cut from its own badge and kept
// as a bitmap so the C's red dot and the letter shapes stay sharp at 14 px.
//
//go:embed assets/cvip_badge.png
var cvipBadgePNG []byte

var cvipBadge = func() *ui.Bitmap {
	img, err := png.Decode(bytes.NewReader(cvipBadgePNG))
	if err != nil {
		panic("app: " + err.Error())
	}
	return ui.NewBitmap(img)
}()
