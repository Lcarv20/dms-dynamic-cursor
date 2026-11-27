package template

import (
	"bytes"
	"encoding/binary"
	"math"
	"testing"

	"dms-dynamic-cursor/pkg/xcursor"
)

// testImage is an un-premultiplied RGBA frame.
type testImage struct {
	w, h int
	px   []byte
}

func blank(w, h int) testImage {
	return testImage{w, h, make([]byte, w*h*4)}
}

func (im testImage) set(x, y int, colour [4]int) {
	copy(im.px[(y*im.w+x)*4:(y*im.w+x)*4+4], []byte{byte(colour[0]), byte(colour[1]), byte(colour[2]), byte(colour[3])})
}

// stored returns the premultiplied BGRA bytes the buffer holds for a pixel.
func stored(data []byte, x, y int) []byte {
	var img xcursor.Image
	_ = xcursor.ForEachImage(data, func(i xcursor.Image) error { img = i; return nil })
	return img.Pixels[(y*int(img.Width)+x)*4 : (y*int(img.Width)+x)*4+4]
}

func neutral(v, a byte) []byte { return []byte{v, v, v, a} }

// encode assembles an Xcursor buffer the way the real template is laid out.
func encode(images ...testImage) []byte {
	chunks := make([][]byte, len(images))
	for i, im := range images {
		c := make([]byte, 36+len(im.px))
		binary.LittleEndian.PutUint32(c[0:], 36)
		binary.LittleEndian.PutUint32(c[4:], xcursor.ChunkImage)
		binary.LittleEndian.PutUint32(c[8:], uint32(im.w))
		binary.LittleEndian.PutUint32(c[12:], 1)
		binary.LittleEndian.PutUint32(c[16:], uint32(im.w))
		binary.LittleEndian.PutUint32(c[20:], uint32(im.h))
		for p := 0; p < len(im.px); p += 4 {
			r, g, b, a := uint32(im.px[p]), uint32(im.px[p+1]), uint32(im.px[p+2]), uint32(im.px[p+3])
			c[36+p], c[36+p+1], c[36+p+2], c[36+p+3] = byte(b*a/255), byte(g*a/255), byte(r*a/255), byte(a)
		}
		chunks[i] = c
	}

	out := make([]byte, 16+12*len(chunks))
	binary.LittleEndian.PutUint32(out[0:], xcursor.XcursorMagic)
	binary.LittleEndian.PutUint32(out[4:], 16)
	binary.LittleEndian.PutUint32(out[8:], 0x10000)
	binary.LittleEndian.PutUint32(out[12:], uint32(len(chunks)))
	pos := len(out)
	for i, c := range chunks {
		toc := out[16+12*i:]
		binary.LittleEndian.PutUint32(toc, xcursor.ChunkImage)
		binary.LittleEndian.PutUint32(toc[4:], uint32(images[i].w))
		binary.LittleEndian.PutUint32(toc[8:], uint32(pos))
		pos += len(c)
	}
	for _, c := range chunks {
		out = append(out, c...)
	}
	return out
}

// badge draws the badge design of the source theme: a disc with a cross on it,
// surrounded by a ring, next to a host shape made of a black fill with a white
// outline. edge is the colour of one antialiased pixel between disc and ring.
func badge(disc, glyph, edge [4]int) testImage {
	const n = 16
	im := blank(n, n)
	for y := 0; y < n; y++ {
		for x := 0; x < n; x++ {
			d := math.Hypot(float64(x-9), float64(y-6))
			switch {
			case d <= 5.5:
				im.set(x, y, disc)
			case d <= 7:
				im.set(x, y, [4]int{255, 255, 255, 255})
			}
			if (y == 6 || x == 9) && d <= 3.5 {
				im.set(x, y, glyph)
			}
		}
	}
	im.set(9, 11, edge)
	for y := 9; y < n; y++ {
		im.set(0, y, [4]int{0, 0, 0, 255})
		im.set(1, y, [4]int{0, 0, 0, 255})
		im.set(2, y, [4]int{255, 255, 255, 255})
	}
	return im
}

func assertPixel(t *testing.T, data []byte, x, y int, want []byte, what string) {
	t.Helper()
	if got := stored(data, x, y); !bytes.Equal(got, want) {
		t.Errorf("%s (%d,%d): stored %v, want %v", what, x, y, got, want)
	}
}

