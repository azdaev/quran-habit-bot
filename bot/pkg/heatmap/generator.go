package heatmap

import (
	"bytes"
	_ "embed"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"math"
	"time"

	"github.com/golang/freetype"
	"github.com/golang/freetype/truetype"
	"golang.org/x/image/font"
	"golang.org/x/image/font/gofont/goregular"
	"golang.org/x/image/font/opentype"
	"golang.org/x/image/math/fixed"
)

//go:embed fonts/Unbounded-Medium.ttf
var unboundedTTF []byte

const (
	scale      = 2
	cellSize   = 44 * scale
	cellGap    = 8 * scale
	cellRadius = 8 * scale
	pad        = 24 * scale // outer padding around the content
)

// gridW is the width of the 7-day strip; the whole image is padded around it.
const (
	gridW    = 7*(cellSize+cellGap) - cellGap
	imgWidth = gridW + 2*pad
)

// Parchment palette — mirrors the design tokens (--color-*). A warm, low-contrast
// scheme: the page is aged paper, reading days are gilt, misses are faint.
var (
	colorBg      = color.RGBA{R: 0xF6, G: 0xF1, B: 0xE4, A: 255} // --color-bg parchment
	colorSurface = color.RGBA{R: 0xFB, G: 0xF8, B: 0xEF, A: 255} // --color-surface card / zero-day
	colorInk     = color.RGBA{R: 0x21, G: 0x1B, B: 0x0F, A: 255} // --color-ink primary text
	colorMuted   = color.RGBA{R: 0x8A, G: 0x82, B: 0x72, A: 255} // --color-muted secondary text
	colorFaint   = color.RGBA{R: 0xB8, G: 0xB2, B: 0xA2, A: 255} // --color-faint future-day dashes
	colorBorder  = color.RGBA{R: 0xD8, G: 0xD2, B: 0xC4, A: 255} // --color-border (16% ink over bg)
	colorGilt    = color.RGBA{R: 0xA8, G: 0x84, B: 0x2C, A: 255} // --color-gilt khatm / densest day
	colorMoss    = color.RGBA{R: 0x4A, G: 0x7C, B: 0x59, A: 255} // --color-moss positive delta
	colorAccent  = color.RGBA{R: 0x7D, G: 0x2A, B: 0x35, A: 255} // --color-accent oxblood, negative delta

	// The gilt ramp: an empty-but-read-light day (few pages) tends toward parchment,
	// a full day toward gilt. Cells interpolate between these by intensity.
	rampLight = color.RGBA{R: 0xE9, G: 0xDD, B: 0xBD, A: 255} // ~1 page
	rampDark  = colorGilt                                     // goal or more
)

type HeatmapConfig struct {
	TitleLine    string   // "Последние 30 дней" — the date range is a separate subtitle
	Months       []string // 12 month names (genitive in RU), for the date-range subtitle
	WeekDays     []string // 7 weekday labels, Monday first
	DailyGoal    int      // pagesPerPrayer * 5 — caps the colour ramp
	PagesUnit    string   // "стр" / "pg" — only the khatm all-time line still needs a unit
	TotalLabel   string   // metric caption under total pages, e.g. "страницы"
	PerDayLabel  string   // metric caption under the daily average, e.g. "в день"
	StreakLabel  string   // metric caption under the streak, e.g. "дней подряд"
	KhatmLabel   string   // "Хатм" / "Khatm"
	AllTimeLabel string   // "%d %s за всё время" / "%d %s all-time"
}

type SummaryStats struct {
	TotalPages   int
	AvgPerDay    float64
	BestDay      int // still computed upstream; not shown in the redesigned card
	ActiveDays   int // still computed upstream; not shown in the redesigned card
	TotalDays    int
	Streak       int
	TotalAllTime int // all-time pages read, shown under the khatm badge
	KhatmCount   int // completed read-throughs; drives the badge itself

	// Deltas versus the previous 30-day window. Zero renders no chip. Streak has
	// no delta by design: a shrinking "days in a row" reads as punishment, which
	// this product does not do.
	TotalPagesDelta int
	AvgPerDayDelta  float64
}

type Generator struct {
	font      *truetype.Font
	titleFont *opentype.Font
}

func NewGenerator() (*Generator, error) {
	f, err := truetype.Parse(goregular.TTF)
	if err != nil {
		return nil, fmt.Errorf("failed to load font: %w", err)
	}
	tf, err := opentype.Parse(unboundedTTF)
	if err != nil {
		return nil, fmt.Errorf("failed to load title font: %w", err)
	}
	return &Generator{font: f, titleFont: tf}, nil
}

