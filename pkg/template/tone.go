// Package template converts a coloured Xcursor theme into the two-ink base
// template embedded by cmd/cursor-recolor.
//
// pkg/xcursor.RecolorBuffer reads the red channel of every template pixel as a
// "tone" and blends between the body colour (tone 0) and the accent colour
// (tone 255). That is only meaningful when the template is chroma-free and
// drawn with exactly those two inks, so this package collapses every coloured
// source pixel into one of them.
package template

import (
	"fmt"
	"math"

	"dms-dynamic-cursor/pkg/xcursor"
)

// Role describes how the coloured pixels of a cursor are collapsed.
type Role int

const (
	// RolePlain cursors are two-tone already. Any coloured pixel is collapsed
	// by its red channel, which is exactly what the recolorer would do
	// unaided, so this never changes what is on screen.
	RolePlain Role = iota
	// RoleBadge cursors carry a coloured disc with a lighter glyph on it (a
	// cross, a plus, a question mark, ...): the disc becomes the accent and
	// the glyph the body colour.
	RoleBadge
	// RoleWedge cursors have a coloured fill, which becomes the body colour
	// like the fill of every other resize cursor.
	RoleWedge
	// RoleWheel cursors animate a multi-coloured pie sweeping over a black
	// disc: the pie becomes the accent and the disc stays the body colour.
	RoleWheel
)

var roles = map[string]Role{
	"circle":              RoleBadge,
	"context-menu":        RoleBadge,
	"copy":                RoleBadge,
	"crossed_circle":      RoleBadge,
	"dnd-ask":             RoleBadge,
	"dnd-copy":            RoleBadge,
	"dnd-link":            RoleBadge,
	"dnd_no_drop":         RoleBadge,
	"link":                RoleBadge,
	"alias":               RoleBadge,
	"pointer-move":        RoleBadge,
	"top_left_corner":     RoleWedge,
	"top_right_corner":    RoleWedge,
	"bottom_left_corner":  RoleWedge,
	"bottom_right_corner": RoleWedge,
	"wait":                RoleWheel,
	"left_ptr_watch":      RoleWheel,
}

// RoleFor returns the role of the cursor file with the given base name.
func RoleFor(name string) Role {
	if role, ok := roles[name]; ok {
		return role
	}
	return RolePlain
}

func (r Role) String() string {
	switch r {
	case RoleBadge:
		return "badge"
	case RoleWedge:
		return "wedge"
	case RoleWheel:
		return "wheel"
	default:
		return "plain"
	}
}

// Stats describes what Neutralize did to one cursor file.
type Stats struct {
	Frames    int // frames (sizes) in the file
	Coloured  int // coloured source pixels
	Rewritten int // pixels written back
	Glyph     int // pixels recognised as the glyph of a badge
	Glyphs    int // frames in which a badge glyph was recognised
	Fallback  int // pixels collapsed by their red channel only
}

// Neutralize rewrites every coloured pixel of an Xcursor buffer in place so
// that the buffer ends up with exactly two neutral inks. It fails when any
// coloured pixel survives, because the recolorer would render it arbitrarily.
func Neutralize(data []byte, role Role) (Stats, error) {
	var st Stats
	if !xcursor.IsXcursor(data) {
		return st, fmt.Errorf("not an Xcursor buffer")
	}

	// The ink of a badge disc or a wedge fill, and the brightest sector colour
	// of a wheel, are properties of the whole file.
	var ink [3]float64
	peak := 0.0
	switch role {
	case RoleBadge:
		if ink = dominantInk(data); ink == ([3]float64{}) {
			return st, fmt.Errorf("no badge disc found")
		}
	case RoleWedge:
		ink = dominantInk(data)
	case RoleWheel:
		peak = peakValue(data)
	}

	err := xcursor.ForEachImage(data, func(img xcursor.Image) error {
		st.Frames++
		st.Coloured += countColoured(img)

		f := newFrame(img)
		var n, glyph int
		switch role {
		case RoleBadge:
			n, glyph = f.badge(ink, &st)
		case RoleWedge:
			n = f.wedge(ink)
		case RoleWheel:
			n = f.wheel(peak)
		default:
			n = f.plain(&st)
		}
		st.Rewritten += n
		st.Glyph += glyph
		if glyph > 0 {
			st.Glyphs++
		}

		if left := countColoured(img); left != 0 {
			return fmt.Errorf("%d coloured pixels left after neutralizing as %s", left, role)
		}
		return nil
	})
	return st, err
}

