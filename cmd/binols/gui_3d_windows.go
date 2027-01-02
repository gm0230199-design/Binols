//go:build windows

// Dedicated 3D ECU Map Surface Engine for binols 7.2.2:
//   - Pure-Go Software 3D Rasterizer: per-pixel Z-Buffer, smooth vertex normals,
//     Gouraud/Blinn-Phong shading, contour isolines, 3D wireframe with Z-bias,
//     Original-vs-Modified 3D Ghost Diff mesh, and exact 3D vertex Picking.
//   - Optional Windows 10/11 OpenGL backend (opengl32.dll via NewLazyDLL, zero cgo,
//     Imports=[kernel32.dll] preserved) with automatic silent fallback to the
//     pure-Go Z-Buffer engine on VMs, RDP, or missing ICD drivers.
//
// Co-Developer: pucho
// License: PolyForm-Noncommercial-1.0.0 (see LICENSE in repository root)
package main

import (
	"fmt"
	"math"
	"strings"
	"sync"
	"syscall"
	"unsafe"
)

// ---------------- Vector math ----------------

type vec3 struct {
	x, y, z float64
}

func (a vec3) sub(b vec3) vec3 { return vec3{a.x - b.x, a.y - b.y, a.z - b.z} }
func (a vec3) add(b vec3) vec3 { return vec3{a.x + b.x, a.y + b.y, a.z + b.z} }
func (a vec3) dot(b vec3) float64 {
	return a.x*b.x + a.y*b.y + a.z*b.z
}
func (a vec3) cross(b vec3) vec3 {
	return vec3{
		a.y*b.z - a.z*b.y,
		a.z*b.x - a.x*b.z,
		a.x*b.y - a.y*b.x,
	}
}
func (a vec3) norm() vec3 {
	l := math.Sqrt(a.x*a.x + a.y*a.y + a.z*a.z)
	if l < 1e-12 {
		return vec3{0, 0, 1}
	}
	return vec3{a.x / l, a.y / l, a.z / l}
}

// ---------------- Software 3D Z-Buffer Engine ----------------

type pick3DVert struct {
	x, y     float64
	z        float64
	row, col int
}

type triVert struct {
	sx, sy float64 // screen coords relative to framebuffer
	sz     float64 // depth (smaller = closer)
	r, g, b float64 // lit RGB 0..255
	zNorm  float64 // normalized map height 0..1 for isolines
}

type gBitmapInfo3D struct {
	bmiHeader gBitmapInfoHeader3D
	bmiColors [1]uint32
}

type engine3D struct {
	w, h      int
	fb        []uint32  // BGRA 32-bit pixels (backed by Win32 DIBSection when dibOK)
	zb        []float32 // per-pixel depth buffer
	zbClear   []float32 // pre-filled 1e9 buffer for fast SIMD copy reset
	dibDC     uintptr
	dibBmp    uintptr
	dibOldBmp uintptr
	dibBits   unsafe.Pointer
	dibW      int
	dibH      int
	dibOK     bool
	pickVerts []pick3DVert
	pickOffX  int32
	pickOffY  int32
	minV      float64
	maxV      float64
	// Reusable geometry buffers to avoid per-frame GC allocations during 3D orbit
	tris     [][3]triVert
	wire     [][2]triVert
	ghost    [][2]triVert
	baseCage [][2]triVert
}

func (e *engine3D) freeDIB() {
	if e == nil {
		return
	}
	if e.dibDC != 0 {
		if e.dibOldBmp != 0 {
			fnSelectObject.Call(e.dibDC, e.dibOldBmp)
			e.dibOldBmp = 0
		}
		if e.dibBmp != 0 {
			fnDeleteObject.Call(e.dibBmp)
			e.dibBmp = 0
		}
		fnDeleteDC.Call(e.dibDC)
		e.dibDC = 0
	} else if e.dibBmp != 0 {
		fnDeleteObject.Call(e.dibBmp)
		e.dibBmp = 0
	}
	e.dibBits = nil
	e.dibW = 0
	e.dibH = 0
	if e.dibOK {
		e.fb = nil
		e.dibOK = false
	}
}

func (e *engine3D) ensure(w, h int) {
	if w < 1 {
		w = 1
	}
	if h < 1 {
		h = 1
	}
	n := w * h
	if e.w == w && e.h == h && len(e.fb) >= n {
		return
	}
	e.freeDIB()
	e.w, e.h = w, h
	// Intentar respaldar fb directamente en un CreateDIBSection persistente de GDI
	// (elimina fallos intermitentes de StretchDIBits sobre slices del heap Go en Windows 10/11).
	mdc, _, _ := fnCreateCompatibleDC.Call(0)
	if mdc != 0 {
		bmi := gBitmapInfo3D{
			bmiHeader: gBitmapInfoHeader3D{
				biSize:      uint32(unsafe.Sizeof(gBitmapInfoHeader3D{})),
				biWidth:     int32(w),
				biHeight:    -int32(h), // top-down
				biPlanes:    1,
				biBitCount:  32,
				biSizeImage: uint32(n * 4),
			},
		}
		var bits unsafe.Pointer
		hbmp, _, _ := fnCreateDIB.Call(mdc, uintptr(unsafe.Pointer(&bmi)), dibRGBColors, uintptr(unsafe.Pointer(&bits)), 0, 0)
		if hbmp != 0 && bits != nil {
			oldBmp, _, _ := fnSelectObject.Call(mdc, hbmp)
			e.dibDC = mdc
			e.dibBmp = hbmp
			e.dibOldBmp = oldBmp
			e.dibBits = bits
			e.dibW = w
			e.dibH = h
			e.dibOK = true
			e.fb = unsafe.Slice((*uint32)(bits), n)
		} else {
			if hbmp != 0 {
				fnDeleteObject.Call(hbmp)
			}
			fnDeleteDC.Call(mdc)
		}
	}
	if !e.dibOK {
		e.fb = make([]uint32, n)
	}
	e.zb = make([]float32, n)
	e.zbClear = make([]float32, n)
	for i := range e.zbClear {
		e.zbClear[i] = 1e9
	}
}

func (e *engine3D) blitTo(hdc syscall.Handle, vpX, vpY int32, vpW, vpH int) bool {
	if e == nil || vpW < 1 || vpH < 1 || len(e.fb) < vpW*vpH {
		return false
	}
	if e.dibOK && e.dibDC != 0 && e.dibW == vpW && e.dibH == vpH {
		if ret, _, _ := fnBitBlt.Call(uintptr(hdc), uintptr(vpX), uintptr(vpY), uintptr(vpW), uintptr(vpH), e.dibDC, 0, 0, gSRCCOPY); ret != 0 {
			return true
		}
	}
	bmi := gBitmapInfo3D{
		bmiHeader: gBitmapInfoHeader3D{
			biSize:      uint32(unsafe.Sizeof(gBitmapInfoHeader3D{})),
			biWidth:     int32(vpW),
			biHeight:    -int32(vpH),
			biPlanes:    1,
			biBitCount:  32,
			biSizeImage: uint32(vpW * vpH * 4),
		},
	}
	if ret, _, _ := fnSetDIBitsToDev.Call(
		uintptr(hdc),
		uintptr(vpX), uintptr(vpY), uintptr(vpW), uintptr(vpH),
		0, 0, 0, uintptr(vpH),
		uintptr(unsafe.Pointer(&e.fb[0])),
		uintptr(unsafe.Pointer(&bmi)),
		dibRGBColors,
	); ret != 0 {
		return true
	}
	ret, _, _ := fnStretchDIBits.Call(
		uintptr(hdc),
		uintptr(vpX), uintptr(vpY), uintptr(vpW), uintptr(vpH),
		0, 0, uintptr(vpW), uintptr(vpH),
		uintptr(unsafe.Pointer(&e.fb[0])),
		uintptr(unsafe.Pointer(&bmi)),
		dibRGBColors, gSRCCOPY,
	)
	return ret != 0
}

func (e *engine3D) clear(bg uint32) {
	n := e.w * e.h
	fb := e.fb[:n]
	for i := range fb {
		fb[i] = bg
	}
	copy(e.zb[:n], e.zbClear[:n])
}

func (e *engine3D) clearWithBg(bgPixels []uint32, fallback uint32) {
	n := e.w * e.h
	if len(bgPixels) >= n {
		copy(e.fb[:n], bgPixels[:n])
		copy(e.zb[:n], e.zbClear[:n])
		return
	}
	e.clear(fallback)
}

func packBGRA(r, g, b uint8) uint32 {
	return uint32(b) | (uint32(g) << 8) | (uint32(r) << 16) | (0xFF << 24)
}

func blendBGRA(dst uint32, r, g, b uint8, alpha float64) uint32 {
	db := float64(dst & 0xFF)
	dg := float64((dst >> 8) & 0xFF)
	dr := float64((dst >> 16) & 0xFF)
	inv := 1.0 - alpha
	rr := uint32(dr*inv + float64(r)*alpha + 0.5)
	gg := uint32(dg*inv + float64(g)*alpha + 0.5)
	bb := uint32(db*inv + float64(b)*alpha + 0.5)
	if rr > 255 {
		rr = 255
	}
	if gg > 255 {
		gg = 255
	}
	if bb > 255 {
		bb = 255
	}
	return bb | (gg << 8) | (rr << 16) | 0xFF000000
}

func edgeFn(ax, ay, bx, by, cx, cy float64) float64 {
	return (cx-ax)*(by-ay) - (cy-ay)*(bx-ax)
}

// rasterTri draws a Gouraud-shaded triangle with per-pixel Z-Buffer and subtle
// contour isolines every 10% of normalized Z height using incremental affine stepping.
func (e *engine3D) rasterTri(v0, v1, v2 triVert, isolines bool) {
	minX := int(math.Floor(math.Min(v0.sx, math.Min(v1.sx, v2.sx))))
	maxX := int(math.Ceil(math.Max(v0.sx, math.Max(v1.sx, v2.sx))))
	minY := int(math.Floor(math.Min(v0.sy, math.Min(v1.sy, v2.sy))))
	maxY := int(math.Ceil(math.Max(v0.sy, math.Max(v1.sy, v2.sy))))

	if minX < 0 {
		minX = 0
	}
	if minY < 0 {
		minY = 0
	}
	if maxX >= e.w {
		maxX = e.w - 1
	}
	if maxY >= e.h {
		maxY = e.h - 1
	}
	if minX > maxX || minY > maxY {
		return
	}

	area := edgeFn(v0.sx, v0.sy, v1.sx, v1.sy, v2.sx, v2.sy)
	if math.Abs(area) < 1e-4 {
		return
	}
	invArea := 1.0 / area
	if area < 0 {
		v1, v2 = v2, v1
		invArea = -invArea
	}

	// Edge function linear increments (eliminate edgeFn calls in inner pixel loop)
	dw0x := v2.sy - v1.sy
	dw0y := v1.sx - v2.sx
	dw1x := v0.sy - v2.sy
	dw1y := v2.sx - v0.sx
	dw2x := v1.sy - v0.sy
	dw2y := v0.sx - v1.sx

	px0 := float64(minX) + 0.5
	py0 := float64(minY) + 0.5
	w0Row := edgeFn(v1.sx, v1.sy, v2.sx, v2.sy, px0, py0)
	w1Row := edgeFn(v2.sx, v2.sy, v0.sx, v0.sy, px0, py0)
	w2Row := edgeFn(v0.sx, v0.sy, v1.sx, v1.sy, px0, py0)

	fb := e.fb
	zb := e.zb
	ew := e.w
	if len(fb) < ew*e.h || len(zb) < ew*e.h {
		return
	}

	for y := minY; y <= maxY; y++ {
		rowOff := y * ew
		w0 := w0Row
		w1 := w1Row
		w2 := w2Row
		entered := false
		for x := minX; x <= maxX; x++ {
			if w0 >= 0 && w1 >= 0 && w2 >= 0 {
				entered = true
				b0 := w0 * invArea
				b1 := w1 * invArea
				b2 := w2 * invArea
				z := float32(b0*v0.sz + b1*v1.sz + b2*v2.sz)
				idx := rowOff + x
				if z < zb[idx] {
					zb[idx] = z
					rr := b0*v0.r + b1*v1.r + b2*v2.r
					gg := b0*v0.g + b1*v1.g + b2*v2.g
					bb := b0*v0.b + b1*v1.b + b2*v2.b
					if isolines {
						zn := b0*v0.zNorm + b1*v1.zNorm + b2*v2.zNorm
						zf := zn * 10.0
						var frac float64
						if zf >= 0 {
							frac = zf - float64(int(zf))
						} else {
							frac = zf - math.Floor(zf)
						}
						if frac < 0.045 || frac > 0.955 {
							rr *= 0.78
							gg *= 0.78
							bb *= 0.78
						}
					}
					ri := int(rr + 0.5)
					if ri < 0 {
						ri = 0
					} else if ri > 255 {
						ri = 255
					}
					gi := int(gg + 0.5)
					if gi < 0 {
						gi = 0
					} else if gi > 255 {
						gi = 255
					}
					bi := int(bb + 0.5)
					if bi < 0 {
						bi = 0
					} else if bi > 255 {
						bi = 255
					}
					fb[idx] = uint32(bi) | (uint32(gi) << 8) | (uint32(ri) << 16) | 0xFF000000
				}
			} else if entered {
				break
			}
			w0 += dw0x
			w1 += dw1x
			w2 += dw2x
		}
		w0Row += dw0y
		w1Row += dw1y
		w2Row += dw2y
	}
}