func (g *Generator) GenerateActivityHeatmap(activityData map[time.Time]int, config HeatmapConfig, stats SummaryStats) ([]byte, error) {
	return g.generateActivityHeatmap(time.Now(), activityData, config, stats)
}

// generateActivityHeatmap takes "now" as a parameter so tests can render the
// calendar for a specific date (e.g. one that hits the week-boundary edge case)
// instead of only exercising whatever day the test happens to run on.
func (g *Generator) generateActivityHeatmap(now time.Time, activityData map[time.Time]int, config HeatmapConfig, stats SummaryStats) ([]byte, error) {
	today := normalizeUTC(now)
	startDate := today.AddDate(0, 0, -29)
	totalDays := 30

	startDow := mondayBasedWeekday(startDate)
	rows, tailCol := calendarLayout(startDow, totalDays)

	s := scale
	cellPitch := cellSize + cellGap

	// Vertical layout, top to bottom.
	titleY := pad + 14*s
	subtitleY := titleY + 22*s
	weekdayY := subtitleY + 30*s
	gridTop := weekdayY + 18*s
	gridBottom := gridTop + rows*cellPitch - cellGap
	metricsTop := gridBottom + 28*s
	valueY := metricsTop + 20*s
	captionY := valueY + 24*s

	showKhatm := stats.KhatmCount >= 1
	khatmTop := captionY + 20*s
	khatmH := 60 * s
	imgHeight := captionY + 16*s
	if showKhatm {
		imgHeight = khatmTop + khatmH + pad
	} else {
		imgHeight += pad
	}

	img := image.NewRGBA(image.Rect(0, 0, imgWidth, imgHeight))
	fillRect(img, 0, 0, imgWidth, imgHeight, colorBg)

	// Header: title line then the date range, both left-aligned to the grid.
	g.drawTextWithFont(img, g.titleFont, config.TitleLine, pad, titleY, colorInk, 20*scale, false)
	subtitle := formatDateRange(startDate, today, config.Months)
	g.drawTextAt(img, subtitle, pad, subtitleY, colorMuted, 13*scale, false)

	// Weekday headers, centred over each column.
	for i, dayName := range config.WeekDays {
		cx := pad + i*cellPitch + cellSize/2
		g.drawTextAt(img, dayName, cx, weekdayY, colorMuted, 11*scale, true)
	}

	// Calendar: leading slots before the window are skipped; days inside the
	// window carry data; the tail of the final week is drawn as dashed future.
	col := startDow
	row := 0
	gilt := computeCap(config.DailyGoal)
	for i := 0; i < totalDays; i++ {
		d := startDate.AddDate(0, 0, i)
		x := pad + col*cellPitch
		y := gridTop + row*cellPitch
		g.drawDayCell(img, x, y, activityData[d], gilt)
		col++
		if col >= 7 {
			col, row = 0, row+1
		}
	}
	// Remaining slots in the current week are days that have not happened yet.
	// tailCol == 0 means the window ended exactly on a week boundary — the last
	// row is already full, so there is no partial row left to pad.
	if tailCol != 0 {
		for ; col < 7; col++ {
			x := pad + col*cellPitch
			y := gridTop + row*cellPitch
			drawDashedRoundedRectBorder(img, x, y, cellSize, cellSize, cellRadius, 1*s, colorFaint)
		}
	}

	// Three metrics in a row: big value, small caption beneath.
	metrics := []struct {
		value, caption, delta string
		deltaColor            color.RGBA
	}{
		{fmt.Sprintf("%d", stats.TotalPages), config.TotalLabel, signedInt(stats.TotalPagesDelta), deltaColor(float64(stats.TotalPagesDelta))},
		{trimFloat(stats.AvgPerDay), config.PerDayLabel, signedFloat(stats.AvgPerDayDelta), deltaColor(stats.AvgPerDayDelta)},
		{fmt.Sprintf("%d", stats.Streak), config.StreakLabel, "", colorMuted},
	}
	colW := gridW / 3
	for i, m := range metrics {
		mx := pad + i*colW
		g.drawTextWithFont(img, g.titleFont, m.value, mx, valueY, colorInk, 22*scale, false)
		if m.delta != "" {
			dx := mx + g.measureTitle(m.value, 22*scale) + 8*scale
			g.drawTextAt(img, m.delta, dx, valueY, m.deltaColor, 13*scale, false)
		}
		g.drawTextAt(img, m.caption, mx, captionY, colorMuted, 12*scale, false)
	}

	// Khatm card: only after the first full read-through.
	if showKhatm {
		drawRoundedRect(img, pad, khatmTop, gridW, khatmH, 10*s, colorSurface)
		innerX := pad + 16*s
		khatm := fmt.Sprintf("%s %d", config.KhatmLabel, stats.KhatmCount)
		g.drawTextWithFont(img, g.titleFont, khatm, innerX, khatmTop+22*s, colorGilt, 15*scale, false)
		allTime := fmt.Sprintf(config.AllTimeLabel, stats.TotalAllTime, config.PagesUnit)
		g.drawTextAt(img, allTime, innerX, khatmTop+42*s, colorMuted, 13*scale, false)
	}

	buf := &bytes.Buffer{}
	if err := png.Encode(buf, img); err != nil {
		return nil, fmt.Errorf("encode png: %w", err)
	}
	return buf.Bytes(), nil
}

