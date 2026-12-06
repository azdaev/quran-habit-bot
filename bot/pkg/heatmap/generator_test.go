package heatmap

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"testing"
	"time"
)

func testConfig() HeatmapConfig {
	return HeatmapConfig{
		TitleLine:    "Last 30 days",
		Months:       []string{"January", "February", "March", "April", "May", "June", "July", "August", "September", "October", "November", "December"},
		WeekDays:     []string{"Mon", "Tue", "Wed", "Thu", "Fri", "Sat", "Sun"},
		DailyGoal:    5,
		PagesUnit:    "pg",
		TotalLabel:   "pages",
		PerDayLabel:  "per day",
		StreakLabel:  "day streak",
		KhatmLabel:   "Khatm",
		AllTimeLabel: "%d %s all-time",
	}
}

func render(t *testing.T, stats SummaryStats) image.Image {
	t.Helper()
	g, err := NewGenerator()
	if err != nil {
		t.Fatalf("new generator: %v", err)
	}
	data, err := g.GenerateActivityHeatmap(map[time.Time]int{}, testConfig(), stats)
	if err != nil {
		t.Fatalf("render: %v", err)
	}
	img, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		t.Fatalf("decode png: %v", err)
	}
	return img
}

// inkBelow counts pixels under y that differ from the background, so a footer
// that reserves space but draws nothing is not mistaken for a rendered one.
func inkBelow(img image.Image, y int) int {
	b := img.Bounds()
	bg := img.At(b.Min.X, b.Min.Y)
	br, bgg, bb, ba := bg.RGBA()

	ink := 0
	for py := y; py < b.Max.Y; py++ {
		for px := b.Min.X; px < b.Max.X; px++ {
			r, g, bl, a := img.At(px, py).RGBA()
			if r != br || g != bgg || bl != bb || a != ba {
				ink++
			}
		}
	}
	return ink
}

// The khatm badge is earned, not derived from volume: it renders only for users
// with at least one completed read-through, and it must claim its own space.
func TestKhatmFooterRendersOnlyWhenEarned(t *testing.T) {
	// A user who has read 1247 pages but never completed a circle gets nothing —
	// that is the whole point of counting circles instead of volume.
	none := render(t, SummaryStats{TotalPages: 41, Streak: 3, TotalAllTime: 1247, KhatmCount: 0})
	earned := render(t, SummaryStats{TotalPages: 41, Streak: 3, TotalAllTime: 1247, KhatmCount: 2})

	hNone := none.Bounds().Dy()
	hEarned := earned.Bounds().Dy()
	if hEarned <= hNone {
		t.Fatalf("khatm footer should add height: with=%d without=%d", hEarned, hNone)
	}

	// The band that exists only in the earned render must actually contain the
	// badge, otherwise the layout reserved space for nothing.
	if ink := inkBelow(earned, hNone); ink == 0 {
		t.Fatal("khatm footer band is blank — the badge reserved space but drew nothing")
	}
}

func TestTrimFloat(t *testing.T) {
	cases := map[float64]string{2.0: "2", 2.5: "2.5", 0: "0", 11.4: "11.4", 1.96: "2"}
	for in, want := range cases {
		if got := trimFloat(in); got != want {
			t.Errorf("trimFloat(%v) = %q, want %q", in, got, want)
		}
	}
}

func TestSignedDelta(t *testing.T) {
	if got := signedInt(8); got != "+8" {
		t.Errorf("signedInt(8) = %q", got)
	}
	if got := signedInt(-3); got != "−3" { // U+2212, not ASCII '-'
		t.Errorf("signedInt(-3) = %q", got)
	}
	if got := signedInt(0); got != "" {
		t.Errorf("signedInt(0) should be empty, got %q", got)
	}
	if got := signedFloat(0.3); got != "+0.3" {
		t.Errorf("signedFloat(0.3) = %q", got)
	}
	if got := signedFloat(-0.2); got != "−0.2" {
		t.Errorf("signedFloat(-0.2) = %q", got)
	}
	if got := signedFloat(0.04); got != "" { // rounds to 0.0 → no chip
		t.Errorf("signedFloat(0.04) should be empty, got %q", got)
	}
}