// rasterTriAlpha draws a semi-transparent depth-tested triangle (used for 3D edge skirts).
func (e *engine3D) rasterTriAlpha(v0, v1, v2 triVert, r, g, b uint8, alpha float64) {
	minX := int(math.Floor(math.Min(v0.sx, math.Min(v1.sx, v2.sx))))
	maxX := int(math.Ceil(math.Max(v0.sx, math.Max(v1.sx, v2.sx))))
	minY := int(math.Floor(math.Min(v0.sy, math.Min(v1.sy, v2.sy))))
	maxY := int(math.Ceil(math.Max(v0.sy, math.Max(v1.sy, v2.sy))))
	if minX < 0 {
		minX = 0
	}
	if minY < 0 {
		minY = 0
	}
	if maxX >= e.w {
		maxX = e.w - 1
	}
	if maxY >= e.h {
		maxY = e.h - 1
	}
	if minX > maxX || minY > maxY {
		return
	}
	area := edgeFn(v0.sx, v0.sy, v1.sx, v1.sy, v2.sx, v2.sy)
	if math.Abs(area) < 1e-4 {
		return
	}
	invArea := 1.0 / area
	if area < 0 {
		v1, v2 = v2, v1
		invArea = -invArea
	}

	dw0x := v2.sy - v1.sy
	dw0y := v1.sx - v2.sx
	dw1x := v0.sy - v2.sy
	dw1y := v2.sx - v0.sx
	dw2x := v1.sy - v0.sy
	dw2y := v0.sx - v1.sx

	px0 := float64(minX) + 0.5
	py0 := float64(minY) + 0.5
	w0Row := edgeFn(v1.sx, v1.sy, v2.sx, v2.sy, px0, py0)
	w1Row := edgeFn(v2.sx, v2.sy, v0.sx, v0.sy, px0, py0)
	w2Row := edgeFn(v0.sx, v0.sy, v1.sx, v1.sy, px0, py0)

	fb := e.fb
	zb := e.zb
	ew := e.w
	if len(fb) < ew*e.h || len(zb) < ew*e.h {
		return
	}

	for y := minY; y <= maxY; y++ {
		rowOff := y * ew
		w0 := w0Row
		w1 := w1Row
		w2 := w2Row
		entered := false
		for x := minX; x <= maxX; x++ {
			if w0 >= 0 && w1 >= 0 && w2 >= 0 {
				entered = true
				z := float32((w0*v0.sz + w1*v1.sz + w2*v2.sz) * invArea)
				idx := rowOff + x
				if z < zb[idx] {
					fb[idx] = blendBGRA(fb[idx], r, g, b, alpha)
				}
			} else if entered {
				break
			}
			w0 += dw0x
			w1 += dw1x
			w2 += dw2x
		}
		w0Row += dw0y
		w1Row += dw1y
		w2Row += dw2y
	}
}

func (e *engine3D) blendPx(px, py int, r, g, b uint8, a float64) {
	if px < 0 || py < 0 || px >= e.w || py >= e.h || a <= 0.004 {
		return
	}
	idx := py*e.w + px
	if a >= 0.996 {
		e.fb[idx] = packBGRA(r, g, b)
		return
	}
	e.fb[idx] = blendBGRA(e.fb[idx], r, g, b, a)
}

// drawCircleAA draws a smooth subpixel anti-aliased filled circle in the 3D framebuffer.
func (e *engine3D) drawCircleAA(cx, cy, radius float64, r, g, b uint8, alpha float64) {
	if alpha <= 0.004 || radius <= 0 {
		return
	}
	pad := int(math.Ceil(radius + 1.5))
	minX := int(math.Floor(cx)) - pad
	maxX := int(math.Ceil(cx)) + pad
	minY := int(math.Floor(cy)) - pad
	maxY := int(math.Ceil(cy)) + pad
	if minX < 0 {
		minX = 0
	}
	if minY < 0 {
		minY = 0
	}
	if maxX >= e.w {
		maxX = e.w - 1
	}
	if maxY >= e.h {
		maxY = e.h - 1
	}
	maxR := radius + 0.55
	maxR2 := maxR * maxR
	for py := minY; py <= maxY; py++ {
		dy := float64(py) - cy
		dy2 := dy * dy
		for px := minX; px <= maxX; px++ {
			dx := float64(px) - cx
			d2 := dx*dx + dy2
			if d2 >= maxR2 {
				continue
			}
			cov := maxR - math.Sqrt(d2)
			if cov > 1 {
				cov = 1
			}
			e.blendPx(px, py, r, g, b, cov*alpha)
		}
	}
}

// drawRingAA draws a smooth subpixel anti-aliased circular outline in the 3D framebuffer.
func (e *engine3D) drawRingAA(cx, cy, radius, thickness float64, r, g, b uint8, alpha float64) {
	if alpha <= 0.004 || radius <= 0 || thickness <= 0 {
		return
	}
	half := thickness * 0.5
	pad := int(math.Ceil(radius + half + 1.5))
	minX := int(math.Floor(cx)) - pad
	maxX := int(math.Ceil(cx)) + pad
	minY := int(math.Floor(cy)) - pad
	maxY := int(math.Ceil(cy)) + pad
	if minX < 0 {
		minX = 0
	}
	if minY < 0 {
		minY = 0
	}
	if maxX >= e.w {
		maxX = e.w - 1
	}
	if maxY >= e.h {
		maxY = e.h - 1
	}
	for py := minY; py <= maxY; py++ {
		dy := float64(py) - cy
		for px := minX; px <= maxX; px++ {
			dx := float64(px) - cx
			d := math.Abs(math.Hypot(dx, dy) - radius)
			cov := half + 0.55 - d
			if cov > 0 {
				if cov > 1 {
					cov = 1
				}
				e.blendPx(px, py, r, g, b, cov*alpha)
			}
		}
	}
}

// drawLineAA draws a continuous, gap-free, narrow-band subpixel SDF anti-aliased line
// with constant perceived thickness at every rotation angle and smooth round caps.
// Runs in O(length * thickness) instead of O(dx * dy).
func (e *engine3D) drawLineAA(x0, y0, x1, y1, thickness float64, r, g, b uint8, alpha float64) {
	if alpha <= 0.004 || thickness <= 0 || e.w <= 0 || e.h <= 0 {
		return
	}
	dx := x1 - x0
	dy := y1 - y0
	lenSq := dx*dx + dy*dy
	if lenSq < 1e-8 {
		e.drawCircleAA(x0, y0, thickness*0.5, r, g, b, alpha)
		return
	}
	half := thickness * 0.5
	maxDist := half + 0.5
	maxDistSq := maxDist * maxDist
	pad := int(math.Ceil(maxDist + 1.0))

	loX := math.Min(x0, x1)
	hiX := math.Max(x0, x1)
	loY := math.Min(y0, y1)
	hiY := math.Max(y0, y1)
	if hiX+float64(pad) < 0 || loX-float64(pad) >= float64(e.w) ||
		hiY+float64(pad) < 0 || loY-float64(pad) >= float64(e.h) {
		return
	}

	invLenSq := 1.0 / lenSq
	adx := math.Abs(dx)
	ady := math.Abs(dy)
	fb := e.fb
	ew, eh := e.w, e.h

	plotSDF := func(px, py int) {
		fx := float64(px)
		fy := float64(py)
		t := ((fx-x0)*dx + (fy-y0)*dy) * invLenSq
		if t < 0 {
			t = 0
		} else if t > 1 {
			t = 1
		}
		ddx := fx - (x0 + t*dx)
		ddy := fy - (y0 + t*dy)
		d2 := ddx*ddx + ddy*ddy
		if d2 >= maxDistSq {
			return
		}
		cov := maxDist - math.Sqrt(d2)
		if cov > 1 {
			cov = 1
		}
		a := cov * alpha
		if a <= 0.004 {
			return
		}
		idx := py*ew + px
		if a >= 0.996 {
			fb[idx] = packBGRA(r, g, b)
		} else {
			fb[idx] = blendBGRA(fb[idx], r, g, b, a)
		}
	}

	if adx >= ady {
		minX := int(math.Floor(loX)) - pad
		maxX := int(math.Ceil(hiX)) + pad
		if minX < 0 {
			minX = 0
		}
		if maxX >= ew {
			maxX = ew - 1
		}
		slope := dy / dx
		band := int(math.Ceil(maxDist*math.Sqrt(1.0+slope*slope))) + 1
		invDX := 1.0 / dx
		for px := minX; px <= maxX; px++ {
			tLine := (float64(px) - x0) * invDX
			if tLine < 0 {
				tLine = 0
			} else if tLine > 1 {
				tLine = 1
			}
			cy := y0 + dy*tLine
			yStart := int(math.Floor(cy)) - band
			yEnd := int(math.Ceil(cy)) + band
			if yStart < 0 {
				yStart = 0
			}
			if yEnd >= eh {
				yEnd = eh - 1
			}
			for py := yStart; py <= yEnd; py++ {
				plotSDF(px, py)
			}
		}
	} else {
		minY := int(math.Floor(loY)) - pad
		maxY := int(math.Ceil(hiY)) + pad
		if minY < 0 {
			minY = 0
		}
		if maxY >= eh {
			maxY = eh - 1
		}
		slope := dx / dy
		band := int(math.Ceil(maxDist*math.Sqrt(1.0+slope*slope))) + 1
		invDY := 1.0 / dy
		for py := minY; py <= maxY; py++ {
			tLine := (float64(py) - y0) * invDY
			if tLine < 0 {
				tLine = 0
			} else if tLine > 1 {
				tLine = 1
			}
			cx := x0 + dx*tLine
			xStart := int(math.Floor(cx)) - band
			xEnd := int(math.Ceil(cx)) + band
			if xStart < 0 {
				xStart = 0
			}
			if xEnd >= ew {
				xEnd = ew - 1
			}
			for px := xStart; px <= xEnd; px++ {
				plotSDF(px, py)
			}
		}
	}
}

// drawLineZAA draws a narrow-band subpixel SDF anti-aliased 3D line with per-pixel Z-Buffer test and Z-bias.
func (e *engine3D) drawLineZAA(x0, y0, z0, x1, y1, z1, thickness float64, r, g, b uint8, alpha float64, zBias float32) {
	if alpha <= 0.004 || thickness <= 0 || e.w <= 0 || e.h <= 0 {
		return
	}
	dx := x1 - x0
	dy := y1 - y0
	dz := z1 - z0
	lenSq := dx*dx + dy*dy
	if lenSq < 1e-8 {
		px := int(math.Round(x0))
		py := int(math.Round(y0))
		if px >= 0 && py >= 0 && px < e.w && py < e.h {
			idx := py*e.w + px
			if float32(z0)-zBias <= e.zb[idx] {
				e.blendPx(px, py, r, g, b, alpha)
			}
		}
		return
	}
	half := thickness * 0.5
	maxDist := half + 0.5
	maxDistSq := maxDist * maxDist
	pad := int(math.Ceil(maxDist + 1.0))

	loX := math.Min(x0, x1)
	hiX := math.Max(x0, x1)
	loY := math.Min(y0, y1)
	hiY := math.Max(y0, y1)
	if hiX+float64(pad) < 0 || loX-float64(pad) >= float64(e.w) ||
		hiY+float64(pad) < 0 || loY-float64(pad) >= float64(e.h) {
		return
	}

	invLenSq := 1.0 / lenSq
	adx := math.Abs(dx)
	ady := math.Abs(dy)
	fb := e.fb
	zb := e.zb
	ew, eh := e.w, e.h

	plotZ := func(px, py int) {
		fx := float64(px)
		fy := float64(py)
		t := ((fx-x0)*dx + (fy-y0)*dy) * invLenSq
		if t < 0 {
			t = 0
		} else if t > 1 {
			t = 1
		}
		ddx := fx - (x0 + t*dx)
		ddy := fy - (y0 + t*dy)
		d2 := ddx*ddx + ddy*ddy
		if d2 >= maxDistSq {
			return
		}
		idx := py*ew + px
		z := float32(z0+dz*t) - zBias
		if z > zb[idx] {
			return
		}
		cov := maxDist - math.Sqrt(d2)
		if cov > 1 {
			cov = 1
		}
		a := cov * alpha
		if a <= 0.004 {
			return
		}
		if a >= 0.996 {
			fb[idx] = packBGRA(r, g, b)
		} else {
			fb[idx] = blendBGRA(fb[idx], r, g, b, a)
		}
	}

	if adx >= ady {
		minX := int(math.Floor(loX)) - pad
		maxX := int(math.Ceil(hiX)) + pad
		if minX < 0 {
			minX = 0
		}
		if maxX >= ew {
			maxX = ew - 1
		}
		slope := dy / dx
		band := int(math.Ceil(maxDist*math.Sqrt(1.0+slope*slope))) + 1
		invDX := 1.0 / dx
		for px := minX; px <= maxX; px++ {
			tLine := (float64(px) - x0) * invDX
			if tLine < 0 {
				tLine = 0
			} else if tLine > 1 {
				tLine = 1
			}
			cy := y0 + dy*tLine
			yStart := int(math.Floor(cy)) - band
			yEnd := int(math.Ceil(cy)) + band
			if yStart < 0 {
				yStart = 0
			}
			if yEnd >= eh {
				yEnd = eh - 1
			}
			for py := yStart; py <= yEnd; py++ {
				plotZ(px, py)
			}
		}
	} else {
		minY := int(math.Floor(loY)) - pad
		maxY := int(math.Ceil(hiY)) + pad
		if minY < 0 {
			minY = 0
		}
		if maxY >= eh {
			maxY = eh - 1
		}
		slope := dx / dy
		band := int(math.Ceil(maxDist*math.Sqrt(1.0+slope*slope))) + 1
		invDY := 1.0 / dy
		for py := minY; py <= maxY; py++ {
			tLine := (float64(py) - y0) * invDY
			if tLine < 0 {
				tLine = 0
			} else if tLine > 1 {
				tLine = 1
			}
			cx := x0 + dx*tLine
			xStart := int(math.Floor(cx)) - band
			xEnd := int(math.Ceil(cx)) + band
			if xStart < 0 {
				xStart = 0
			}
			if xEnd >= ew {
				xEnd = ew - 1
			}
			for px := xStart; px <= xEnd; px++ {
				plotZ(px, py)
			}
		}
	}
}

