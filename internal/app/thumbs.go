package app

import (
	"bytes"
	"image"
	"os"
	"path/filepath"
	"strings"

	xdraw "golang.org/x/image/draw"

	"github.com/egoist/mygo/ui"
	"github.com/pingfury108/liaoqing/internal/index"
	"github.com/pingfury108/liaoqing/internal/wx"
)

// thumbSignal 惰性加载图片缩略图（仅图片类型，最大边 160px）。
func (a *App) thumbSignal(f index.File) *ui.Signal[*ui.Bitmap] {
	key := filepath.Clean(a.Root.AccountDir) + "\x00" + f.ID
	if sig, ok := a.thumbs[key]; ok {
		return sig
	}
	sig := ui.NewSignal[*ui.Bitmap](nil)
	a.thumbs[key] = sig
	if f.Category != wx.CatImage || f.Flags&wx.FlagThumbnail != 0 {
		return sig
	}
	root := a.Root
	if root.Is4x() && strings.HasSuffix(strings.ToLower(f.Name), ".dat") {
		return sig // 4.x .dat 为加密图片，未取钥模式不解码
	}
	c := a.ctx
	go func() {
		path, err := root.FilePath(f.Session, f.Rel)
		if err != nil {
			return
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return
		}
		img, _, err := image.Decode(bytes.NewReader(data))
		if err != nil || img == nil {
			return
		}
		b := img.Bounds()
		w, h := b.Dx(), b.Dy()
		if w <= 0 || h <= 0 {
			return
		}
		const maxSide = 160.0
		scale := 1.0
		if w > int(maxSide) || h > int(maxSide) {
			if w >= h {
				scale = maxSide / float64(w)
			} else {
				scale = maxSide / float64(h)
			}
		}
		nw := int(float64(w) * scale)
		nh := int(float64(h) * scale)
		if nw < 1 {
			nw = 1
		}
		if nh < 1 {
			nh = 1
		}
		dst := image.NewRGBA(image.Rect(0, 0, nw, nh))
		xdraw.CatmullRom.Scale(dst, dst.Bounds(), img, b, xdraw.Src, nil)
		if c == nil {
			return
		}
		c.Post(func() {
			if bmp := ui.NewBitmap(dst); bmp != nil {
				sig.Set(bmp)
			}
		})
	}()
	return sig
}