// A 30-day window that ends exactly on a week boundary (startDow=5, i.e. the
// window opens on a Saturday) must not grow a phantom extra row of dashed
// "future day" placeholders. This renders the real drawing path — not just the
// layout math — so it still fails if the `tailCol != 0` guard is ever removed.
func TestNoPhantomRowOnWeekBoundary(t *testing.T) {
	g, err := NewGenerator()
	if err != nil {
		t.Fatalf("new generator: %v", err)
	}

	// Find a "today" whose 30-day window starts on a Saturday (mondayBasedWeekday
	// == 5) — the one boundary case where the window ends exactly on a full week.
	var today time.Time
	for i := 0; i < 7; i++ {
		candidate := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC).AddDate(0, 0, i)
		if mondayBasedWeekday(candidate.AddDate(0, 0, -29)) == 5 {
			today = candidate
			break
		}
	}
	if today.IsZero() {
		t.Fatal("no candidate date hit the week-boundary case — search window too small")
	}

	data, err := g.generateActivityHeatmap(today, map[time.Time]int{}, testConfig(), SummaryStats{TotalPages: 41, Streak: 3})
	if err != nil {
		t.Fatalf("render: %v", err)
	}
	img, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		t.Fatalf("decode png: %v", err)
	}

	// The phantom row (when the bug is present) lands one cellPitch below the
	// last real row, filled with colorFaint dashed borders. Mirror the
	// production layout math to find that band and assert it's untouched.
	s := scale
	cellPitch := cellSize + cellGap
	titleY := pad + 14*s
	subtitleY := titleY + 22*s
	weekdayY := subtitleY + 30*s
	gridTop := weekdayY + 18*s
	phantomRowTop := gridTop + 5*cellPitch
	phantomRowBottom := phantomRowTop + cellPitch

	if n := countColorInBand(img, colorFaint, phantomRowTop, phantomRowBottom); n > 0 {
		t.Fatalf("found %d colorFaint pixels in the phantom row band (y=[%d,%d)) — the extra dashed row regressed", n, phantomRowTop, phantomRowBottom)
	}
}

// The mirror image of TestNoPhantomRowOnWeekBoundary: on a normal (non-week-
// boundary) window, the tail row must still get its dashed "future day"
// placeholders. Without this, a regression that always skips the tail loop
// (e.g. an inverted `tailCol != 0` guard) would pass every other test.
func TestDashedTailCellsRenderOnNonBoundaryWeek(t *testing.T) {
	g, err := NewGenerator()
	if err != nil {
		t.Fatalf("new generator: %v", err)
	}

	var today time.Time
	for i := 0; i < 7; i++ {
		candidate := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC).AddDate(0, 0, i)
		if mondayBasedWeekday(candidate.AddDate(0, 0, -29)) != 5 {
			today = candidate
			break
		}
	}
	if today.IsZero() {
		t.Fatal("no candidate date avoided the week-boundary case — search window too small")
	}

	data, err := g.generateActivityHeatmap(today, map[time.Time]int{}, testConfig(), SummaryStats{TotalPages: 41, Streak: 3})
	if err != nil {
		t.Fatalf("render: %v", err)
	}
	img, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		t.Fatalf("decode png: %v", err)
	}

	s := scale
	cellPitch := cellSize + cellGap
	titleY := pad + 14*s
	subtitleY := titleY + 22*s
	weekdayY := subtitleY + 30*s
	gridTop := weekdayY + 18*s
	lastRowTop := gridTop + 4*cellPitch
	lastRowBottom := lastRowTop + cellPitch

	if n := countColorInBand(img, colorFaint, lastRowTop, lastRowBottom); n == 0 {
		t.Fatal("expected dashed future-day placeholders in the tail row, found none")
	}
}

// countColorInBand counts pixels exactly matching c within [yStart, yEnd).
func countColorInBand(img image.Image, c color.RGBA, yStart, yEnd int) int {
	wr, wg, wb, wa := c.RGBA()
	b := img.Bounds()
	count := 0
	for py := yStart; py < yEnd && py < b.Max.Y; py++ {
		for px := b.Min.X; px < b.Max.X; px++ {
			r, g, bl, a := img.At(px, py).RGBA()
			if r == wr && g == wg && bl == wb && a == wa {
				count++
			}
		}
	}
	return count
}