// dominantInk returns the most common solid colour of a buffer that is neither
// near-black nor near-white: the colour of a badge disc or a wedge fill.
func dominantInk(data []byte) [3]float64 {
	type key struct{ b, g, r, a byte }
	counts := map[key]int{}
	_ = xcursor.ForEachImage(data, func(img xcursor.Image) error {
		for p := 0; p+4 <= len(img.Pixels); p += 4 {
			b, g, r, a := img.Pixels[p], img.Pixels[p+1], img.Pixels[p+2], img.Pixels[p+3]
			if a < 250 || max(b, g, r) <= 10 || min(b, g, r) >= 245 {
				continue
			}
			counts[key{b, g, r, a}]++
		}
		return nil
	})

	var best key
	bestN := 0
	for k, n := range counts {
		if n > bestN {
			best, bestN = k, n
		}
	}
	if bestN == 0 {
		return [3]float64{}
	}
	k := 255 / float64(best.a)
	return [3]float64{float64(best.r) * k, float64(best.g) * k, float64(best.b) * k}
}

// peakValue returns the largest colour channel of any solid coloured pixel,
// i.e. the brightness of the wheel sector that covers a pixel completely.
func peakValue(data []byte) float64 {
	peak := 0.0
	_ = xcursor.ForEachImage(data, func(img xcursor.Image) error {
		for p := 0; p+4 <= len(img.Pixels); p += 4 {
			b, g, r, a := img.Pixels[p], img.Pixels[p+1], img.Pixels[p+2], img.Pixels[p+3]
			if a >= 250 && (b != g || g != r) {
				peak = math.Max(peak, float64(max(b, g, r)))
			}
		}
		return nil
	})
	return peak
}

func countColoured(img xcursor.Image) int {
	n := 0
	for p := 0; p+4 <= len(img.Pixels); p += 4 {
		if img.Pixels[p+3] != 0 && (img.Pixels[p] != img.Pixels[p+1] || img.Pixels[p+1] != img.Pixels[p+2]) {
			n++
		}
	}
	return n
}

type frame struct {
	img xcursor.Image
	n   int
	// Un-premultiplied channels in 0..255.
	r, g, b, a []float64
	// colour marks pixels whose stored channels differ.
	colour []bool
}

func newFrame(img xcursor.Image) *frame {
	n := int(img.Width * img.Height)
	f := &frame{
		img: img, n: n,
		r: make([]float64, n), g: make([]float64, n), b: make([]float64, n), a: make([]float64, n),
		colour: make([]bool, n),
	}
	for i := 0; i < n; i++ {
		p := img.Pixels[i*4:]
		f.a[i] = float64(p[3])
		f.colour[i] = p[0] != p[1] || p[1] != p[2]
		if p[3] == 0 {
			continue
		}
		k := 255 / f.a[i]
		f.b[i] = math.Min(255, float64(p[0])*k)
		f.g[i] = math.Min(255, float64(p[1])*k)
		f.r[i] = math.Min(255, float64(p[2])*k)
	}
	return f
}

// write stores a pixel as the neutral ink tone, keeping its alpha.
func (f *frame) write(i int, tone float64) {
	v := byte(math.Round(clamp01(tone/255) * f.a[i]))
	p := f.img.Pixels[i*4:]
	p[0], p[1], p[2] = v, v, v
	f.colour[i] = false
}

// isTone reports whether a pixel is already stored as the neutral ink tone.
func (f *frame) isTone(i int, tone float64) bool {
	p := f.img.Pixels[i*4:]
	return p[0] == p[1] && p[1] == p[2] && float64(p[0]) == math.Round(clamp01(tone/255)*f.a[i])
}

