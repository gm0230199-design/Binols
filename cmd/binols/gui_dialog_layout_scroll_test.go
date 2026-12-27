//go:build windows

package main

import "testing"

func TestClampScrollPos(t *testing.T) {
	cases := []struct {
		pos, vis, total, want int
	}{
		{0, 10, 5, 0},
		{3, 10, 10, 0},
		{-5, 8, 64, 0},
		{0, 8, 64, 0},
		{20, 8, 64, 20},
		{56, 8, 64, 56},
		{99, 8, 64, 56},
		{5, 0, 64, 0},
	}
	for _, tc := range cases {
		if got := clampScrollPos(tc.pos, tc.vis, tc.total); got != tc.want {
			t.Errorf("clampScrollPos(%d, %d, %d) = %d, want %d", tc.pos, tc.vis, tc.total, got, tc.want)
		}
	}
}

func TestDarkVScrollBarThumbAndDrag(t *testing.T) {
	var sb darkVScrollBar

	// No scrollbar needed when total <= vis
	if _, _, ok := sb.calcThumb(100, 300, 0, 10, 8); ok {
		t.Fatalf("expected ok=false when total <= vis")
	}

	// Top position (0 of 64, vis=8)
	y1, y2, ok := sb.calcThumb(100, 300, 0, 8, 64)
	if !ok {
		t.Fatalf("expected ok=true when total > vis")
	}
	if y1 != 102 {
		t.Errorf("top thumb y1 = %d, want 102", y1)
	}
	if y2-y1 < 24 {
		t.Errorf("thumb height = %d, want >= 24", y2-y1)
	}

	// Bottom position (56 of 64, vis=8)
	by1, by2, ok := sb.calcThumb(100, 300, 56, 8, 64)
	if !ok {
		t.Fatalf("expected ok=true at bottom")
	}
	if by2 != 298 {
		t.Errorf("bottom thumb y2 = %d, want 298", by2)
	}
	if by1 >= by2 {
		t.Errorf("invalid bottom thumb [%d..%d]", by1, by2)
	}

	// Setup cached geometry as Draw() would
	sb.visible = true
	sb.rect = gRect{Left: 580, Top: 100, Right: 594, Bottom: 300}
	sb.thumbY1 = y1
	sb.thumbY2 = y2
	sb.pos = 0
	sb.vis = 8
	sb.total = 64

	// Click outside scrollbar should not be handled
	if handled, _ := sb.OnLButtonDown(0, 200, 150); handled {
		t.Errorf("expected click outside scrollbar not handled")
	}

	// Click on track near bottom should jump near maxScroll (56)
	handled, pos := sb.OnLButtonDown(0, 586, 290)
	if !handled {
		t.Fatalf("expected track click handled")
	}
	if pos < 45 || pos > 56 {
		t.Errorf("track click near bottom gave pos=%d, want in [45..56]", pos)
	}

	// Drag to top should clamp to 0
	handled, pos = sb.OnMouseMove(0)
	if !handled || pos != 0 {
		t.Errorf("drag to top: handled=%v pos=%d, want true, 0", handled, pos)
	}
	// Drag past bottom should clamp to 56
	handled, pos = sb.OnMouseMove(900)
	if !handled || pos != 56 {
		t.Errorf("drag past bottom: handled=%v pos=%d, want true, 56", handled, pos)
	}
	sb.dragging = false

	// Wheel down / up clamping
	changed, next := sb.OnWheel(0, -120, 3)
	if !changed || next != 3 {
		t.Errorf("wheel down from 0: changed=%v next=%d, want true, 3", changed, next)
	}
	changed, next = sb.OnWheel(55, -120, 3)
	if !changed || next != 56 {
		t.Errorf("wheel down near bottom: changed=%v next=%d, want true, 56", changed, next)
	}
	changed, next = sb.OnWheel(0, 120, 3)
	if changed || next != 0 {
		t.Errorf("wheel up at top: changed=%v next=%d, want false, 0", changed, next)
	}
}

func TestDarkPopupScrollHitTestAndEnsureVisible(t *testing.T) {
	items := make([]darkMenuItem, 40)
	tops := make([]int32, 40)
	lefts := make([]int32, 40)
	hs := make([]int32, 40)
	y := int32(darkPopPadY)
	for i := range items {
		items[i] = darkMenuItem{id: uintptr(1000 + i), label: "Item"}
		lefts[i] = 0
		tops[i] = y
		hs[i] = darkPopItemH
		y += darkPopItemH
	}
	st := &darkPopupState{
		items:     items,
		itemLefts: lefts,
		itemTops:  tops,
		itemHs:    hs,
		cols:      1,
		colW:      240,
		width:     254, // 240 + 14 scrollbar
		height:    300,
		contentH:  y + darkPopPadY,
	}
	if !st.hasVScroll() {
		t.Fatalf("expected popup with 40 items and height=300 to require vertical scroll")
	}

	// Hit-test inside scrollbar strip returns -1
	if idx := st.hitTest(248, 50); idx != -1 {
		t.Errorf("hitTest on scrollbar strip = %d, want -1", idx)
	}
	// Hit-test item 0 at scrollY=0
	if idx := st.hitTest(40, darkPopPadY+5); idx != 0 {
		t.Errorf("hitTest top at scrollY=0 = %d, want 0", idx)
	}
	// Scroll down by 5 items (5 * 30 = 150px) -> top visible becomes item 5
	st.scrollY = 5 * darkPopItemH
	if idx := st.hitTest(40, darkPopPadY+5); idx != 5 {
		t.Errorf("hitTest top at scrollY=150 = %d, want 5", idx)
	}
	// ensureItemVisible for last item scrolls to bottom
	st.ensureItemVisible(39)
	if st.scrollY != int(st.contentH-st.height) {
		t.Errorf("ensureItemVisible(39): scrollY=%d, want %d", st.scrollY, int(st.contentH-st.height))
	}
	// ensureItemVisible for first item scrolls back to 0
	st.ensureItemVisible(0)
	if st.scrollY != 0 {
		t.Errorf("ensureItemVisible(0): scrollY=%d, want 0", st.scrollY)
	}
}

func TestAjustarTamanoVentanaCliente(t *testing.T) {
	w, h := ajustarTamanoVentanaCliente(620, 444, gWSOverlappedWindow|gWSVisible, 0)
	if w < 620 || h < 444 {
		t.Fatalf("ajustarTamanoVentanaCliente(620, 444) = (%d, %d), expected >= client size", w, h)
	}
	if w-620 > 64 || h-444 > 96 {
		t.Fatalf("ajustarTamanoVentanaCliente(620, 444) = (%d, %d), unexpectedly huge chrome delta", w, h)
	}
}