// drawLineZ draws an anti-aliased, depth-tested 3D line with alpha blending and Z-bias.
func (e *engine3D) drawLineZ(x0, y0, z0, x1, y1, z1 float64, r, g, b uint8, alpha float64, zBias float32) {
	e.drawLineZAA(x0, y0, z0, x1, y1, z1, 1.05, r, g, b, alpha, zBias)
}

// pickCelda3D devuelve la celda (fila, col) visible más cercana a las coordenadas del canvas (mx, my).
// Utiliza el Z-Buffer real del último frame para priorizar vértices frontales visibles frente a
// vértices traseros ocluidos en mapas grandes 16x16 / 24x24.
func (e *engine3D) pickCelda3D(mx, my int32) (int, int, bool) {
	if len(e.pickVerts) == 0 {
		return 0, 0, false
	}
	maxR := 26.0
	if len(e.pickVerts) >= 256 {
		maxR = 20.0
	}
	maxR2 := maxR * maxR
	fx := float64(mx)
	fy := float64(my)

	// Pase 1: preferir vértices visibles (no ocluidos por el Z-Buffer frontal)
	// Pase 2: fallback sin filtro Z-Buffer si se hace clic en wireframe o borde
	hasZB := e.w > 0 && e.h > 0 && len(e.zb) >= e.w*e.h
	bestScore := math.Inf(1)
	bestVis := false
	bestR, bestC := -1, -1
	for _, v := range e.pickVerts {
		dx := v.x - fx
		dy := v.y - fy
		d2 := dx*dx + dy*dy
		if d2 > maxR2 {
			continue
		}
		vis := true
		if hasZB {
			lx := int(math.Round(v.x - float64(e.pickOffX)))
			ly := int(math.Round(v.y - float64(e.pickOffY)))
			if lx >= 0 && lx < e.w && ly >= 0 && ly < e.h {
				zbv := e.zb[ly*e.w+lx]
				// Si hay superficie significativamente más cerca de la cámara que este vértice, está ocluido
				if zbv < 1e8 && float32(v.z) > zbv+0.08 {
					vis = false
				}
			}
		}
		// Puntuación combinada: distancia al cursor + ligero desempate por profundidad Z frontal
		sc := d2 + v.z*0.35
		if vis && !bestVis {
			bestVis = true
			bestScore = sc
			bestR, bestC = v.row, v.col
		} else if vis == bestVis && sc < bestScore {
			bestScore = sc
			bestR, bestC = v.row, v.col
		}
	}
	if bestR < 0 {
		return 0, 0, false
	}
	return bestR, bestC, true
}

// ---------------- Optional OpenGL 1.1+ Hardware Driver Probe (opengl32.dll) ----------------

var (
	oglOnce       sync.Once
	oglAvailable  bool
	oglHardware   bool
	oglRenderer   string
	oglVersion    string
	oglDLL        = syscall.NewLazyDLL("opengl32.dll")
	fnWglCreate   = oglDLL.NewProc("wglCreateContext")
	fnWglMakeCur  = oglDLL.NewProc("wglMakeCurrent")
	fnWglDelete   = oglDLL.NewProc("wglDeleteContext")
	fnGlGetString = oglDLL.NewProc("glGetString")
	fnGlViewport  = oglDLL.NewProc("glViewport")
	fnGlClearCol  = oglDLL.NewProc("glClearColor")
	fnGlClear     = oglDLL.NewProc("glClear")
	fnGlEnable    = oglDLL.NewProc("glEnable")
	fnGlShadeMod  = oglDLL.NewProc("glShadeModel")
	fnGlMatMode   = oglDLL.NewProc("glMatrixMode")
	fnGlLoadId    = oglDLL.NewProc("glLoadIdentity")
	fnGlBegin     = oglDLL.NewProc("glBegin")
	fnGlEnd       = oglDLL.NewProc("glEnd")
	fnGlColor3ub  = oglDLL.NewProc("glColor3ub")
	fnGlVertex3fv = oglDLL.NewProc("glVertex3fv")
	fnGlDisable   = oglDLL.NewProc("glDisable")
	fnGlFlush     = oglDLL.NewProc("glFlush")
	fnGlFinish    = oglDLL.NewProc("glFinish")
	fnChoosePF    = g32.NewProc("ChoosePixelFormat")
	fnSetPF       = g32.NewProc("SetPixelFormat")
	fnCreateDIB      = g32.NewProc("CreateDIBSection")
	fnSetDIBitsToDev = g32.NewProc("SetDIBitsToDevice")
	fnLstrlenA    = k32.NewProc("lstrlenA")
	fnRtlMoveMem  = k32.NewProc("RtlMoveMemory")
)

const (
	glVendor            = 0x1F00
	glRenderer          = 0x1F01
	glVersion           = 0x1F02
	glDepthTest         = 0x0B71
	glSmooth            = 0x1D01
	glColorBufferBit    = 0x00004000
	glDepthBufferBit    = 0x00000100
	glTriangles         = 0x0004
	glLines             = 0x0001
	pfdDrawToBitmap     = 0x00000008
	pfdSupportOpenGL    = 0x00000020
	pfdTypeRGBA         = 0
	pfdMainPlane        = 0
	dibRGBColors        = 0
	gDTRight            = 0x0002
)

type gPixelFormatDescriptor struct {
	nSize           uint16
	nVersion        uint16
	dwFlags         uint32
	iPixelType      byte
	cColorBits      byte
	cRedBits        byte
	cRedShift       byte
	cGreenBits      byte
	cGreenShift     byte
	cBlueBits       byte
	cBlueShift      byte
	cAlphaBits      byte
	cAlphaShift     byte
	cAccumBits      byte
	cAccumRedBits   byte
	cAccumGreenBits byte
	cAccumBlueBits  byte
	cAccumAlphaBits byte
	cDepthBits      byte
	cStencilBits    byte
	cAuxBuffers     byte
	iLayerType      byte
	bReserved       byte
	dwLayerMask     uint32
	dwVisibleMask   uint32
	dwDamageMask    uint32
}

type gBitmapInfoHeader3D struct {
	biSize          uint32
	biWidth         int32
	biHeight        int32
	biPlanes        uint16
	biBitCount      uint16
	biCompression   uint32
	biSizeImage     uint32
	biXPelsPerMeter int32
	biYPelsPerMeter int32
	biClrUsed       uint32
	biClrImportant  uint32
}

func cstrPtrToString(ptr uintptr) string {
	if ptr == 0 {
		return ""
	}
	n, _, _ := fnLstrlenA.Call(ptr)
	if n == 0 {
		return ""
	}
	if n > 128 {
		n = 128
	}
	buf := make([]byte, n)
	fnRtlMoveMem.Call(uintptr(unsafe.Pointer(&buf[0])), ptr, n)
	return string(buf)
}

// detectarOpenGL realiza un probe seguro y único de opengl32.dll en Windows 10/11
// sin crear dependencias estáticas ni fallar en VMs/RDP.
func detectarOpenGL() (available bool, hardware bool, renderer, version string) {
	oglOnce.Do(func() {
		if err := oglDLL.Load(); err != nil {
			return
		}
		mdc, _, _ := fnCreateCompatibleDC.Call(0)
		if mdc == 0 {
			return
		}
		defer fnDeleteDC.Call(mdc)

		bih := gBitmapInfoHeader3D{
			biSize:     uint32(unsafe.Sizeof(gBitmapInfoHeader3D{})),
			biWidth:    16,
			biHeight:   -16,
			biPlanes:   1,
			biBitCount: 32,
		}
		var bits uintptr
		hbmp, _, _ := fnCreateDIB.Call(mdc, uintptr(unsafe.Pointer(&bih)), dibRGBColors, uintptr(unsafe.Pointer(&bits)), 0, 0)
		if hbmp == 0 {
			return
		}
		defer fnDeleteObject.Call(hbmp)
		oldBmp, _, _ := fnSelectObject.Call(mdc, hbmp)
		defer fnSelectObject.Call(mdc, oldBmp)

		pfd := gPixelFormatDescriptor{
			nSize:      uint16(unsafe.Sizeof(gPixelFormatDescriptor{})),
			nVersion:   1,
			dwFlags:    pfdDrawToBitmap | pfdSupportOpenGL,
			iPixelType: pfdTypeRGBA,
			cColorBits: 32,
			cDepthBits: 24,
			iLayerType: pfdMainPlane,
		}
		pf, _, _ := fnChoosePF.Call(mdc, uintptr(unsafe.Pointer(&pfd)))
		if pf == 0 {
			return
		}
		okPF, _, _ := fnSetPF.Call(mdc, pf, uintptr(unsafe.Pointer(&pfd)))
		if okPF == 0 {
			return
		}
		rc, _, _ := fnWglCreate.Call(mdc)
		if rc == 0 {
			return
		}
		defer fnWglDelete.Call(rc)
		okMC, _, _ := fnWglMakeCur.Call(mdc, rc)
		if okMC == 0 {
			return
		}
		defer fnWglMakeCur.Call(0, 0)

		rPtr, _, _ := fnGlGetString.Call(glRenderer)
		vPtr, _, _ := fnGlGetString.Call(glVersion)
		oglRenderer = cstrPtrToString(rPtr)
		oglVersion = cstrPtrToString(vPtr)
		oglAvailable = oglRenderer != ""
		oglHardware = oglAvailable && !strings.Contains(strings.ToLower(oglRenderer), "gdi generic")
	})
	return oglAvailable, oglHardware, oglRenderer, oglVersion
}

func f32Bits(f float32) uintptr {
	return uintptr(math.Float32bits(f))
}

