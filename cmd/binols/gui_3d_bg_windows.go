//go:build windows

// Embedded dark automotive workshop background for the 3D ECU Map Surface view.
// Pure Go standard library (embed + image/jpeg, zero external dependencies).
// Pre-scales with bilinear cover-fit, dims highlights, tints toward the active
// theme background, and caches the BGRA buffer per (w, h, theme.Bg) for 60+ FPS.
//
// Co-Developer: pucho
// License: PolyForm-Noncommercial-1.0.0 (see LICENSE in repository root)
package main

import (
	"bytes"
	_ "embed"
	"image"
	_ "image/jpeg"
	"math"
	"sync"
)

//go:embed assets/taller_bg.jpg
var workshopBgJPEG []byte

var (
	workshopImgOnce sync.Once
	workshopImgW    int
	workshopImgH    int
	workshopImgRGB  []uint8 // R,G,B packed

	workshopCacheMu sync.Mutex
	workshopCacheW  int
	workshopCacheH  int
	workshopCacheBg rgbColor
	workshopCacheFB []uint32
)

func loadWorkshopImage() {
	workshopImgOnce.Do(func() {
		if len(workshopBgJPEG) == 0 {
			return
		}
		img, _, err := image.Decode(bytes.NewReader(workshopBgJPEG))
		if err != nil {
			return
		}
		b := img.Bounds()
		w, h := b.Dx(), b.Dy()
		if w <= 0 || h <= 0 {
			return
		}
		buf := make([]uint8, w*h*3)
		idx := 0
		for y := b.Min.Y; y < b.Max.Y; y++ {
			for x := b.Min.X; x < b.Max.X; x++ {
				r, g, bl, _ := img.At(x, y).RGBA()
				buf[idx] = uint8(r >> 8)
				buf[idx+1] = uint8(g >> 8)
				buf[idx+2] = uint8(bl >> 8)
				idx += 3
			}
		}
		workshopImgW = w
		workshopImgH = h
		workshopImgRGB = buf
	})
}

// getWorkshopBg3D returns a cached w*h BGRA framebuffer containing the darkened,
// theme-blended workshop background ready to copy directly into engine3D.fb.
func getWorkshopBg3D(w, h int, bg rgbColor) []uint32 {
	if w < 1 || h < 1 {
		return nil
	}
	loadWorkshopImage()
	if workshopImgW <= 0 || workshopImgH <= 0 || len(workshopImgRGB) == 0 {
		return nil
	}

	workshopCacheMu.Lock()
	defer workshopCacheMu.Unlock()

	if workshopCacheW == w && workshopCacheH == h && workshopCacheBg == bg && len(workshopCacheFB) == w*h {
		return workshopCacheFB
	}

	out := make([]uint32, w*h)

	// Cover-fit scaling (preserves aspect ratio without distortion)
	srcAspect := float64(workshopImgW) / float64(workshopImgH)
	dstAspect := float64(w) / float64(h)
	var scaleX, scaleY, offX, offY float64
	if dstAspect > srcAspect {
		// Fit width, crop top/bottom slightly (bias slightly toward floor/workbench)
		scaleX = float64(workshopImgW-1) / float64(maxInt(1, w-1))
		scaleY = scaleX
		visH := float64(h) * scaleY
		offY = (float64(workshopImgH) - visH) * 0.56
	} else {
		// Fit height, crop left/right centered
		scaleY = float64(workshopImgH-1) / float64(maxInt(1, h-1))
		scaleX = scaleY
		visW := float64(w) * scaleX
		offX = (float64(workshopImgW) - visW) * 0.50
	}

	bgR, bgG, bgB := float64(bg.r), float64(bg.g), float64(bg.b)
	invW := 1.0 / float64(maxInt(1, w-1))
	invH := 1.0 / float64(maxInt(1, h-1))

	for y := 0; y < h; y++ {
		sy := offY + float64(y)*scaleY
		if sy < 0 {
			sy = 0
		} else if sy > float64(workshopImgH-1) {
			sy = float64(workshopImgH - 1)
		}
		y0 := int(sy)
		y1 := y0 + 1
		if y1 >= workshopImgH {
			y1 = workshopImgH - 1
		}
		fy := sy - float64(y0)
		ny := float64(y)*invH*2.0 - 1.0 // -1..1

		rowOut := y * w
		row0 := y0 * workshopImgW * 3
		row1 := y1 * workshopImgW * 3

		for x := 0; x < w; x++ {
			sx := offX + float64(x)*scaleX
			if sx < 0 {
				sx = 0
			} else if sx > float64(workshopImgW-1) {
				sx = float64(workshopImgW - 1)
			}
			x0 := int(sx)
			x1 := x0 + 1
			if x1 >= workshopImgW {
				x1 = workshopImgW - 1
			}
			fx := sx - float64(x0)

			i00 := row0 + x0*3
			i10 := row0 + x1*3
			i01 := row1 + x0*3
			i11 := row1 + x1*3

			w00 := (1 - fx) * (1 - fy)
			w10 := fx * (1 - fy)
			w01 := (1 - fx) * fy
			w11 := fx * fy

			sr := float64(workshopImgRGB[i00])*w00 + float64(workshopImgRGB[i10])*w10 + float64(workshopImgRGB[i01])*w01 + float64(workshopImgRGB[i11])*w11
			sg := float64(workshopImgRGB[i00+1])*w00 + float64(workshopImgRGB[i10+1])*w10 + float64(workshopImgRGB[i01+1])*w01 + float64(workshopImgRGB[i11+1])*w11
			sb := float64(workshopImgRGB[i00+2])*w00 + float64(workshopImgRGB[i10+2])*w10 + float64(workshopImgRGB[i01+2])*w01 + float64(workshopImgRGB[i11+2])*w11

			// Compresión suave de luces altas (focos LED del taller) para no competir con la gráfica 3D
			lum := (0.299*sr + 0.587*sg + 0.114*sb) / 255.0
			highlightDamp := 1.0 - 0.38*lum*lum
			sr *= highlightDamp
			sg *= highlightDamp
			sb *= highlightDamp

			// Viñeta radial suave para fundirse con el marco del tema y resaltar la superficie 3D
			nx := float64(x)*invW*2.0 - 1.0
			dist2 := nx*nx*0.72 + ny*ny*0.85
			vig := 1.0 - 0.42*math.Min(1.0, dist2)

			// Mimetización con el tema oscuro: ~38% taller atenuado + ~62% color de fondo del tema
			alpha := 0.38 * vig
			r := clampByte(bgR*(1.0-alpha) + sr*alpha)
			g := clampByte(bgG*(1.0-alpha) + sg*alpha)
			b := clampByte(bgB*(1.0-alpha) + sb*alpha)
			out[rowOut+x] = packBGRA(r, g, b)
		}
	}

	workshopCacheW = w
	workshopCacheH = h
	workshopCacheBg = bg
	workshopCacheFB = out
	return out
}