func assertNoColour(t *testing.T, data []byte) {
	t.Helper()
	if n := xcursor.CountChromatic(data); n != 0 {
		t.Errorf("%d coloured pixels left", n)
	}
}

func TestRoleFor(t *testing.T) {
	for name, want := range map[string]Role{
		"crossed_circle":  RoleBadge,
		"dnd-link":        RoleBadge,
		"top_left_corner": RoleWedge,
		"wait":            RoleWheel,
		"left_ptr_watch":  RoleWheel,
		"left_ptr":        RolePlain,
		"hand1":           RolePlain,
		"something-new":   RolePlain,
	} {
		if got := RoleFor(name); got != want {
			t.Errorf("RoleFor(%q) = %v, want %v", name, got, want)
		}
	}
}

func TestBadgeDiscBecomesAccentAndGlyphBecomesBody(t *testing.T) {
	white := [4]int{255, 255, 255, 255}
	im := badge([4]int{254, 0, 0, 255}, white, [4]int{254, 127, 127, 255})
	// The soft outer edge of the host shape: a light grey that is close enough
	// to the red disc's axis to look like "almost white". It is not part of
	// the badge and must not be touched.
	im.set(2, 10, [4]int{228, 228, 228, 144})
	data := encode(im)
	st, err := Neutralize(data, RoleBadge)
	if err != nil {
		t.Fatalf("Neutralize: %v", err)
	}
	assertPixel(t, data, 9, 6, neutral(0, 255), "glyph centre, enclosed by the disc")
	assertPixel(t, data, 12, 7, neutral(255, 255), "disc, off the cross")
	assertPixel(t, data, 9, 11, neutral(255, 255), "edge between disc and ring")
	assertPixel(t, data, 9, 12, neutral(255, 255), "ring")
	assertPixel(t, data, 0, 12, neutral(0, 255), "host fill")
	assertPixel(t, data, 2, 12, neutral(255, 255), "host outline")
	assertPixel(t, data, 2, 10, neutral(128, 144), "soft edge of the host")
	assertPixel(t, data, 15, 0, neutral(0, 0), "background")
	assertNoColour(t, data)
	if st.Glyph == 0 || st.Glyphs != 1 {
		t.Errorf("glyph not recognised: %+v", st)
	}
	if st.Fallback != 0 {
		t.Errorf("%d pixels went through the red-channel fallback, want 0", st.Fallback)
	}
}

func TestGreyBadgeLeavesHostAntialiasingAlone(t *testing.T) {
	white := [4]int{255, 255, 255, 255}
	im := badge([4]int{96, 96, 96, 255}, white, [4]int{150, 150, 150, 255})
	// Antialiasing of the host's own black/white edge, far from the badge.
	// It lies on the same grey axis as the disc and must not be touched.
	for y := 9; y < 16; y++ {
		im.set(1, y, [4]int{150, 150, 150, 255})
	}
	data := encode(im)
	if _, err := Neutralize(data, RoleBadge); err != nil {
		t.Fatalf("Neutralize: %v", err)
	}
	assertPixel(t, data, 9, 6, neutral(0, 255), "glyph centre")
	assertPixel(t, data, 12, 7, neutral(255, 255), "disc")
	assertPixel(t, data, 9, 11, neutral(255, 255), "edge between disc and ring")
	assertPixel(t, data, 1, 12, neutral(150, 255), "antialiasing of the host")
	assertNoColour(t, data)
}

func TestBadgeGlyphIsAntialiasedAgainstItsDisc(t *testing.T) {
	white := [4]int{255, 255, 255, 255}
	im := badge([4]int{96, 96, 96, 255}, white, [4]int{150, 150, 150, 255})
	// A pixel next to the glyph that is a quarter glyph and three quarters disc.
	const v = 135
	im.set(10, 6, [4]int{v, v, v, 255})
	data := encode(im)
	if _, err := Neutralize(data, RoleBadge); err != nil {
		t.Fatalf("Neutralize: %v", err)
	}
	// Its share of white is its share of the way from accent (255) to body (0).
	want := byte(math.Round(255 * (1 - (v-96)/159.0)))
	assertPixel(t, data, 10, 6, neutral(want, 255), "glyph edge")
}

func TestBadgeWithoutDiscIsAnError(t *testing.T) {
	data := encode(blank(8, 8))
	if _, err := Neutralize(data, RoleBadge); err == nil {
		t.Fatal("Neutralize with RoleBadge on a cursor without a disc succeeded, want an error")
	}
}