// calendarLayout's rows/tailCol formula must match what the draw loop in
// generateActivityHeatmap actually produces for every possible start weekday —
// TestNoPhantomRowOnWeekBoundary only exercises the startDow=5 edge case via a
// full render; this pins the formula itself for all 7 cases.
func TestCalendarLayout(t *testing.T) {
	cases := []struct {
		startDow, wantRows, wantTailCol int
	}{
		{0, 5, 2},
		{1, 5, 3},
		{2, 5, 4},
		{3, 5, 5},
		{4, 5, 6},
		{5, 5, 0}, // window ends exactly on a week boundary — no tail row
		{6, 6, 1},
	}
	for _, c := range cases {
		rows, tailCol := calendarLayout(c.startDow, 30)
		if rows != c.wantRows || tailCol != c.wantTailCol {
			t.Errorf("calendarLayout(%d, 30) = (%d, %d), want (%d, %d)", c.startDow, rows, tailCol, c.wantRows, c.wantTailCol)
		}
	}
}

func TestClamp01(t *testing.T) {
	cases := map[float64]float64{-1: 0, 0: 0, 0.5: 0.5, 1: 1, 2: 1}
	for in, want := range cases {
		if got := clamp01(in); got != want {
			t.Errorf("clamp01(%v) = %v, want %v", in, got, want)
		}
	}
}

// rectCoverage is the anti-aliasing seam: interior pixels must stay fully
// opaque, out-of-bounds pixels fully transparent, and corner pixels a smooth
// fraction based on distance from the arc — not a hard in/out boolean anymore.
func TestRectCoverage(t *testing.T) {
	const w, h, r = 10, 10, 3

	if got := rectCoverage(5, 5, w, h, r); got != 1 {
		t.Errorf("interior pixel: rectCoverage = %v, want 1", got)
	}
	if got := rectCoverage(-1, 5, w, h, r); got != 0 {
		t.Errorf("out of bounds (x<0): rectCoverage = %v, want 0", got)
	}
	if got := rectCoverage(w, 5, w, h, r); got != 0 {
		t.Errorf("out of bounds (x>=w): rectCoverage = %v, want 0", got)
	}
	// The outermost corner pixel is well outside the radius-3 arc — fully clipped.
	if got := rectCoverage(0, 0, w, h, r); got != 0 {
		t.Errorf("far corner pixel: rectCoverage = %v, want 0", got)
	}
	// (1,1) sits inside the corner quadrant, distance-from-arc-center ~2.83 vs
	// r=3, giving a fractional coverage — the whole point of the AA fix.
	got := rectCoverage(1, 1, w, h, r)
	if want := 0.672; got < want-0.01 || got > want+0.01 {
		t.Errorf("partial corner pixel: rectCoverage = %v, want ~%v", got, want)
	}
	if got <= 0 || got >= 1 {
		t.Errorf("partial corner pixel should be strictly between 0 and 1, got %v", got)
	}
}

func TestSetBlended(t *testing.T) {
	img := image.NewRGBA(image.Rect(0, 0, 1, 1))
	bg := color.RGBA{R: 0, G: 0, B: 0, A: 255}
	img.Set(0, 0, bg)

	src := color.RGBA{R: 200, G: 100, B: 50, A: 255}
	setBlended(img, 0, 0, src, 0.5)
	got := img.RGBAAt(0, 0)
	want := color.RGBA{R: 100, G: 50, B: 25, A: 255} // halfway between bg and src
	if got != want {
		t.Errorf("setBlended alpha=0.5: got %+v, want %+v", got, want)
	}

	img.Set(0, 0, bg)
	setBlended(img, 0, 0, src, 1)
	if got := img.RGBAAt(0, 0); got != src {
		t.Errorf("setBlended alpha=1: got %+v, want opaque src %+v", got, src)
	}
}

func TestFormatDateRange(t *testing.T) {
	months := []string{"января", "февраля", "марта", "апреля", "мая", "июня", "июля", "августа", "сентября", "октября", "ноября", "декабря"}
	start := time.Date(2026, 6, 23, 0, 0, 0, 0, time.UTC)
	end := time.Date(2026, 7, 22, 0, 0, 0, 0, time.UTC)
	if got, want := formatDateRange(start, end, months), "23 июня – 22 июля"; got != want {
		t.Errorf("formatDateRange = %q, want %q", got, want)
	}
}