// renderOpenGLSurface renderiza los triángulos ya iluminados y proyectados en NDC
// mediante OpenGL sobre un DIBSection compatible y lo copia al HDC destino.
// Devuelve false si falla cualquier llamada WGL/GL para activar fallback automático.
func renderOpenGLSurface(dstHDC syscall.Handle, offX, offY int32, w, h int, tris [][3]triVert, lines [][2]triVert, ghostLines [][2]triVert) bool {
	if avail, _, _, _ := detectarOpenGL(); !avail || w < 8 || h < 8 {
		return false
	}
	mdc, _, _ := fnCreateCompatibleDC.Call(uintptr(dstHDC))
	if mdc == 0 {
		return false
	}
	defer fnDeleteDC.Call(mdc)

	bih := gBitmapInfoHeader3D{
		biSize:     uint32(unsafe.Sizeof(gBitmapInfoHeader3D{})),
		biWidth:    int32(w),
		biHeight:   int32(h),
		biPlanes:   1,
		biBitCount: 32,
	}
	var bits uintptr
	hbmp, _, _ := fnCreateDIB.Call(mdc, uintptr(unsafe.Pointer(&bih)), dibRGBColors, uintptr(unsafe.Pointer(&bits)), 0, 0)
	if hbmp == 0 {
		return false
	}
	defer fnDeleteObject.Call(hbmp)
	oldBmp, _, _ := fnSelectObject.Call(mdc, hbmp)
	defer fnSelectObject.Call(mdc, oldBmp)

	pfd := gPixelFormatDescriptor{
		nSize:      uint16(unsafe.Sizeof(gPixelFormatDescriptor{})),
		nVersion:   1,
		dwFlags:    pfdDrawToBitmap | pfdSupportOpenGL,
		iPixelType: pfdTypeRGBA,
		cColorBits: 32,
		cDepthBits: 24,
		iLayerType: pfdMainPlane,
	}
	pf, _, _ := fnChoosePF.Call(mdc, uintptr(unsafe.Pointer(&pfd)))
	if pf == 0 {
		return false
	}
	if ok, _, _ := fnSetPF.Call(mdc, pf, uintptr(unsafe.Pointer(&pfd))); ok == 0 {
		return false
	}
	rc, _, _ := fnWglCreate.Call(mdc)
	if rc == 0 {
		return false
	}
	defer fnWglDelete.Call(rc)
	if ok, _, _ := fnWglMakeCur.Call(mdc, rc); ok == 0 {
		return false
	}
	defer fnWglMakeCur.Call(0, 0)

	fnGlViewport.Call(0, 0, uintptr(w), uintptr(h))
	fnGlClear.Call(glColorBufferBit | glDepthBufferBit)
	fnGlShadeMod.Call(glSmooth)

	// Fondo oscuro #11141A usando glColor3ub + glVertex3fv (ABI x64 segura sin floats en registros)
	fnGlDisable.Call(glDepthTest)
	bgQuad := [6][3]float32{
		{-1, -1, 0.99}, {1, -1, 0.99}, {1, 1, 0.99},
		{-1, -1, 0.99}, {1, 1, 0.99}, {-1, 1, 0.99},
	}
	fnGlBegin.Call(glTriangles)
	fnGlColor3ub.Call(0x11, 0x14, 0x1A)
	for i := range bgQuad {
		fnGlVertex3fv.Call(uintptr(unsafe.Pointer(&bgQuad[i][0])))
	}
	fnGlEnd.Call()
	fnGlEnable.Call(glDepthTest)

	toNDC := func(v triVert) [3]float32 {
		nx := float32((v.sx/float64(w))*2.0 - 1.0)
		ny := float32(1.0 - (v.sy/float64(h))*2.0)
		// Mapear profundidad cámara [0.5 .. 4.5] -> [-0.9 .. 0.9]
		nz := float32((v.sz-2.5)*0.45)
		if nz < -0.95 {
			nz = -0.95
		} else if nz > 0.95 {
			nz = 0.95
		}
		return [3]float32{nx, ny, nz}
	}

	fnGlBegin.Call(glTriangles)
	for _, t := range tris {
		for k := 0; k < 3; k++ {
			v := t[k]
			pt := toNDC(v)
			fnGlColor3ub.Call(uintptr(clampByte(v.r)), uintptr(clampByte(v.g)), uintptr(clampByte(v.b)))
			fnGlVertex3fv.Call(uintptr(unsafe.Pointer(&pt[0])))
		}
	}
	fnGlEnd.Call()

	fnGlBegin.Call(glLines)
	fnGlColor3ub.Call(0x18, 0x20, 0x2E)
	for _, ln := range lines {
		for k := 0; k < 2; k++ {
			pt := toNDC(ln[k])
			pt[2] -= 0.004
			fnGlVertex3fv.Call(uintptr(unsafe.Pointer(&pt[0])))
		}
	}
	if len(ghostLines) > 0 {
		fnGlColor3ub.Call(0x38, 0xBD, 0xF8)
		for _, ln := range ghostLines {
			for k := 0; k < 2; k++ {
				pt := toNDC(ln[k])
				pt[2] -= 0.006
				fnGlVertex3fv.Call(uintptr(unsafe.Pointer(&pt[0])))
			}
		}
	}
	fnGlEnd.Call()
	fnGlFinish.Call()

	fnBitBlt.Call(uintptr(dstHDC), uintptr(offX), uintptr(offY), uintptr(w), uintptr(h), mdc, 0, 0, gSRCCOPY)
	return true
}

// ---------------- High-level 3D Surface Renderer integrated with binols ----------------