// drawDayCell renders one calendar square. A day with no pages is a faint filled
// tile (the reminder came, nothing was read); a day with pages is gilt-scaled by
// how close it came to the goal, with the count printed on top.
func (g *Generator) drawDayCell(img *image.RGBA, x, y, pages, gilt int) {
	if pages <= 0 {
		drawRoundedRect(img, x, y, cellSize, cellSize, cellRadius, colorSurface)
		drawRoundedRectBorder(img, x, y, cellSize, cellSize, cellRadius, 1*scale, colorBorder)
		return
	}
	t := float64(pages) / float64(gilt)
	if t > 1 {
		t = 1
	}
	fill := lerpColor(rampLight, rampDark, t)
	drawRoundedRect(img, x, y, cellSize, cellSize, cellRadius, fill)
	textColor := colorInk
	if t > 0.6 { // dark gilt tiles need light ink for contrast
		textColor = colorSurface
	}
	g.drawCellText(img, fmt.Sprintf("%d", pages), x+cellSize/2, y+cellSize/2, textColor, 14*scale)
}

// --- Drawing helpers ---

func fillRect(img *image.RGBA, x, y, w, h int, c color.RGBA) {
	for dy := 0; dy < h; dy++ {
		for dx := 0; dx < w; dx++ {
			img.Set(x+dx, y+dy, c)
		}
	}
}

func drawRoundedRect(img *image.RGBA, x, y, w, h, r int, c color.RGBA) {
	for dy := 0; dy < h; dy++ {
		for dx := 0; dx < w; dx++ {
			if a := rectCoverage(dx, dy, w, h, r); a > 0 {
				setBlended(img, x+dx, y+dy, c, a)
			}
		}
	}
}

// setBlended alpha-composites c over the existing (opaque) pixel, so rounded
// corners get a smooth 1px falloff instead of a hard staircase edge.
func setBlended(img *image.RGBA, x, y int, c color.RGBA, alpha float64) {
	if alpha >= 1 {
		img.Set(x, y, c)
		return
	}
	dst := img.RGBAAt(x, y)
	blend := func(s, d uint8) uint8 {
		return uint8(float64(s)*alpha + float64(d)*(1-alpha))
	}
	img.Set(x, y, color.RGBA{R: blend(c.R, dst.R), G: blend(c.G, dst.G), B: blend(c.B, dst.B), A: 255})
}

// rectCoverage is inRoundedRect's anti-aliased counterpart: corner pixels get a
// fractional coverage (smooth falloff over ~1px) instead of a boolean in/out.
func rectCoverage(dx, dy, w, h, r int) float64 {
	if dx < 0 || dy < 0 || dx >= w || dy >= h {
		return 0
	}
	corners := [][2]int{
		{r, r},
		{w - r - 1, r},
		{r, h - r - 1},
		{w - r - 1, h - r - 1},
	}
	for _, corner := range corners {
		cx, cy := corner[0], corner[1]
		inCornerX := (dx <= cx && cx == r) || (dx >= cx && cx == w-r-1)
		inCornerY := (dy <= cy && cy == r) || (dy >= cy && cy == h-r-1)
		if inCornerX && inCornerY {
			ddx := float64(dx - cx)
			ddy := float64(dy - cy)
			dist := math.Sqrt(ddx*ddx+ddy*ddy) - float64(r)
			return clamp01(0.5 - dist)
		}
	}
	return 1
}

