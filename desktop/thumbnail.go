package main

import (
	"bytes"
	"image"
	"image/png"

	xdraw "golang.org/x/image/draw"
)

// thumbnailPNG 把图片缩小到最长边不超过 maxSize, 用于系统通知图标.
// 通知会保留图像数据, 传入原图会让进程长期占用数 MB 到数十 MB.
func thumbnailPNG(data []byte, maxSize int) []byte {
	if len(data) == 0 || maxSize <= 0 {
		return nil
	}
	src, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		return nil
	}
	bounds := src.Bounds()
	width, height := bounds.Dx(), bounds.Dy()
	if width <= 0 || height <= 0 {
		return nil
	}
	longest := max(width, height)
	scale := float64(maxSize) / float64(longest)
	if scale > 1 {
		scale = 1
	}
	target := image.Rect(0, 0, max(1, int(float64(width)*scale)), max(1, int(float64(height)*scale)))
	dst := image.NewNRGBA(target)
	xdraw.ApproxBiLinear.Scale(dst, dst.Bounds(), src, bounds, xdraw.Over, nil)
	var out bytes.Buffer
	if err := png.Encode(&out, dst); err != nil {
		return nil
	}
	return out.Bytes()
}