func (f *frame) eachNeighbour(i int, fn func(j int)) {
	w, h := int(f.img.Width), int(f.img.Height)
	x, y := i%w, i/w
	for dy := -1; dy <= 1; dy++ {
		for dx := -1; dx <= 1; dx++ {
			if dx == 0 && dy == 0 {
				continue
			}
			nx, ny := x+dx, y+dy
			if nx >= 0 && ny >= 0 && nx < w && ny < h {
				fn(ny*w + nx)
			}
		}
	}
}

func (f *frame) hasNeighbour(i int, pred func(j int) bool) bool {
	found := false
	f.eachNeighbour(i, func(j int) {
		if pred(j) {
			found = true
		}
	})
	return found
}

// within marks every pixel within radius (Chebyshev distance) of a source pixel.
func (f *frame) within(src []bool, radius int) []bool {
	out := make([]bool, f.n)
	dist := make([]int, f.n)
	for i := range dist {
		dist[i] = -1
	}
	queue := make([]int, 0, f.n)
	for i, on := range src {
		if on {
			dist[i] = 0
			out[i] = true
			queue = append(queue, i)
		}
	}
	for head := 0; head < len(queue); head++ {
		i := queue[head]
		if dist[i] == radius {
			continue
		}
		f.eachNeighbour(i, func(j int) {
			if dist[j] < 0 {
				dist[j] = dist[i] + 1
				out[j] = true
				queue = append(queue, j)
			}
		})
	}
	return out
}

// largestComponent keeps the biggest 8-connected group of seed pixels.
func (f *frame) largestComponent(seed []bool) []bool {
	seen := make([]bool, f.n)
	var best, cur, stack []int
	for i := range seed {
		if !seed[i] || seen[i] {
			continue
		}
		seen[i] = true
		cur = cur[:0]
		stack = append(stack[:0], i)
		for len(stack) > 0 {
			k := stack[len(stack)-1]
			stack = stack[:len(stack)-1]
			cur = append(cur, k)
			f.eachNeighbour(k, func(j int) {
				if seed[j] && !seen[j] {
					seen[j] = true
					stack = append(stack, j)
				}
			})
		}
		if len(cur) > len(best) {
			best = append(best[:0], cur...)
		}
	}
	out := make([]bool, f.n)
	for _, k := range best {
		out[k] = true
	}
	return out
}