func TestWedgeBecomesBody(t *testing.T) {
	im := blank(8, 8)
	im.set(2, 2, [4]int{79, 173, 223, 255})  // wedge fill
	im.set(2, 3, [4]int{79, 173, 223, 255})  // wedge fill
	im.set(3, 2, [4]int{167, 214, 239, 255}) // half wedge, half white outline
	im.set(4, 2, [4]int{255, 255, 255, 255}) // outline
	im.set(5, 2, [4]int{0, 0, 0, 255})       // bracket
	data := encode(im)
	if _, err := Neutralize(data, RoleWedge); err != nil {
		t.Fatalf("Neutralize: %v", err)
	}
	assertPixel(t, data, 2, 2, neutral(0, 255), "wedge fill")
	assertPixel(t, data, 3, 2, neutral(128, 255), "antialiased wedge edge")
	assertPixel(t, data, 4, 2, neutral(255, 255), "outline")
	assertPixel(t, data, 5, 2, neutral(0, 255), "bracket")
	assertNoColour(t, data)
}

// wheel draws the busy wheel: two sectors meeting on a vertical black seam,
// over a black disc, inside a white ring. A half-covered sector pixel sits on
// the edge of the pie.
func wheel() testImage {
	const n = 15
	im := blank(n, n)
	for y := 0; y < n; y++ {
		for x := 0; x < n; x++ {
			d := math.Hypot(float64(x-7), float64(y-7))
			switch {
			case d <= 5 && x < 7:
				im.set(x, y, [4]int{40, 128, 175, 255})
			case d <= 5 && x > 7:
				im.set(x, y, [4]int{192, 64, 28, 255})
			case d <= 6:
				im.set(x, y, [4]int{0, 0, 0, 255})
			case d <= 7:
				im.set(x, y, [4]int{255, 255, 255, 255})
			}
		}
	}
	im.set(12, 7, [4]int{96, 32, 14, 255}) // (13,7) is black: this is the edge of the pie
	return im
}

func TestWheelBecomesAccentPie(t *testing.T) {
	data := encode(wheel())
	if _, err := Neutralize(data, RoleWheel); err != nil {
		t.Fatalf("Neutralize: %v", err)
	}
	assertPixel(t, data, 4, 7, neutral(255, 255), "sector")
	assertPixel(t, data, 10, 7, neutral(255, 255), "other sector")
	assertPixel(t, data, 7, 7, neutral(255, 255), "interior seam between the sectors")
	assertPixel(t, data, 7, 4, neutral(255, 255), "interior seam, next to the rim")
	assertPixel(t, data, 7, 3, neutral(0, 255), "seam where it reaches the edge of the pie")
	assertPixel(t, data, 12, 7, neutral(128, 255), "half-covered pixel on the edge of the pie")
	assertPixel(t, data, 13, 7, neutral(0, 255), "disc the pie sweeps over")
	assertPixel(t, data, 7, 1, neutral(0, 255), "gap between pie and ring")
	assertPixel(t, data, 14, 7, neutral(255, 255), "ring")
	assertNoColour(t, data)
}

func TestPlainOnlyCollapsesColourByRedChannel(t *testing.T) {
	im := blank(8, 8)
	im.set(1, 1, [4]int{254, 0, 0, 255}) // red centre dot, as in crosshair
	im.set(2, 1, [4]int{254, 0, 0, 127})
	im.set(3, 1, [4]int{0, 0, 0, 255})
	im.set(4, 1, [4]int{200, 200, 200, 255})
	data := encode(im)
	st, err := Neutralize(data, RolePlain)
	if err != nil {
		t.Fatalf("Neutralize: %v", err)
	}
	// Premultiplied, the translucent dot is stored as 126/127ths red; that is
	// its red channel, so that is what it keeps.
	assertPixel(t, data, 1, 1, neutral(254, 255), "dot")
	assertPixel(t, data, 2, 1, neutral(126, 127), "translucent dot")
	assertPixel(t, data, 3, 1, neutral(0, 255), "black")
	assertPixel(t, data, 4, 1, neutral(200, 255), "grey")
	assertNoColour(t, data)
	if st.Fallback != 2 {
		t.Errorf("Fallback = %d, want 2", st.Fallback)
	}
}

func TestNeutralizeRejectsNonXcursorData(t *testing.T) {
	if _, err := Neutralize([]byte("not a cursor"), RolePlain); err == nil {
		t.Fatal("Neutralize on garbage succeeded, want an error")
	}
}