func (g *guiAppState) renderSuperficie3DMotor(hdc syscall.Handle, w, h int32, d *mapGridData) {
	if d.filas < 2 || d.cols < 2 {
		drawTextAt(hdc, g.fontUI, tr("tab_3d", "Vista 3D")+" (2×2+)", 24, 50, w-24, 90, 0x94, 0xA3, 0xB8, gDTLeft|gDTVCenter|gDTSingleLine)
		return
	}
	zMin, zMax := d.minV, d.maxV
	hasDiff3D := false
	if len(d.orig) == d.filas {
		for r := 0; r < d.filas; r++ {
			if len(d.orig[r]) == d.cols {
				for c := 0; c < d.cols; c++ {
					ov := d.orig[r][c]
					if math.Abs(d.raw[r][c]-ov) > 1e-9 {
						hasDiff3D = true
						if ov < zMin {
							zMin = ov
						}
						if ov > zMax {
							zMax = ov
						}
					}
				}
			}
		}
	}
	span := zMax - zMin
	if span <= 1e-9 {
		span = 1
	}

	// Calcular reserva derecha dinámica para la leyenda térmica Z (mide los dígitos reales para 0 recorte en cualquier DPI)
	medirTxt3D := func(font syscall.Handle, txt string) int32 {
		if txt == "" {
			return 0
		}
		oldF, _, _ := fnSelectObject.Call(uintptr(hdc), uintptr(font))
		u16, _ := syscall.UTF16FromString(txt)
		var sz struct{ cx, cy int32 }
		if len(u16) > 1 {
			fnGetTextExtentPoint32.Call(uintptr(hdc), uintptr(unsafe.Pointer(&u16[0])), uintptr(len(u16)-1), uintptr(unsafe.Pointer(&sz)))
		}
		fnSelectObject.Call(uintptr(hdc), oldF)
		return sz.cx
	}
	usarPhysPre := d.tieneCM && (g.viewPhys || (d.unidad != "" && d.unidad != "raw"))
	zMinPre, zMaxPre := d.minV, d.maxV
	if usarPhysPre && d.maxPhys > d.minPhys {
		zMinPre, zMaxPre = d.minPhys, d.maxPhys
	}
	fmtPre := func(v float64) string {
		if usarPhysPre && d.decimales > 0 {
			return fmt.Sprintf("%.*f", d.decimales, v)
		}
		av := math.Abs(v)
		if av >= 100 || (av >= 5 && math.Abs(v-math.Round(v)) < 0.05) {
			return fmt.Sprintf("%.0f", v)
		}
		if av >= 10 {
			return fmt.Sprintf("%.1f", v)
		}
		return fmt.Sprintf("%.2f", v)
	}
	maxLegW := uiPx32(62)
	for _, s := range []string{fmtPre(zMaxPre), fmtPre(zMinPre), fmtPre((zMinPre + zMaxPre) * 0.5), d.unidad} {
		if tw := medirTxt3D(g.fontMono, s) + 8; tw > maxLegW {
			maxLegW = tw
		}
	}
	if maxLegW > uiPx32(104) {
		maxLegW = uiPx32(104)
	}
	// Cuantizar legReserve en múltiplos de 24px para que vpW permanezca constante al cambiar entre mapas
	// (evita recrear DIBSection y reescalar taller_bg.jpg cuando zMax cambia de 4 a 5 dígitos).
	legReserve := ((maxLegW + 26 + 23) / 24) * 24
	if legReserve < uiPx32(88) {
		legReserve = uiPx32(88)
	}
	legX := w - legReserve

	// Área del viewport 3D (debajo de telemetría y=55, izquierda de la leyenda x=legX-8)
	vpX := int32(2)
	vpY := int32(55)
	vpW := int(legX - 8)
	vpH := int(h - 79)
	if vpW < 64 || vpH < 64 {
		return
	}
	g.eng3D.minV = zMin
	g.eng3D.maxV = zMax

	z3 := g.zoom3D
	if z3 < 0.55 || z3 > 2.20 {
		z3 = 1.0
	}
	cx := float64(vpW)*0.52 + g.pan3DX
	cy := float64(vpH)*0.49 + g.pan3DY
	scale := math.Min(float64(vpW), float64(vpH)) * 0.56 * z3

	cosY := math.Cos(g.rot3DYaw)
	sinY := math.Sin(g.rot3DYaw)
	cosP := math.Cos(g.rot3DPitch)
	sinP := math.Sin(g.rot3DPitch)

	zScale := g.zScale3D
	if zScale < 0.4 || zScale > 2.2 {
		zScale = 1.0
	}
	projectLocal := func(u, v, zNorm float64) (float64, float64, float64, vec3) {
		nx := (u - 0.5) * 1.45
		ny := (v - 0.5) * 1.45
		nz := (zNorm - 0.38) * 0.84 * zScale
		rx := nx*cosY - ny*sinY
		ry := nx*sinY + ny*cosY
		py := ry*cosP - nz*sinP
		pz := ry*sinP + nz*cosP
		depth := 2.6 + py + 1.15
		if depth < 0.35 {
			depth = 0.35
		}
		persp := 2.6 / depth
		sx := cx + rx*scale*persp
		sy := cy - pz*scale*persp
		return sx, sy, depth, vec3{nx, ny, nz}
	}

	// 1. Precalcular vértices 3D + posiciones del mundo
	sxGrid := make([][]float64, d.filas)
	syGrid := make([][]float64, d.filas)
	szGrid := make([][]float64, d.filas)
	znGrid := make([][]float64, d.filas)
	posGrid := make([][]vec3, d.filas)
	normGrid := make([][]vec3, d.filas)

	for r := 0; r < d.filas; r++ {
		sxGrid[r] = make([]float64, d.cols)
		syGrid[r] = make([]float64, d.cols)
		szGrid[r] = make([]float64, d.cols)
		znGrid[r] = make([]float64, d.cols)
		posGrid[r] = make([]vec3, d.cols)
		normGrid[r] = make([]vec3, d.cols)
		v := float64(r) / float64(d.filas-1)
		for c := 0; c < d.cols; c++ {
			u := float64(c) / float64(d.cols-1)
			zn := (d.raw[r][c] - zMin) / span
			sx, sy, sz, p3 := projectLocal(u, v, zn)
			sxGrid[r][c], syGrid[r][c], szGrid[r][c], znGrid[r][c], posGrid[r][c] = sx, sy, sz, zn, p3
		}
	}

	// 2. Normales suaves por vértice (promedio de normales de quads adyacentes)
	for r := 0; r < d.filas-1; r++ {
		for c := 0; c < d.cols-1; c++ {
			p00 := posGrid[r][c]
			p10 := posGrid[r][c+1]
			p01 := posGrid[r+1][c]
			n := p10.sub(p00).cross(p01.sub(p00)).norm()
			if n.z < 0 {
				n = vec3{-n.x, -n.y, -n.z}
			}
			normGrid[r][c] = normGrid[r][c].add(n)
			normGrid[r][c+1] = normGrid[r][c+1].add(n)
			normGrid[r+1][c] = normGrid[r+1][c].add(n)
			normGrid[r+1][c+1] = normGrid[r+1][c+1].add(n)
		}
	}

	// Iluminación de estudio de 2 luces (Key Light + Rim Light fría) + Ambient Occlusion por curvatura
	lightDir := vec3{0.42, -0.52, 0.75}.norm()
	rimDir := vec3{-0.65, 0.55, 0.45}.norm()
	viewDir := vec3{0, -0.65, 0.76}.norm()
	halfVec := lightDir.add(viewDir).norm()

	litGrid := make([][]triVert, d.filas)
	g.eng3D.pickVerts = g.eng3D.pickVerts[:0]
	g.eng3D.pickOffX = vpX
	g.eng3D.pickOffY = vpY

	for r := 0; r < d.filas; r++ {
		litGrid[r] = make([]triVert, d.cols)
		for c := 0; c < d.cols; c++ {
			n := normGrid[r][c].norm()
			diff := math.Max(0, n.dot(lightDir))
			rim := math.Pow(math.Max(0, n.dot(rimDir)), 2.2) * 0.22
			spec := math.Pow(math.Max(0, n.dot(halfVec)), 22.0) * 0.32
			// Curvatura local (valles más sombreados, crestas realzadas)
			nbSum, nbCnt := 0.0, 0.0
			for _, off := range [][2]int{{-1, 0}, {1, 0}, {0, -1}, {0, 1}} {
				nr, nc := r+off[0], c+off[1]
				if nr >= 0 && nr < d.filas && nc >= 0 && nc < d.cols {
					nbSum += znGrid[nr][nc]
					nbCnt++
				}
			}
			curvBoost := 1.0
			if nbCnt > 0 {
				deltaCurv := znGrid[r][c] - nbSum/nbCnt
				curvBoost = 1.0 + math.Max(-0.14, math.Min(0.12, deltaCurv*1.4))
			}
			shade := (0.40 + 0.60*diff) * curvBoost
			br, bg, bb := colorMapaCalor(znGrid[r][c])
			rr := math.Min(255, float64(br)*shade+255.0*spec+120.0*rim)
			gg := math.Min(255, float64(bg)*shade+255.0*spec+190.0*rim)
			bb2 := math.Min(255, float64(bb)*shade+255.0*spec+255.0*rim)
			litGrid[r][c] = triVert{
				sx: sxGrid[r][c], sy: syGrid[r][c], sz: szGrid[r][c],
				r: rr, g: gg, b: bb2, zNorm: znGrid[r][c],
			}
			g.eng3D.pickVerts = append(g.eng3D.pickVerts, pick3DVert{
				x: sxGrid[r][c] + float64(vpX),
				y: syGrid[r][c] + float64(vpY),
				z: szGrid[r][c],
				row: r, col: c,
			})
		}
	}

	// Reutilizar buffers de triángulos, wireframe y malla fantasma Diff 3D (cero GC churn al rotar)
	tris := g.eng3D.tris[:0]
	wire := g.eng3D.wire[:0]
	ghost := g.eng3D.ghost[:0]

	for r := 0; r < d.filas-1; r++ {
		for c := 0; c < d.cols-1; c++ {
			v00 := litGrid[r][c]
			v10 := litGrid[r][c+1]
			v11 := litGrid[r+1][c+1]
			v01 := litGrid[r+1][c]
			tris = append(tris, [3]triVert{v00, v10, v11}, [3]triVert{v00, v11, v01})
			wire = append(wire, [2]triVert{v00, v10}, [2]triVert{v00, v01})
			if r == d.filas-2 {
				wire = append(wire, [2]triVert{v01, v11})
			}
			if c == d.cols-2 {
				wire = append(wire, [2]triVert{v10, v11})
			}
		}
	}

	if hasDiff3D {
		origV := make([][]triVert, d.filas)
		for r := 0; r < d.filas; r++ {
			origV[r] = make([]triVert, d.cols)
			v := float64(r) / float64(d.filas-1)
			for c := 0; c < d.cols; c++ {
				u := float64(c) / float64(d.cols-1)
				zn := (d.orig[r][c] - zMin) / span
				if zn < -0.15 {
					zn = -0.15
				} else if zn > 1.15 {
					zn = 1.15
				}
				sx, sy, sz, _ := projectLocal(u, v, zn)
				origV[r][c] = triVert{sx: sx, sy: sy, sz: sz}
			}
		}
		for r := 0; r < d.filas-1; r++ {
			for c := 0; c < d.cols-1; c++ {
				ghost = append(ghost, [2]triVert{origV[r][c], origV[r][c+1]}, [2]triVert{origV[r][c], origV[r+1][c]})
			}
		}
	}

	// Añadir rejilla base del suelo y paredes traseras a wire también para OpenGL
	baseCage := g.eng3D.baseCage[:0]
	for i := 0; i <= 4; i++ {
		t := float64(i) / 4.0
		x0, y0, z0, _ := projectLocal(0, t, 0)
		x1, y1, z1, _ := projectLocal(1, t, 0)
		baseCage = append(baseCage, [2]triVert{{sx: x0, sy: y0, sz: z0}, {sx: x1, sy: y1, sz: z1}})
		ax0, ay0, az0, _ := projectLocal(t, 0, 0)
		ax1, ay1, az1, _ := projectLocal(t, 1, 0)
		baseCage = append(baseCage, [2]triVert{{sx: ax0, sy: ay0, sz: az0}, {sx: ax1, sy: ay1, sz: az1}})
	}
	g.eng3D.tris = tris
	g.eng3D.wire = wire
	g.eng3D.ghost = ghost
	g.eng3D.baseCage = baseCage

	// Precalcular geometría subpíxel float64 de ejes X/Y/Z, ticks orientados en 3D y marcador activo
	oxF, oyF, _, _ := projectLocal(0, 0, 0)
	xxF, xyF, _, _ := projectLocal(1, 0, 0)
	yxF, yyF, _, _ := projectLocal(0, 1, 0)
	zxF, zyF, _, _ := projectLocal(0, 1, 1)

	xTicks := 5
	if d.cols < 5 {
		xTicks = d.cols
	}
	yTicks := 5
	if d.filas < 5 {
		yTicks = d.filas
	}
	type tickSeg3D struct {
		x0, y0, x1, y1 float64
		vx, vy         float64
		idx            int
	}
	var zTickSegs [5]tickSeg3D
	for k := 0; k <= 4; k++ {
		t := float64(k) / 4.0
		px, py, _, _ := projectLocal(0, 1, t)
		zTickSegs[k] = tickSeg3D{x0: px - 6.0, y0: py, x1: px, y1: py, vx: -6.0, vy: 0, idx: k}
	}
	xTickSegs := make([]tickSeg3D, 0, xTicks)
	for k := 0; k < xTicks; k++ {
		idx := 0
		if xTicks > 1 {
			idx = k * (d.cols - 1) / (xTicks - 1)
		}
		u := float64(idx) / float64(d.cols-1)
		px, py, _, _ := projectLocal(u, 0, 0)
		ox2, oy2, _, _ := projectLocal(u, -0.08, 0)
		vx, vy := ox2-px, oy2-py
		if l := math.Hypot(vx, vy); l > 1e-4 {
			vx = vx / l * 6.5
			vy = vy / l * 6.5
		} else {
			vx, vy = 0, 6.5
		}
		xTickSegs = append(xTickSegs, tickSeg3D{x0: px, y0: py, x1: px + vx, y1: py + vy, vx: vx, vy: vy, idx: idx})
	}
	yTickSegs := make([]tickSeg3D, 0, yTicks)
	for k := 0; k < yTicks; k++ {
		idx := 0
		if yTicks > 1 {
			idx = k * (d.filas - 1) / (yTicks - 1)
		}
		v := float64(idx) / float64(d.filas-1)
		px, py, _, _ := projectLocal(0, v, 0)
		ox2, oy2, _, _ := projectLocal(-0.08, v, 0)
		vx, vy := ox2-px, oy2-py
		if l := math.Hypot(vx, vy); l > 1e-4 {
			vx = vx / l * 6.5
			vy = vy / l * 6.5
		} else {
			vx, vy = -6.5, 0
		}
		yTickSegs = append(yTickSegs, tickSeg3D{x0: px, y0: py, x1: px + vx, y1: py + vy, vx: vx, vy: vy, idx: idx})
	}

	hasSel3D := g.selRow >= 0 && g.selRow < d.filas && g.selCol >= 0 && g.selCol < d.cols
	var selFX, selFY, bxF, byF, gx0F, gy0F, gx1F, gy1F float64
	if hasSel3D {
		selFX = sxGrid[g.selRow][g.selCol]
		selFY = syGrid[g.selRow][g.selCol]
		uSel := float64(g.selCol) / float64(d.cols-1)
		vSel := float64(g.selRow) / float64(d.filas-1)
		bxF, byF, _, _ = projectLocal(uSel, vSel, 0)
		gx0F, gy0F, _, _ = projectLocal(0, vSel, 0)
		gx1F, gy1F, _, _ = projectLocal(uSel, 0, 0)
	}

	// 3. Renderizar con OpenGL si está activo (con fallback automático al motor propio Z-Buffer)
	usedGL := false
	if g.useOpenGL3D {
		usedGL = renderOpenGLSurface(hdc, vpX, vpY, vpW, vpH, tris, append(baseCage, wire...), ghost)
	}
	if !usedGL {
		th3 := currentTheme()
		g.eng3D.ensure(vpW, vpH)
		bgFallback := packBGRA(th3.Bg.r, th3.Bg.g, th3.Bg.b)
		if bg2D3DEnabled(g) {
			g.eng3D.clearWithBg(getWorkshopBg3D(vpW, vpH, th3.Bg), bgFallback)
		} else {
			g.eng3D.clear(bgFallback)
		}

		// Base del suelo 3D y paredes traseras de escala (u=0 y v=1) estilo MATLAB/WinOLS (SDF AA)
		for i := 0; i <= 4; i++ {
			t := float64(i) / 4.0
			x0, y0, z0, _ := projectLocal(0, t, 0)
			x1, y1, z1, _ := projectLocal(1, t, 0)
			g.eng3D.drawLineZAA(x0, y0, z0, x1, y1, z1, 1.05, 0x2A, 0x33, 0x45, 0.80, 0)
			ax0, ay0, az0, _ := projectLocal(t, 0, 0)
			ax1, ay1, az1, _ := projectLocal(t, 1, 0)
			g.eng3D.drawLineZAA(ax0, ay0, az0, ax1, ay1, az1, 1.05, 0x2A, 0x33, 0x45, 0.80, 0)
			if i > 0 {
				p1x, p1y, p1z, _ := projectLocal(0, 1, t)
				p2x, p2y, p2z, _ := projectLocal(1, 1, t)
				g.eng3D.drawLineZAA(p1x, p1y, p1z, p2x, p2y, p2z, 1.0, 0x25, 0x2D, 0x3E, 0.68, 0)
				q1x, q1y, q1z, _ := projectLocal(1, 0, t)
				q2x, q2y, q2z, _ := projectLocal(1, 1, t)
				g.eng3D.drawLineZAA(q1x, q1y, q1z, q2x, q2y, q2z, 1.0, 0x25, 0x2D, 0x3E, 0.68, 0)
			}
		}

		// Superficie suave con Z-Buffer + curvas de nivel (modos 0=Sólido+Malla, 1=Solo Sólido, 2=Wireframe)
		if g.mesh3DMode != 2 {
			for _, t := range tris {
				g.eng3D.rasterTri(t[0], t[1], t[2], true)
			}
			// Zócalo / paredes semitransparentes en los 4 bordes hacia Z=0 (3D Skirt)
			drawSkirtEdge := func(u0, v0, zn0, u1, v1, zn1 float64) {
				if zn0 <= 0.01 && zn1 <= 0.01 {
					return
				}
				tx0, ty0, tz0, _ := projectLocal(u0, v0, zn0)
				tx1, ty1, tz1, _ := projectLocal(u1, v1, zn1)
				bx0, by0, bz0, _ := projectLocal(u0, v0, 0)
				bx1, by1, bz1, _ := projectLocal(u1, v1, 0)
				vt0 := triVert{sx: tx0, sy: ty0, sz: tz0}
				vt1 := triVert{sx: tx1, sy: ty1, sz: tz1}
				vb0 := triVert{sx: bx0, sy: by0, sz: bz0}
				vb1 := triVert{sx: bx1, sy: by1, sz: bz1}
				g.eng3D.rasterTriAlpha(vt0, vt1, vb1, 0x1E, 0x29, 0x3B, 0.38)
				g.eng3D.rasterTriAlpha(vt0, vb1, vb0, 0x1E, 0x29, 0x3B, 0.38)
			}
			for c := 0; c < d.cols-1; c++ {
				u0 := float64(c) / float64(d.cols-1)
				u1 := float64(c+1) / float64(d.cols-1)
				drawSkirtEdge(u0, 0, znGrid[0][c], u1, 0, znGrid[0][c+1])
				drawSkirtEdge(u0, 1, znGrid[d.filas-1][c], u1, 1, znGrid[d.filas-1][c+1])
			}
			for r := 0; r < d.filas-1; r++ {
				v0 := float64(r) / float64(d.filas-1)
				v1 := float64(r+1) / float64(d.filas-1)
				drawSkirtEdge(0, v0, znGrid[r][0], 0, v1, znGrid[r+1][0])
				drawSkirtEdge(1, v0, znGrid[r][d.cols-1], 1, v1, znGrid[r+1][d.cols-1])
			}
		}
		// Wireframe subpíxel SDF anti-aliased con Z-bias (oculto en modo 1=Solo Sólido; brillante en modo 2=Wireframe)
		if g.mesh3DMode != 1 {
			wr, wg, wb, wa, wThick := uint8(0x0E), uint8(0x14), uint8(0x20), 0.44, 1.05
			if g.mesh3DMode == 2 {
				wr, wg, wb, wa, wThick = 0x38, 0xBD, 0xF8, 0.88, 1.25
			}
			for _, ln := range wire {
				g.eng3D.drawLineZAA(ln[0].sx, ln[0].sy, ln[0].sz, ln[1].sx, ln[1].sy, ln[1].sz, wThick, wr, wg, wb, wa, 0.010)
			}
		}
		// Resaltado completo de la selección sincronizada 2D/3D (rango rectangular 1D/2D o máscara condicional)
		if g.celdasSeleccionadasCount(d.filas, d.cols) > 1 {
			for r := 0; r < d.filas; r++ {
				for c := 0; c < d.cols; c++ {
					if !g.celdaEnSeleccion2D(r, c) {
						continue
					}
					a := litGrid[r][c]
					if c+1 < d.cols && g.celdaEnSeleccion2D(r, c+1) {
						b := litGrid[r][c+1]
						g.eng3D.drawLineZAA(a.sx, a.sy, a.sz, b.sx, b.sy, b.sz, 1.8, 0xFB, 0xBF, 0x24, 0.96, 0.022)
					}
					if r+1 < d.filas && g.celdaEnSeleccion2D(r+1, c) {
						b := litGrid[r+1][c]
						g.eng3D.drawLineZAA(a.sx, a.sy, a.sz, b.sx, b.sy, b.sz, 1.8, 0xFB, 0xBF, 0x24, 0.96, 0.022)
					}
					g.eng3D.drawCircleAA(a.sx, a.sy, 2.7, 0xFB, 0xBF, 0x24, 0.92)
				}
			}
		}
		// Malla fantasma Diff 3D (Original vs Modificado)
		for _, ln := range ghost {
			g.eng3D.drawLineZAA(ln[0].sx, ln[0].sy, ln[0].sz, ln[1].sx, ln[1].sy, ln[1].sz, 1.15, 0x38, 0xBD, 0xF8, 0.68, 0.016)
		}

		// Fase 5: Live Cell Tracing 3D (polilínea del rastro real del datalog + alertas de picado sobre la superficie 3D)
		if traceOv := g.obtenerOverlayCellTracing(d); traceOv != nil && len(traceOv.Trail) > 0 {
			for i := 1; i < len(traceOv.Trail); i++ {
				p0 := traceOv.Trail[i-1]
				p1 := traceOv.Trail[i]
				if p0.MapRow >= 0 && p0.MapRow < d.filas && p0.MapCol >= 0 && p0.MapCol < d.cols &&
					p1.MapRow >= 0 && p1.MapRow < d.filas && p1.MapCol >= 0 && p1.MapCol < d.cols {
					v0 := litGrid[p0.MapRow][p0.MapCol]
					v1 := litGrid[p1.MapRow][p1.MapCol]
					lr, lg, lb := uint8(0x22), uint8(0xD3), uint8(0xEE)
					if p1.HasKnock {
						lr, lg, lb = 0xFF, 0x3B, 0x30
					}
					g.eng3D.drawLineZAA(v0.sx, v0.sy, v0.sz, v1.sx, v1.sy, v1.sz, 1.8, lr, lg, lb, 0.94, 0.026)
				}
			}
			// Cruz/diamante brillante en el punto activo actual del cursor del datalog
			if traceOv.HasActive && traceOv.ActivePoint.MapRow < d.filas && traceOv.ActivePoint.MapCol < d.cols {
				av := litGrid[traceOv.ActivePoint.MapRow][traceOv.ActivePoint.MapCol]
				mr, mg, mb := uint8(0x67), uint8(0xE8), uint8(0xF9)
				if traceOv.ActivePoint.HasKnock {
					mr, mg, mb = 0xFF, 0x3B, 0x30
				}
				g.eng3D.drawLineZAA(av.sx-7, av.sy, av.sz, av.sx+7, av.sy, av.sz, 1.8, mr, mg, mb, 1.0, 0.032)
				g.eng3D.drawLineZAA(av.sx, av.sy-7, av.sz, av.sx, av.sy+7, av.sz, 1.8, mr, mg, mb, 1.0, 0.032)
			}
		}

		// Ejes principales de medición X/Y/Z + ticks + guías de celda + marcador en SDF subpíxel AA continuo
		// (halo oscuro sutil debajo + trazo luminoso uniforme de 2.1px con tapas redondeadas: cero dientes de sierra ni cortes al rotar)
		g.eng3D.drawLineAA(oxF, oyF, xxF, xyF, 3.8, 0x0A, 0x0E, 0x16, 0.55)
		g.eng3D.drawLineAA(oxF, oyF, yxF, yyF, 3.8, 0x0A, 0x0E, 0x16, 0.55)
		g.eng3D.drawLineAA(yxF, yyF, zxF, zyF, 3.8, 0x0A, 0x0E, 0x16, 0.55)

		for _, tk := range zTickSegs {
			g.eng3D.drawLineAA(tk.x0, tk.y0, tk.x1, tk.y1, 1.5, 0xF5, 0x9E, 0x0B, 0.92)
		}
		for _, tk := range xTickSegs {
			g.eng3D.drawLineAA(tk.x0, tk.y0, tk.x1, tk.y1, 1.5, 0x38, 0xBD, 0xF8, 0.92)
		}
		for _, tk := range yTickSegs {
			g.eng3D.drawLineAA(tk.x0, tk.y0, tk.x1, tk.y1, 1.5, 0x34, 0xD3, 0x99, 0.92)
		}

		g.eng3D.drawLineAA(oxF, oyF, xxF, xyF, 2.1, 0x38, 0xBD, 0xF8, 1.0) // Eje X (Columnas)
		g.eng3D.drawLineAA(oxF, oyF, yxF, yyF, 2.1, 0x34, 0xD3, 0x99, 1.0) // Eje Y (Filas)
		g.eng3D.drawLineAA(yxF, yyF, zxF, zyF, 2.1, 0xF5, 0x9E, 0x0B, 1.0) // Eje Z (Valor)

		if hasSel3D {
			// T7: Resaltar TODAS las celdas de la selección múltiple sobre la malla 3D
			selCells3D := g.celdasSeleccionadas2D()
			if len(selCells3D) > 1 {
				for _, rc := range selCells3D {
					sr, sc := rc[0], rc[1]
					if sr < 0 || sr >= d.filas || sc < 0 || sc >= d.cols {
						continue
					}
					pxS, pyS := sxGrid[sr][sc], syGrid[sr][sc]
					if sc+1 < d.cols && g.celdaEnSeleccion2D(sr, sc+1) {
						g.eng3D.drawLineAA(pxS, pyS, sxGrid[sr][sc+1], syGrid[sr][sc+1], 1.8, 0xFB, 0xBF, 0x24, 0.92)
					}
					if sr+1 < d.filas && g.celdaEnSeleccion2D(sr+1, sc) {
						g.eng3D.drawLineAA(pxS, pyS, sxGrid[sr+1][sc], syGrid[sr+1][sc], 1.8, 0xFB, 0xBF, 0x24, 0.92)
					}
					g.eng3D.drawCircleAA(pxS, pyS, 3.0, 0xFB, 0xBF, 0x24, 0.92)
				}
			}
			// Guías proyectadas en el suelo hacia Eje Y / Eje X + drop-line vertical + ancla y marcador circular AA
			g.eng3D.drawLineAA(bxF, byF, gx0F, gy0F, 1.25, 0x34, 0xD3, 0x99, 0.78)
			g.eng3D.drawLineAA(bxF, byF, gx1F, gy1F, 1.25, 0x38, 0xBD, 0xF8, 0.78)
			g.eng3D.drawLineAA(selFX, selFY, bxF, byF, 2.6, 0x0A, 0x0E, 0x16, 0.45)
			g.eng3D.drawLineAA(selFX, selFY, bxF, byF, 1.35, 0xFB, 0xBF, 0x24, 0.94)
			g.eng3D.drawCircleAA(bxF, byF, 3.2, 0xFB, 0xBF, 0x24, 0.95)
			g.eng3D.drawCircleAA(selFX, selFY, 5.2, 0xFB, 0xBF, 0x24, 1.0)
			g.eng3D.drawRingAA(selFX, selFY, 5.2, 1.8, 0x0D, 0x10, 0x16, 0.95)
		}

		// Resaltado interactivo del vértice 3D bajo el cursor (hover) para selección exacta al primer clic
		if g.hover3DOn && !g.drag3D && !g.drag3DBox && g.hover3DRow >= 0 && g.hover3DRow < d.filas && g.hover3DCol >= 0 && g.hover3DCol < d.cols {
			hx3 := sxGrid[g.hover3DRow][g.hover3DCol]
			hy3 := syGrid[g.hover3DRow][g.hover3DCol]
			g.eng3D.drawCircleAA(hx3, hy3, 7.5, 0x38, 0xBD, 0xF8, 0.28)
			g.eng3D.drawRingAA(hx3, hy3, 5.6, 1.5, 0x38, 0xBD, 0xF8, 0.96)
			g.eng3D.drawCircleAA(hx3, hy3, 2.2, 0xE0, 0xF2, 0xFE, 0.98)
		}

		// Vista previa en tiempo real del área y nodos dentro de la caja Ctrl+Arrastrar en 3D
		if g.drag3DBox {
			bx0, bx1 := g.drag3DBoxStartX, g.drag3DBoxCurX
			if bx1 < bx0 {
				bx0, bx1 = bx1, bx0
			}
			by0, by1 := g.drag3DBoxStartY, g.drag3DBoxCurY
			if by1 < by0 {
				by0, by1 = by1, by0
			}
			if bx1-bx0 > 3 && by1-by0 > 3 {
				// Relleno translúcido ámbar en el framebuffer local
				lx0 := maxInt(0, int(bx0-vpX))
				ly0 := maxInt(0, int(by0-vpY))
				lx1 := int(bx1 - vpX)
				if lx1 > vpW-1 {
					lx1 = vpW - 1
				}
				ly1 := int(by1 - vpY)
				if ly1 > vpH-1 {
					ly1 = vpH - 1
				}
				for py := ly0; py <= ly1; py++ {
					for px := lx0; px <= lx1; px++ {
						g.eng3D.blendPx(px, py, 0xFB, 0xBF, 0x24, 0.14)
					}
				}
				// Iluminar en vivo cada vértice que caerá dentro de la selección (coordenadas exactas de canvas)
				fx0, fx1, fy0, fy1 := float64(bx0), float64(bx1), float64(by0), float64(by1)
				for _, pv := range g.eng3D.pickVerts {
					if pv.x >= fx0 && pv.x <= fx1 && pv.y >= fy0 && pv.y <= fy1 {
						g.eng3D.drawCircleAA(pv.x-float64(vpX), pv.y-float64(vpY), 4.0, 0xFB, 0xBF, 0x24, 0.96)
						g.eng3D.drawRingAA(pv.x-float64(vpX), pv.y-float64(vpY), 4.2, 1.2, 0xFF, 0xFF, 0xFF, 0.90)
					}
				}
			}
		}

		// Blit robusto vía CreateDIBSection + BitBlt (con fallback automático SetDIBitsToDevice / StretchDIBits)
		g.eng3D.blitTo(hdc, vpX, vpY, vpW, vpH)
	}
	// Etiqueta flotante del vértice 3D bajo el cursor (hover)
	if g.hover3DOn && !g.drag3D && !g.drag3DBox && g.hover3DRow >= 0 && g.hover3DRow < d.filas && g.hover3DCol >= 0 && g.hover3DCol < d.cols {
		hx := int32(math.Round(sxGrid[g.hover3DRow][g.hover3DCol])) + vpX
		hy := int32(math.Round(syGrid[g.hover3DRow][g.hover3DCol])) + vpY
		hv := d.raw[g.hover3DRow][g.hover3DCol]
		if d.tieneCM && (g.viewPhys || (d.unidad != "" && d.unidad != "raw")) && g.hover3DRow < len(d.phys) && g.hover3DCol < len(d.phys[g.hover3DRow]) {
			hv = d.phys[g.hover3DRow][g.hover3DCol]
		}
		hLbl := fmt.Sprintf("[R%02d,C%02d] = %.2f", g.hover3DRow, g.hover3DCol, hv)
		if d.unidad != "" && d.unidad != "raw" {
			hLbl += " " + d.unidad
		}
		hw := medirAnchoTextoPx(hdc, g.fontMono, hLbl) + 14
		tx := hx + 12
		ty := hy - 26
		if tx+hw > vpX+int32(vpW)-4 {
			tx = hx - hw - 12
		}
		if tx < vpX+4 {
			tx = vpX + 4
		}
		if ty < vpY+4 {
			ty = hy + 12
		}
		fillSolidRect(hdc, tx, ty, tx+hw, ty+20, 0x0F, 0x17, 0x2A)
		frameSolidRect(hdc, tx, ty, tx+hw, ty+20, 0x38, 0xBD, 0xF8)
		drawTextAt(hdc, g.fontMono, hLbl, tx+6, ty, tx+hw-6, ty+20, 0xE0, 0xF2, 0xFE, gDTLeft|gDTVCenter|gDTSingleLine)
	}
	// T7: Rectángulo visual de selección de área mientras el usuario arrastra con Ctrl+Drag en 3D
	if g.drag3DBox {
		bx0, bx1 := g.drag3DBoxStartX, g.drag3DBoxCurX
		if bx1 < bx0 {
			bx0, bx1 = bx1, bx0
		}
		by0, by1 := g.drag3DBoxStartY, g.drag3DBoxCurY
		if by1 < by0 {
			by0, by1 = by1, by0
		}
		if bx1-bx0 > 3 && by1-by0 > 3 {
			frameSolidRect(hdc, bx0, by0, bx1, by1, 0xFB, 0xBF, 0x24)
			frameSolidRect(hdc, bx0+1, by0+1, bx1-1, by1-1, 0xF5, 0x9E, 0x0B)
		}
	}

	// 4. HUD nítido GDI encima: etiquetas de escala numérica X/Y/Z, tarjeta de datos y barra térmica
	ox, oy := int32(math.Round(oxF))+vpX, int32(math.Round(oyF))+vpY
	xx, xy := int32(math.Round(xxF))+vpX, int32(math.Round(xyF))+vpY
	yx, yy := int32(math.Round(yxF))+vpX, int32(math.Round(yyF))+vpY
	zx, zy := int32(math.Round(zxF))+vpX, int32(math.Round(zyF))+vpY
	if usedGL {
		// Fallback GDI únicamente cuando el motor OpenGL opcional estuvo activo
		drawLine(hdc, ox, oy, xx, xy, 2, 0x38, 0xBD, 0xF8)
		drawLine(hdc, ox, oy, yx, yy, 2, 0x34, 0xD3, 0x99)
		drawLine(hdc, yx, yy, zx, zy, 2, 0xF5, 0x9E, 0x0B)
	}

	// Helper para medir ancho exacto de texto en pantalla (cero recortes en HUD 3D)
	medirTxt := func(font syscall.Handle, txt string) int32 {
		if txt == "" {
			return 0
		}
		oldF, _, _ := fnSelectObject.Call(uintptr(hdc), uintptr(font))
		u16, _ := syscall.UTF16FromString(txt)
		var sz struct{ cx, cy int32 }
		if len(u16) > 1 {
			fnGetTextExtentPoint32.Call(uintptr(hdc), uintptr(unsafe.Pointer(&u16[0])), uintptr(len(u16)-1), uintptr(unsafe.Pointer(&sz)))
		}
		fnSelectObject.Call(uintptr(hdc), oldF)
		return sz.cx
	}
	usarPhysZ := d.tieneCM && (g.viewPhys || (d.unidad != "" && d.unidad != "raw"))
	fmtNum3D := func(v float64) string {
		if usarPhysZ && d.decimales > 0 {
			return fmt.Sprintf("%.*f", d.decimales, v)
		}
		av := math.Abs(v)
		if av >= 100 || (av >= 5 && math.Abs(v-math.Round(v)) < 0.05) {
			return fmt.Sprintf("%.0f", v)
		}
		if av >= 10 {
			return fmt.Sprintf("%.1f", v)
		}
		return fmt.Sprintf("%.2f", v)
	}
	zMinDisp, zMaxDisp := d.minV, d.maxV
	if usarPhysZ && d.maxPhys > d.minPhys {
		zMinDisp, zMaxDisp = d.minPhys, d.maxPhys
	}
	zSpanDisp := zMaxDisp - zMinDisp
	if math.Abs(zSpanDisp) < 1e-9 {
		zSpanDisp = 1
	}

	// Valores numéricos de escala Z (0%, 25%, 50%, 75%, 100%) con anti-apiñamiento en ángulos casi cenitales
	zAxisPixLen := math.Hypot(zxF-yxF, zyF-yyF)
	var lastZTickY int32 = -9999
	for k := 0; k <= 4; k++ {
		if zAxisPixLen < 58 && k != 0 && k != 4 {
			continue
		}
		if zAxisPixLen < 92 && (k == 1 || k == 3) {
			continue
		}
		t := float64(k) / 4.0
		tk := zTickSegs[k]
		tx := int32(math.Round(tk.x1)) + vpX
		ty := int32(math.Round(tk.y1)) + vpY
		if usedGL {
			drawLine(hdc, tx-6, ty, tx, ty, 1, 0xF5, 0x9E, 0x0B)
		}
		yOff := int32(0)
		if k == 0 {
			yOff = -7 // Evita colisión con el último tick del eje Y en el vértice (0,1,0)
		}
		curY := ty + yOff
		if k != 0 && k != 4 && math.Abs(float64(curY-lastZTickY)) < 15 {
			continue
		}
		lastZTickY = curY
		zv := zMinDisp + zSpanDisp*t
		lblZTick := fmtNum3D(zv)
		tw := medirTxt(g.fontMono, lblZTick) + 6
		lx1 := tx - 8 - tw
		if lx1 < 4 {
			lx1 = 4
		}
		drawTextAt(hdc, g.fontMono, lblZTick, lx1, curY-8, tx-8, curY+8, 0xFB, 0xBF, 0x24, gDTRight|gDTVCenter|gDTSingleLine)
	}
	zTitle := "Z: raw"
	if d.unidad != "" {
		zTitle = "Z: " + d.unidad
	}
	zTw := medirTxt(g.fontMono, zTitle) + 12
	ztX1 := zx - zTw/2
	if ztX1 < 6 {
		ztX1 = 6
	}
	ztY1 := zy - 24
	if ztY1 < 58 {
		ztY1 = 58
	}
	fillSolidRect(hdc, ztX1, ztY1, ztX1+zTw, ztY1+17, 0x15, 0x1A, 0x24)
	frameSolidRect(hdc, ztX1, ztY1, ztX1+zTw, ztY1+17, 0x92, 0x62, 0x0E)
	drawTextAt(hdc, g.fontMono, zTitle, ztX1+4, ztY1, ztX1+zTw-4, ztY1+17, 0xFB, 0xBF, 0x24, gDTCenter|gDTVCenter|gDTSingleLine)

	// Etiquetas numéricas distribuidas a lo largo del eje X (valores reales si existen, sino C0..Cmax)
	var xTickBoxes []gRect
	for _, seg := range xTickSegs {
		px := int32(math.Round(seg.x0)) + vpX
		py := int32(math.Round(seg.y0)) + vpY
		ex := int32(math.Round(seg.x1)) + vpX
		ey := int32(math.Round(seg.y1)) + vpY
		if usedGL {
			drawLine(hdc, px, py, ex, ey, 1, 0x38, 0xBD, 0xF8)
		}
		tk := fmt.Sprintf("C%d", seg.idx)
		if d.tieneAxisX && seg.idx < len(d.axisX) {
			tk = fmtNum3D(d.axisX[seg.idx])
		}
		tw := medirTxt(g.fontMono, tk) + 6
		lx1 := ex - tw/2
		if lx1 < 6 {
			lx1 = 6
		}
		if lx1+tw > legX-8 {
			lx1 = legX - 8 - tw
		}
		tyTop := ey + 2
		if seg.vy < 0 {
			tyTop = ey - 16
		}
		tb := gRect{Left: lx1, Top: tyTop, Right: lx1 + tw, Bottom: tyTop + 14}
		xTickBoxes = append(xTickBoxes, tb)
		drawTextAt(hdc, g.fontMono, tk, tb.Left, tb.Top, tb.Right, tb.Bottom, 0x93, 0xC5, 0xFD, gDTCenter|gDTVCenter|gDTSingleLine)
	}
	// Título del eje X siempre proyectado hacia el EXTERIOR del suelo 3D (sin invadir la superficie al rotar 360°)
	lblAxisX := fmt.Sprintf("X: Cols (C0..C%d)", d.cols-1)
	if d.axisXLabel != "" {
		lblAxisX = "X: " + d.axisXLabel
	}
	mxXF, myXF, _, _ := projectLocal(0.52, 0, 0)
	oxXF, oyXF, _, _ := projectLocal(0.52, -0.16, 0)
	nvxX, nvyX := oxXF-mxXF, oyXF-myXF
	if l := math.Hypot(nvxX, nvyX); l > 1e-4 {
		nvxX, nvyX = nvxX/l, nvyX/l
	} else {
		nvxX, nvyX = 0, 1
	}
	xTw := medirTxt(g.fontMono, lblAxisX) + 12
	xCenterF := mxXF + float64(vpX) + nvxX*38.0
	yCenterXF := myXF + float64(vpY) + nvyX*34.0
	xL := int32(math.Round(xCenterF)) - xTw/2
	if xL < 6 {
		xL = 6
	}
	if xL+xTw > legX-8 {
		xL = legX - 8 - xTw
	}
	xTop := int32(math.Round(yCenterXF)) - 9
	if xTop < 58 {
		xTop = 58
	}
	if xTop > h-42 {
		xTop = h - 42
	}
	fillSolidRect(hdc, xL, xTop, xL+xTw, xTop+18, 0x10, 0x16, 0x22)
	drawTextAt(hdc, g.fontMono, lblAxisX, xL+4, xTop, xL+xTw-4, xTop+18, 0x38, 0xBD, 0xF8, gDTCenter|gDTVCenter|gDTSingleLine)

	// Etiquetas numéricas distribuidas a lo largo del eje Y (valores reales si existen, sino R0..Rmax)
	var yTickBoxes []gRect
	for k, seg := range yTickSegs {
		px := int32(math.Round(seg.x0)) + vpX
		py := int32(math.Round(seg.y0)) + vpY
		ex := int32(math.Round(seg.x1)) + vpX
		ey := int32(math.Round(seg.y1)) + vpY
		if usedGL {
			drawLine(hdc, px, py, ex, ey, 1, 0x34, 0xD3, 0x99)
		}
		tk := fmt.Sprintf("R%d", seg.idx)
		if d.tieneAxisY && seg.idx < len(d.axisY) {
			tk = fmtNum3D(d.axisY[seg.idx])
		}
		tw := medirTxt(g.fontMono, tk) + 6
		yShift := int32(0)
		if k == len(yTickSegs)-1 {
			yShift = 6 // Separación limpia del tick inferior del eje Z
		}
		if seg.vx <= 0 {
			lx1 := ex - 2 - tw
			if lx1 < 4 {
				lx1 = 4
			}
			tb := gRect{Left: lx1, Top: ey - 7 + yShift, Right: ex - 2, Bottom: ey + 7 + yShift}
			yTickBoxes = append(yTickBoxes, tb)
			drawTextAt(hdc, g.fontMono, tk, tb.Left, tb.Top, tb.Right, tb.Bottom, 0x86, 0xEF, 0xAC, gDTRight|gDTVCenter|gDTSingleLine)
		} else {
			lx1 := ex + 2
			lx2 := lx1 + tw
			if lx2 > legX-8 {
				lx2 = legX - 8
				lx1 = lx2 - tw
			}
			tb := gRect{Left: lx1, Top: ey - 7 + yShift, Right: lx2, Bottom: ey + 7 + yShift}
			yTickBoxes = append(yTickBoxes, tb)
			drawTextAt(hdc, g.fontMono, tk, tb.Left, tb.Top, tb.Right, tb.Bottom, 0x86, 0xEF, 0xAC, gDTLeft|gDTVCenter|gDTSingleLine)
		}
	}
	// Título del eje Y siempre proyectado hacia el EXTERIOR del suelo 3D y libre de colisión con ticks/título X
	lblAxisY := fmt.Sprintf("Y Axis (R0..R%d)", d.filas-1)
	if d.axisYLabel != "" {
		lblAxisY = "Y: " + d.axisYLabel
	}
	mxYF, myYF, _, _ := projectLocal(0, 0.52, 0)
	oxYF, oyYF, _, _ := projectLocal(-0.16, 0.52, 0)
	nvxY, nvyY := oxYF-mxYF, oyYF-myYF
	if l := math.Hypot(nvxY, nvyY); l > 1e-4 {
		nvxY, nvyY = nvxY/l, nvyY/l
	} else {
		nvxY, nvyY = -1, 0.4
	}
	yTw := medirTxt(g.fontMono, lblAxisY) + 12
	var yL int32
	if nvxY <= 0 {
		yL = int32(math.Round(mxYF+float64(vpX)+nvxY*34.0)) - yTw
	} else {
		yL = int32(math.Round(mxYF + float64(vpX) + nvxY*34.0))
	}
	if yL < 6 {
		yL = 6
	}
	if yL+yTw > legX-8 {
		yL = legX - 8 - yTw
	}
	yTop := int32(math.Round(myYF+float64(vpY)+nvyY*34.0)) - 9
	if yTop < 58 {
		yTop = 58
	}
	if yTop > h-42 {
		yTop = h - 42
	}
	// Evitar matemáticamente cualquier solapamiento con los ticks o el título del eje X/Y
	rectsCollide := func(a, b gRect) bool {
		return a.Left < b.Right+4 && a.Right+4 > b.Left && a.Top < b.Bottom+2 && a.Bottom+2 > b.Top
	}
	for iter := 0; iter < 6; iter++ {
		yBox := gRect{Left: yL, Top: yTop, Right: yL + yTw, Bottom: yTop + 18}
		hit := rectsCollide(yBox, gRect{Left: xL, Top: xTop, Right: xL + xTw, Bottom: xTop + 18})
		if !hit {
			for _, tb := range xTickBoxes {
				if rectsCollide(yBox, tb) {
					hit = true
					break
				}
			}
		}
		if !hit {
			for _, tb := range yTickBoxes {
				if rectsCollide(yBox, tb) {
					hit = true
					break
				}
			}
		}
		if !hit {
			break
		}
		if nvyY >= 0 && yTop+20 <= h-42 {
			yTop += 20
		} else if yTop-20 >= 58 {
			yTop -= 20
		} else {
			break
		}
	}
	fillSolidRect(hdc, yL, yTop, yL+yTw, yTop+18, 0x10, 0x16, 0x22)
	drawTextAt(hdc, g.fontMono, lblAxisY, yL+4, yTop, yL+yTw-4, yTop+18, 0x34, 0xD3, 0x99, gDTCenter|gDTVCenter|gDTSingleLine)

	// Subcabecera de telemetría 3D
	th3 := currentTheme()
	fillSolidRect(hdc, 1, 31, w-1, 54, th3.Panel.r, th3.Panel.g, th3.Panel.b)
	drawLine(hdc, 1, 54, w-1, 54, 1, th3.Border.r, th3.Border.g, th3.Border.b)
	yawDeg := int(math.Round(g.rot3DYaw * 180.0 / math.Pi))
	pitchDeg := int(math.Round(g.rot3DPitch * 180.0 / math.Pi))
	motorTag := "SW Z-Buf"
	if usedGL {
		_, _, rend, _ := detectarOpenGL()
		if len(rend) > 18 {
			rend = rend[:18]
		}
		motorTag = "OpenGL (" + rend + ")"
	}
	diffTag := ""
	if hasDiff3D {
		diffTag = " | Diff3D:ON"
	}
	selVal := d.raw[g.selRow][g.selCol]
	selDisp := selVal
	if usarPhysZ && len(d.phys) > g.selRow && len(d.phys[g.selRow]) > g.selCol {
		selDisp = d.phys[g.selRow][g.selCol]
	}
	unitSuffix := ""
	if d.unidad != "" && d.unidad != "raw" {
		unitSuffix = " " + d.unidad
	}
	fuelTag := ""
	if d.combustible != "" {
		fuelTag = " [" + d.combustible + "]"
	}
	drawTextAt(hdc, g.fontMono,
		fmt.Sprintf("%s: %s..%s%s%s | Sel [%d,%d]=%s%s | Yaw %d° Pitch %d° | %s%s",
			tr("hud_scale_z", "Escala Z"), fmtNum3D(zMinDisp), fmtNum3D(zMaxDisp), unitSuffix, fuelTag,
			g.selRow, g.selCol, fmtNum3D(selDisp), unitSuffix, yawDeg, pitchDeg, motorTag, diffTag),
		12, 31, w-12, 54, th3.Text.r, th3.Text.g, th3.Text.b, gDTLeft|gDTVCenter|gDTSingleLine|0x00008000)

	// Tarjeta HUD de datos del mapa, ECU y celda seleccionada (ancho dinámico, sin recorte)
	hudX1, hudY1 := int32(10), int32(62)
	hudH := int32(66)
	if d.ecuResumen != "" {
		hudH = 84
	}
	line1 := fmt.Sprintf("%s (%dx%d)  0x%X", d.nombre, d.filas, d.cols, d.dir)
	xCoord := fmt.Sprintf("C%d", g.selCol)
	if d.tieneAxisX && g.selCol < len(d.axisX) {
		xCoord = fmtNum3D(d.axisX[g.selCol])
	}
	yCoord := fmt.Sprintf("R%d", g.selRow)
	if d.tieneAxisY && g.selRow < len(d.axisY) {
		yCoord = fmtNum3D(d.axisY[g.selRow])
	}
	line2 := fmt.Sprintf("X=%s  Y=%s  ->  Z=%s%s", xCoord, yCoord, fmtNum3D(selDisp), unitSuffix)
	line3 := fmt.Sprintf("Min: %s  |  Max: %s%s  (%s)", fmtNum3D(zMinDisp), fmtNum3D(zMaxDisp), unitSuffix, d.tipo)
	if len(d.orig) > g.selRow && len(d.orig[g.selRow]) > g.selCol {
		ov := d.orig[g.selRow][g.selCol]
		if math.Abs(selVal-ov) > 1e-9 {
			line3 = fmt.Sprintf("Orig: %.0f -> Mod: %.0f (Δ %+.0f)", ov, selVal, selVal-ov)
		}
	}
	ecuLine := ""
	if d.ecuResumen != "" {
		ecuLine = "ECU: " + d.ecuResumen
	}
	hudW := int32(280)
	for _, s := range []string{line1, line2, line3, ecuLine} {
		if mw := medirTxt(g.fontMono, s) + 20; mw > hudW {
			hudW = mw
		}
	}
	if maxHudW := legX - 24; hudW > maxHudW {
		hudW = maxHudW
	}
	hudX2, hudY2 := hudX1+hudW, hudY1+hudH
	// En paneles compactos (p.ej. Tri-View h < 340), omitir la tarjeta HUD redundante para despejar la superficie 3D
	if h >= 340 && hudX2 < legX-6 && hudY2 < h-40 {
		fillSolidRect(hdc, hudX1, hudY1, hudX2, hudY2, th3.Panel.r, th3.Panel.g, th3.Panel.b)
		frameSolidRect(hdc, hudX1, hudY1, hudX2, hudY2, th3.Border.r, th3.Border.g, th3.Border.b)
		drawTextAt(hdc, g.fontMono, line1, hudX1+8, hudY1+4, hudX2-6, hudY1+22, 0x7D, 0xD3, 0xFC, gDTLeft|gDTVCenter|gDTSingleLine)
		drawTextAt(hdc, g.fontMono, line2, hudX1+8, hudY1+22, hudX2-6, hudY1+40, 0xFB, 0xBF, 0x24, gDTLeft|gDTVCenter|gDTSingleLine)
		drawTextAt(hdc, g.fontMono, line3, hudX1+8, hudY1+40, hudX2-6, hudY1+58, 0x94, 0xA3, 0xB8, gDTLeft|gDTVCenter|gDTSingleLine)
		if ecuLine != "" {
			drawTextAt(hdc, g.fontMono, ecuLine, hudX1+8, hudY1+58, hudX2-6, hudY1+76, 0x34, 0xD3, 0x99, gDTLeft|gDTVCenter|gDTSingleLine)
		}
	}

	// Etiqueta flotante de la celda seleccionada (guías, drop-line y marcador circular AA ya renderizados en eng3D; fallback GDI solo si OpenGL)
	if hasSel3D {
		selX := int32(math.Round(selFX)) + vpX
		selY := int32(math.Round(selFY)) + vpY
		if usedGL {
			bx, by := int32(math.Round(bxF))+vpX, int32(math.Round(byF))+vpY
			gx0, gy0 := int32(math.Round(gx0F))+vpX, int32(math.Round(gy0F))+vpY
			gx1, gy1 := int32(math.Round(gx1F))+vpX, int32(math.Round(gy1F))+vpY
			drawLine(hdc, bx, by, gx0, gy0, 1, 0x34, 0xD3, 0x99)
			drawLine(hdc, bx, by, gx1, gy1, 1, 0x38, 0xBD, 0xF8)
			fillSolidRect(hdc, bx-3, by-3, bx+4, by+4, 0xFB, 0xBF, 0x24)
			drawLine(hdc, selX, selY, bx, by, 1, 0xFB, 0xBF, 0x24)
			brSel, _, _ := fnCreateSolidBrush.Call(uintptr(0xFB | (0xBF << 8) | (0x24 << 16)))
			penSel, _, _ := fnCreatePen.Call(gPSSolid, 2, uintptr(0x0D | (0x10 << 8) | (0x16 << 16)))
			oldB, _, _ := fnSelectObject.Call(uintptr(hdc), brSel)
			oldP, _, _ := fnSelectObject.Call(uintptr(hdc), penSel)
			fnEllipse.Call(uintptr(hdc), uintptr(selX-5), uintptr(selY-5), uintptr(selX+5), uintptr(selY+5))
			fnSelectObject.Call(uintptr(hdc), oldB)
			fnSelectObject.Call(uintptr(hdc), oldP)
			fnDeleteObject.Call(brSel)
			fnDeleteObject.Call(penSel)
		}
		// Etiqueta flotante con coordenadas reales + valor + unidad (ancho dinámico, sin recorte ni solape con eje X)
		var tag string
		if d.tieneAxisX && d.tieneAxisY && g.selCol < len(d.axisX) && g.selRow < len(d.axisY) {
			tag = fmt.Sprintf("X:%s Y:%s = %s%s", fmtNum3D(d.axisX[g.selCol]), fmtNum3D(d.axisY[g.selRow]), fmtNum3D(selDisp), unitSuffix)
		} else {
			tag = fmt.Sprintf("[%s%d,C%d] = %s%s", tr("row_abbr", "F"), g.selRow, g.selCol, fmtNum3D(selDisp), unitSuffix)
		}
		tagW := medirTxt(g.fontMono, tag) + 14
		tx1, ty1 := selX+12, selY-38
		tx2, ty2 := tx1+tagW, ty1+19
		if tx2 > legX-6 {
			tx1 = selX - tagW - 12
			tx2 = selX - 12
		}
		if tx1 < 6 {
			tx1 = 6
			tx2 = 6 + tagW
		}
		// Evitar matemáticamente cualquier solapamiento con el título Z y el título/ticks del eje X
		if tx2 > ztX1-4 && tx1 < ztX1+zTw+4 && ty2 > ztY1-2 && ty1 < ztY1+19 {
			if ztX1+zTw+8+tagW <= legX-6 {
				tx1 = ztX1 + zTw + 8
				tx2 = tx1 + tagW
			} else {
				ty1 = ztY1 + 21
				ty2 = ty1 + 19
			}
		}
		if tx2 > xL-6 && tx1 < xL+xTw+6 && ty2 > xTop-24 && ty1 < xTop+22 {
			ty2 = xTop - 26
			ty1 = ty2 - 19
		}
		if ty2 > h-56 {
			ty2 = h - 56
			ty1 = ty2 - 19
		}
		if ty1 < 58 {
			ty1 = 58
			ty2 = ty1 + 19
		}
		fillSolidRect(hdc, tx1, ty1, tx2, ty2, 0x0F, 0x17, 0x2A)
		frameSolidRect(hdc, tx1, ty1, tx2, ty2, 0xFB, 0xBF, 0x24)
		drawTextAt(hdc, g.fontMono, tag, tx1+4, ty1, tx2-4, ty2, 0xFB, 0xBF, 0x24, gDTCenter|gDTVCenter|gDTSingleLine)
	}

	// Leyenda térmica vertical a la derecha con 5 marcas numéricas + unidad (ancho dinámico calculado arriba)
	legTop := int32(84)
	legBot := h - 38
	if legBot > legTop+40 {
		if d.unidad != "" {
			drawTextAt(hdc, g.fontMono, d.unidad, legX-6, legTop-24, w-3, legTop-8, 0x7D, 0xD3, 0xFC, gDTCenter|gDTVCenter|gDTSingleLine)
		}
		steps := 28
		stepH := float64(legBot-legTop) / float64(steps)
		for i := 0; i < steps; i++ {
			t := 1.0 - float64(i)/float64(steps-1)
			r, g2, b := colorMapaCalor(t)
			y0 := legTop + int32(float64(i)*stepH)
			y1 := legTop + int32(float64(i+1)*stepH) + 1
			fillSolidRect(hdc, legX, y0, legX+14, y1, r, g2, b)
		}
		frameSolidRect(hdc, legX, legTop, legX+14, legBot, th3.Border.r, th3.Border.g, th3.Border.b)
		for k := 0; k <= 4; k++ {
			t := 1.0 - float64(k)/4.0
			ly := legTop + int32(float64(legBot-legTop)*float64(k)/4.0)
			zv := zMinDisp + zSpanDisp*t
			drawLine(hdc, legX+14, ly, legX+17, ly, 1, th3.Muted.r, th3.Muted.g, th3.Muted.b)
			drawTextAt(hdc, g.fontMono, fmtNum3D(zv), legX+19, ly-8, w-3, ly+8, th3.Text.r, th3.Text.g, th3.Text.b, gDTLeft|gDTVCenter|gDTSingleLine)
		}
	}

	drawTextAt(hdc, g.fontUI, tr("hud_3d_hint_pro", "Click: select | Ctrl+Drag: select area | Shift+Drag / +/- / Enter: edit Z | Drag: orbit | Wheel: zoom"),
		10, h-24, w-10, h-4, th3.Muted.r, th3.Muted.g, th3.Muted.b, gDTLeft|gDTVCenter|gDTSingleLine|0x00008000)
}