// badge turns a coloured disc into the accent ink and the glyph enclosed by it
// into the body ink. It returns the number of pixels written and how many of
// them belong to the glyph.
func (f *frame) badge(ink [3]float64, st *Stats) (rewritten, glyph int) {
	// A grey disc shares its axis with the black/white antialiasing of the
	// host shape, so only exactly neutral pixels may count as lying on it.
	greyInk := math.Abs(ink[0]-ink[1]) <= 2 && math.Abs(ink[1]-ink[2]) <= 2

	wd := [3]float64{255 - ink[0], 255 - ink[1], 255 - ink[2]}
	denom := wd[0]*wd[0] + wd[1]*wd[1] + wd[2]*wd[2]
	if denom == 0 {
		return 0, 0
	}

	white := make([]float64, f.n) // fraction of the way from the ink to white
	family := make([]bool, f.n)   // lies on the ink..white axis
	barrier := make([]bool, f.n)  // more ink than white: encloses the glyph
	for i := 0; i < f.n; i++ {
		if f.a[i] == 0 {
			continue
		}
		dx, dy, dz := f.r[i]-ink[0], f.g[i]-ink[1], f.b[i]-ink[2]
		s := (dx*wd[0] + dy*wd[1] + dz*wd[2]) / denom
		px, py, pz := dx-s*wd[0], dy-s*wd[1], dz-s*wd[2]
		perp := math.Sqrt(px*px + py*py + pz*pz)

		white[i] = s
		if greyInk {
			family[i] = !f.colour[i] && perp <= 2 && s >= -0.05
		} else {
			family[i] = perp <= 48 && s >= -0.05
		}
		barrier[i] = f.a[i] >= 128 && family[i] && s < 0.5
	}

	// Everything reachable from the frame border through non-barrier pixels is
	// outside; light pixels that are not reachable are enclosed by the disc and
	// so belong to the glyph.
	reached := make([]bool, f.n)
	queue := make([]int, 0, f.n)
	reach := func(i int) {
		if !reached[i] && !barrier[i] {
			reached[i] = true
			queue = append(queue, i)
		}
	}
	w, h := int(f.img.Width), int(f.img.Height)
	for x := 0; x < w; x++ {
		reach(x)
		reach((h-1)*w + x)
	}
	for y := 0; y < h; y++ {
		reach(y * w)
		reach(y*w + w - 1)
	}
	for head := 0; head < len(queue); head++ {
		f.eachNeighbour(queue[head], reach)
	}

	enclosed := make([]bool, f.n)
	zone := make([]bool, f.n)
	if !greyInk {
		// Only the disc can be coloured, so every enclosed pixel is a glyph
		// pixel and every pixel on the ink axis belongs to the disc, the ring
		// or the host's white outline.
		for i := range enclosed {
			enclosed[i] = f.a[i] > 0 && !reached[i] && !barrier[i]
			zone[i] = true
		}
	} else {
		// A grey disc shares its axis with the host's black/white
		// antialiasing, so only pixels next to the disc may be touched.
		core := f.largestComponent(barrier)
		if f.firstSet(core) < 0 {
			return 0, 0
		}
		nearCore := f.within(core, 3)
		for i := range enclosed {
			enclosed[i] = f.a[i] > 0 && !reached[i] && !barrier[i] && nearCore[i]
		}
		for i := range core {
			if enclosed[i] {
				core[i] = true
			}
		}
		zone = f.within(core, 1)
	}

	darkHost := func(j int) bool { // antialiasing of the host shape, not of the disc
		return f.a[j] >= 128 && !family[j] && f.r[j] <= 64
	}
	isEnclosed := func(j int) bool { return enclosed[j] }

	for i := 0; i < f.n; i++ {
		if f.a[i] == 0 {
			continue
		}
		switch {
		case enclosed[i]:
			f.write(i, 255*(1-clamp01(white[i])))
			rewritten++
			glyph++
		case zone[i] && family[i] && white[i] < 0.5 && f.hasNeighbour(i, isEnclosed):
			// The ink side of the glyph edge, so that the glyph antialiases
			// smoothly into the disc.
			f.write(i, 255*(1-clamp01(white[i])))
			rewritten++
			glyph++
		case zone[i] && family[i] && (greyInk || f.colour[i]):
			// (For a coloured disc, neutral pixels on its axis are the host's
			// own light antialiasing and are never touched.)
			if f.isTone(i, 255) {
				continue
			}
			if greyInk && f.hasNeighbour(i, darkHost) {
				continue
			}
			f.write(i, 255)
			rewritten++
		case f.colour[i]:
			f.write(i, f.r[i])
			st.Fallback++
			rewritten++
		}
	}
	return rewritten, glyph
}

// wedge turns a coloured fill into the body ink, antialiased against the white
// outline of the shape.
func (f *frame) wedge(ink [3]float64) int {
	wd := [3]float64{255 - ink[0], 255 - ink[1], 255 - ink[2]}
	denom := wd[0]*wd[0] + wd[1]*wd[1] + wd[2]*wd[2]
	if denom == 0 {
		return 0
	}
	n := 0
	for i := 0; i < f.n; i++ {
		if f.a[i] == 0 || !f.colour[i] {
			continue
		}
		s := ((f.r[i]-ink[0])*wd[0] + (f.g[i]-ink[1])*wd[1] + (f.b[i]-ink[2])*wd[2]) / denom
		f.write(i, 255*clamp01(s))
		n++
	}
	return n
}