func clamp01(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

func drawRoundedRectBorder(img *image.RGBA, x, y, w, h, r, bw int, c color.RGBA) {
	for dy := 0; dy < h; dy++ {
		for dx := 0; dx < w; dx++ {
			outer := rectCoverage(dx, dy, w, h, r)
			inner := rectCoverage(dx-bw, dy-bw, w-2*bw, h-2*bw, maxI(0, r-bw))
			if ring := outer * (1 - inner); ring > 0 {
				setBlended(img, x+dx, y+dy, c, ring)
			}
		}
	}
}

// drawDashedRoundedRectBorder strokes a rounded outline, skipping pixels along the
// perimeter so the edge reads as a dashed border — the "future day" state.
func drawDashedRoundedRectBorder(img *image.RGBA, x, y, w, h, r, bw int, c color.RGBA) {
	const dash = 4 * scale
	for dy := 0; dy < h; dy++ {
		for dx := 0; dx < w; dx++ {
			if !inRoundedRect(dx, dy, w, h, r) || inRoundedRect(dx-bw, dy-bw, w-2*bw, h-2*bw, maxI(0, r-bw)) {
				continue
			}
			// A perimeter coordinate; dash by position along the top/bottom (dx)
			// or the sides (dy), whichever edge this pixel sits on.
			along := dx + dy
			if (along/dash)%2 == 0 {
				img.Set(x+dx, y+dy, c)
			}
		}
	}
}

func inRoundedRect(dx, dy, w, h, r int) bool {
	if dx < 0 || dy < 0 || dx >= w || dy >= h {
		return false
	}
	corners := [][2]int{
		{r, r},
		{w - r - 1, r},
		{r, h - r - 1},
		{w - r - 1, h - r - 1},
	}
	for _, corner := range corners {
		cx, cy := corner[0], corner[1]
		inCornerX := (dx <= cx && cx == r) || (dx >= cx && cx == w-r-1)
		inCornerY := (dy <= cy && cy == r) || (dy >= cy && cy == h-r-1)
		if inCornerX && inCornerY {
			ddx := float64(dx - cx)
			ddy := float64(dy - cy)
			if ddx*ddx+ddy*ddy > float64(r*r) {
				return false
			}
		}
	}
	return true
}

func (g *Generator) drawTextWithFont(img *image.RGBA, f *opentype.Font, text string, x, y int, c color.RGBA, size float64, centered bool) {
	if f == nil {
		return
	}
	face, err := opentype.NewFace(f, &opentype.FaceOptions{
		Size:    size,
		DPI:     72,
		Hinting: font.HintingFull,
	})
	if err != nil {
		return
	}
	defer face.Close()

	twPx := int(font.MeasureString(face, text) >> 6)
	ascent := int(face.Metrics().Ascent >> 6)

	px := x
	if centered {
		px = x - twPx/2
	}
	py := y - ascent/2 + ascent

	d := &font.Drawer{
		Dst:  img,
		Src:  image.NewUniform(c),
		Face: face,
		Dot:  fixed.P(px, py),
	}
	d.DrawString(text)
}

func (g *Generator) drawTextAt(img *image.RGBA, text string, x, y int, c color.RGBA, size float64, centered bool) {
	if g.font == nil {
		return
	}
	face := truetype.NewFace(g.font, &truetype.Options{Size: size, DPI: 72})
	defer face.Close()

	ctx := freetype.NewContext()
	ctx.SetDPI(72)
	ctx.SetFont(g.font)
	ctx.SetFontSize(size)
	ctx.SetClip(img.Bounds())
	ctx.SetDst(img)
	ctx.SetSrc(image.NewUniform(c))

	twPx := int(font.MeasureString(face, text) >> 6)
	ascent := int(face.Metrics().Ascent >> 6)

	px := x
	if centered {
		px = x - twPx/2
	}
	pt := freetype.Pt(px, y-ascent/2+ascent)
	_, _ = ctx.DrawString(text, pt)
}

func (g *Generator) drawCellText(img *image.RGBA, text string, cx, cy int, c color.RGBA, size float64) {
	if g.font == nil {
		return
	}
	face := truetype.NewFace(g.font, &truetype.Options{Size: size, DPI: 72})
	defer face.Close()

	ctx := freetype.NewContext()
	ctx.SetDPI(72)
	ctx.SetFont(g.font)
	ctx.SetFontSize(size)
	ctx.SetClip(img.Bounds())
	ctx.SetDst(img)
	ctx.SetSrc(image.NewUniform(c))

	twPx := int(font.MeasureString(face, text) >> 6)
	metrics := face.Metrics()
	ascent := int(metrics.Ascent >> 6)
	descent := int(metrics.Descent >> 6)
	textH := ascent + descent

	px := cx - twPx/2
	py := cy - textH/2 + ascent
	_, _ = ctx.DrawString(text, freetype.Pt(px, py))
}

// measureTitle returns the pixel width of text in the Unbounded title face, so a
// delta chip can be placed just past the metric value it annotates.
func (g *Generator) measureTitle(text string, size float64) int {
	if g.titleFont == nil {
		return 0
	}
	face, err := opentype.NewFace(g.titleFont, &opentype.FaceOptions{Size: size, DPI: 72, Hinting: font.HintingFull})
	if err != nil {
		return 0
	}
	defer face.Close()
	return int(font.MeasureString(face, text) >> 6)
}

// signedInt renders a delta chip label like "+8" / "−3"; zero yields no chip.
// Uses the true minus sign (U+2212) to match the design.
func signedInt(d int) string {
	switch {
	case d > 0:
		return fmt.Sprintf("+%d", d)
	case d < 0:
		return fmt.Sprintf("−%d", -d)
	default:
		return ""
	}
}

// signedFloat is signedInt for the one-decimal average delta; a delta that rounds
// to 0.0 yields no chip.
func signedFloat(d float64) string {
	r := fmt.Sprintf("%.1f", d)
	switch {
	case r == "0.0" || r == "-0.0":
		return ""
	case d > 0:
		return "+" + r
	default:
		return "−" + r[1:] // drop the ASCII '-', prepend the real minus
	}
}

func deltaColor(v float64) color.RGBA {
	if v < 0 {
		return colorAccent
	}
	return colorMoss
}

// --- Colour, date & number helpers ---

// computeCap is the pages-per-day that saturates the gilt ramp: a full daily goal
// reads as the densest tile. Falls back to 5 when the goal is unknown.
func computeCap(dailyGoal int) int {
	if dailyGoal <= 0 {
		return 5
	}
	return dailyGoal
}

func lerpColor(a, b color.RGBA, t float64) color.RGBA {
	if t < 0 {
		t = 0
	}
	if t > 1 {
		t = 1
	}
	return color.RGBA{
		R: uint8(float64(a.R) + (float64(b.R)-float64(a.R))*t),
		G: uint8(float64(a.G) + (float64(b.G)-float64(a.G))*t),
		B: uint8(float64(a.B) + (float64(b.B)-float64(a.B))*t),
		A: 255,
	}
}

// formatDateRange renders "23 июня – 22 июля" from localized month names, day
// first for every language (British style keeps one code path).
func formatDateRange(start, end time.Time, months []string) string {
	sm := monthName(months, start.Month())
	em := monthName(months, end.Month())
	return fmt.Sprintf("%d %s – %d %s", start.Day(), sm, end.Day(), em)
}

func monthName(months []string, m time.Month) string {
	i := int(m) - 1
	if i < 0 || i >= len(months) {
		return m.String()
	}
	return months[i]
}

// trimFloat prints one decimal, dropping a trailing ".0" so "2.0" reads as "2".
func trimFloat(v float64) string {
	s := fmt.Sprintf("%.1f", v)
	if len(s) > 2 && s[len(s)-2:] == ".0" {
		return s[:len(s)-2]
	}
	return s
}

func normalizeUTC(t time.Time) time.Time {
	return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.UTC)
}

// calendarLayout returns how many calendar rows the grid needs and, if the
// window doesn't end exactly on a week boundary, which column the last real
// day landed in (tailCol) — the columns after it get a dashed "future" cell.
// tailCol == 0 means the last day filled the final column of a row exactly,
// so no extra row of future-day placeholders is drawn.
func calendarLayout(startDow, totalDays int) (rows, tailCol int) {
	slots := startDow + totalDays
	rows = (slots + 6) / 7
	tailCol = slots % 7
	return rows, tailCol
}

func mondayBasedWeekday(t time.Time) int {
	wd := int(t.Weekday())
	if wd == 0 {
		return 6 // Sunday -> 6
	}
	return wd - 1
}

func maxI(a, b int) int {
	if a > b {
		return a
	}
	return b
}