// wheel turns a pie of arbitrary sector colours into the accent ink while
// keeping it antialiased against the black disc it sweeps over.
func (f *frame) wheel(peak float64) int {
	const darkValue = 48
	coloured := func(i int) bool { return f.a[i] > 0 && f.colour[i] }
	value := func(i int) float64 { return math.Max(f.r[i], math.Max(f.g[i], f.b[i])) }
	dark := func(i int) bool { return f.a[i] >= 8 && value(i) <= darkValue }

	// The pie covers every coloured pixel that is not mostly black.
	pie := make([]bool, f.n)
	for i := 0; i < f.n; i++ {
		pie[i] = coloured(i) && !dark(i)
	}

	// The sectors are drawn as separate wedges, which leaves black seams
	// between them. In colour those are barely noticeable; as two inks they
	// would cut the accent into slices, so interior seams are filled in.
	//
	// A seam is a dark strip with pie a couple of pixels away on opposite
	// sides (the walk skips the strip's own dark pixels, which antialiasing
	// can spread over two). Dark pixels that are not seams are the exterior:
	// the disc the pie sweeps over. Where a seam meets the exterior it has
	// reached the real edge of the pie and is left alone, so that the edge
	// keeps exactly the coverage that was drawn.
	w, h := int(f.img.Width), int(f.img.Height)
	dirs := [4][2]int{{1, 0}, {1, 1}, {0, 1}, {-1, 1}}
	pieTowards := func(x, y, dx, dy int) bool {
		for k := 1; k <= 2; k++ {
			nx, ny := x+dx*k, y+dy*k
			if nx < 0 || ny < 0 || nx >= w || ny >= h {
				return false
			}
			j := ny*w + nx
			switch {
			case pie[j]:
				return true
			case f.a[j] > 0 && !dark(j):
				return false // something bright that is not pie: not inside a seam
			}
		}
		return false
	}

	darkNonPie := make([]bool, f.n)
	seam := make([]bool, f.n)
	for i := 0; i < f.n; i++ {
		if f.a[i] == 0 || pie[i] || !dark(i) {
			continue
		}
		darkNonPie[i] = true
		x, y := i%w, i/w
		for _, d := range dirs {
			if pieTowards(x, y, d[0], d[1]) && pieTowards(x, y, -d[0], -d[1]) {
				seam[i] = true
				break
			}
		}
	}
	// A candidate is a seam unless it touches a pixel that is exterior for
	// real, which means it has reached the edge of the pie. The check uses
	// the verdicts from above, so demotion cannot creep along the seam.
	candidate := append([]bool(nil), seam...)
	isExterior := func(j int) bool { return darkNonPie[j] && !candidate[j] }
	for i := range seam {
		if seam[i] && f.hasNeighbour(i, isExterior) {
			seam[i] = false
		}
	}
	exterior := make([]bool, f.n)
	for i := range exterior {
		exterior[i] = darkNonPie[i] && !seam[i]
	}

	n := 0
	for i := 0; i < f.n; i++ {
		switch {
		case f.a[i] == 0:
		case seam[i]:
			f.write(i, 255)
			n++
		case !coloured(i):
		case f.hasNeighbour(i, func(j int) bool { return exterior[j] }):
			// On the edge of the pie. The neighbouring sector colour that is
			// most like this pixel is the local sector at full coverage, so the
			// pixel's brightness relative to it is how much the pie covers.
			local := value(i)
			best := -2.0
			ci := unit(f.r[i], f.g[i], f.b[i])
			f.eachNeighbour(i, func(j int) {
				if !pie[j] {
					return
				}
				if cos := dot(ci, unit(f.r[j], f.g[j], f.b[j])); cos > best {
					best, local = cos, math.Max(value(i), value(j))
				}
			})
			if best <= -2 && peak > local {
				local = peak
			}
			f.write(i, 255*clamp01(value(i)/local))
			n++
		default:
			f.write(i, 255)
			n++
		}
	}
	return n
}

func unit(r, g, b float64) [3]float64 {
	n := math.Sqrt(r*r + g*g + b*b)
	if n == 0 {
		return [3]float64{}
	}
	return [3]float64{r / n, g / n, b / n}
}

func dot(a, b [3]float64) float64 {
	return a[0]*b[0] + a[1]*b[1] + a[2]*b[2]
}

func (f *frame) plain(st *Stats) int {
	n := 0
	for i := 0; i < f.n; i++ {
		if f.a[i] == 0 || !f.colour[i] {
			continue
		}
		f.write(i, f.r[i])
		st.Fallback++
		n++
	}
	return n
}

func (f *frame) firstSet(mask []bool) int {
	for i, on := range mask {
		if on {
			return i
		}
	}
	return -1
}

func clamp01(v float64) float64 {
	return math.Max(0, math.Min(1, v))
}
