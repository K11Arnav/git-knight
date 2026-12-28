package render

import (
	"bytes"
	"encoding/xml"
	"errors"
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/K11Arnav/git-knight/internal/annotations"
	"github.com/K11Arnav/git-knight/internal/calendar"
	"github.com/K11Arnav/git-knight/internal/knight"
)

// Theme selects the color palette used to render the contribution board and tour overlays.
type Theme string

const (
	ThemeLight Theme = "light"
	ThemeDark  Theme = "dark"
)

// Options configures SVG rendering.
type Options struct {
	Theme          Theme
	Animated       bool
	Loop           bool
	RandomStart    bool // Let supporting browsers choose an opening tour on load.
	AnnotationMode annotations.Mode
	Username       string
}

const (
	cellSize     = 12.0
	cellGap      = 3.0
	pitch        = cellSize + cellGap // 15.0
	cellRadius   = 2.5
	padLeft      = 30.0
	padRight     = 28.0
	padTop       = 30.0
	padBottom    = 22.0
	badgeCircleR = 7.4

	animLeadIn       = 0.55
	animStepDur      = 0.95
	animTailFinite   = 1.65
	animTailLoop     = 3.40
	animLoopFadeSecs = 1.00

	minMonthLabelGap = 26.0
	fontFamily       = "-apple-system,BlinkMacSystemFont,Segoe UI,Helvetica,Arial,sans-serif"
)

type palette struct {
	levels         [5]string
	level0Alt      string // subtle alternating checkerboard tone for zero-activity cells
	cellStroke     string
	mutedText      string
	visitedStroke  string
	visitedOpacity float64
	trailStroke    string
	trailOpacity   float64
	knightFill     string
	knightHalo     string
	knightHaloW    float64
	knightShadow   string
	accents        map[annotations.Kind]string
}

func paletteFor(t Theme) palette {
	if t == ThemeDark {
		return palette{
			// Tournament forest-green dark theme inspired by #316749 + #e7e7e2 board.
			levels:         [5]string{"#171e1a", "#223b2d", "#2c573f", "#3c7a57", "#66a882"},
			level0Alt:      "#1c2420",
			cellStroke:     "rgba(231,231,226,0.06)",
			mutedText:      "#8a9990",
			visitedStroke:  "#d8ddd6",
			visitedOpacity: 0.68,
			trailStroke:    "#d8ddd6",
			trailOpacity:   0.26,
			knightFill:     "#f5f5f2",
			knightHalo:     "#141b17",
			knightHaloW:    1.6,
			knightShadow:   "rgba(0,0,0,0.48)",
			accents: map[annotations.Kind]string{
				annotations.KindBrilliant:  "#26c2a3",
				annotations.KindGreat:      "#749bbf",
				annotations.KindBest:       "#96bc4b",
				annotations.KindInaccuracy: "#f7c631",
				annotations.KindMistake:    "#e6912c",
				annotations.KindBlunder:    "#ca3431",
			},
		}
	}
	return palette{
		// Classic tournament forest-green (#316749) & warm parchment (#eaeae4) palette.
		levels:         [5]string{"#ecece7", "#c4dac9", "#84b395", "#4c8b67", "#316749"},
		level0Alt:      "#e2e5de",
		cellStroke:     "rgba(49,103,73,0.09)",
		mutedText:      "#5c6b61",
		visitedStroke:  "#2b5b40",
		visitedOpacity: 0.76,
		trailStroke:    "#2b5b40",
		trailOpacity:   0.28,
		knightFill:     "#3a3d3b",
		knightHalo:     "#f8f8f5",
		knightHaloW:    1.6,
		knightShadow:   "rgba(24,42,32,0.26)",
		accents: map[annotations.Kind]string{
			annotations.KindBrilliant:  "#26c2a3",
			annotations.KindGreat:      "#5c8bb0",
			annotations.KindBest:       "#81b64c",
			annotations.KindInaccuracy: "#f0c132",
			annotations.KindMistake:    "#e6912c",
			annotations.KindBlunder:    "#ca3431",
		},
	}
}

func (p palette) accentFor(kind annotations.Kind) string {
	if c, ok := p.accents[kind]; ok {
		return c
	}
	return p.visitedStroke
}

// Tour pairs a planned path with its landing badges.
type Tour struct {
	Route       knight.Route
	Annotations []annotations.Annotation
}

// Render builds a self-contained, GitHub-safe SVG depicting the contribution board
// and the simulated knight tour.
func Render(board *calendar.Board, route knight.Route, annots []annotations.Annotation, opts Options) ([]byte, error) {
	return RenderTours(board, []Tour{{route, annots}}, opts)
}

// RenderTours shares the board and step timing across equally long tours.
// Static and reduced-motion views show the first tour's final position.
func RenderTours(board *calendar.Board, tours []Tour, opts Options) ([]byte, error) {
	if board == nil || board.Width <= 0 || board.Height != 7 {
		return nil, errors.New("board must be non-nil with positive width and height 7")
	}

	theme := opts.Theme
	if theme == "" {
		theme = ThemeLight
	}
	if theme != ThemeLight && theme != ThemeDark {
		return nil, fmt.Errorf("unknown theme %q (want light or dark)", opts.Theme)
	}

	if len(tours) == 0 {
		return nil, errors.New("at least one tour is required")
	}
	route := tours[0].Route
	animated := opts.Animated && len(route.Steps) > 0
	if !animated || !opts.Loop {
		tours = tours[:1]
	}
	for _, tour := range tours {
		if len(tour.Route.Steps) != len(route.Steps) {
			return nil, errors.New("all tours must have the same move count")
		}
		if n := len(tour.Annotations); n != 0 && n != len(route.Steps) {
			return nil, fmt.Errorf("annotations length %d must be 0 or match route steps length %d", n, len(route.Steps))
		}
	}

	pal := paletteFor(theme)
	gridW := float64(board.Width)*pitch - cellGap
	gridH := 7.0*pitch - cellGap
	viewW := padLeft + gridW + padRight
	viewH := padTop + gridH + padBottom
	viewWInt := int(math.Round(viewW))
	viewHInt := int(math.Round(viewH))

	username := strings.TrimSpace(opts.Username)
	if username == "" {
		username = strings.TrimSpace(board.Username)
	}

	timing := computeTiming(len(route.Steps), opts.Loop)

	var buf bytes.Buffer
	buf.Grow(8192 + len(route.Steps)*512)

	fmt.Fprintf(&buf,
		`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 %d %d" width="%d" height="%d" role="img" aria-labelledby="gk-title gk-desc">`+"\n",
		viewWInt, viewHInt, viewWInt, viewHInt,
	)

	titleText, descText := buildAccessibleText(username, board.TotalContributions, len(route.Steps), opts.AnnotationMode)
	if animated && opts.Loop {
		descText += fmt.Sprintf(" Loops through %d tours.", len(tours))
	}
	fmt.Fprintf(&buf, "  <title id=\"gk-title\">%s</title>\n", escapeXML(titleText))
	fmt.Fprintf(&buf, "  <desc id=\"gk-desc\">%s</desc>\n", escapeXML(descText))

	buf.WriteString("  <style>\n")
	writeCSS(&buf, pal, tours, animated, opts, timing)
	buf.WriteString("  </style>\n")

	// Month and weekday labels.
	writeMonthLabels(&buf, board)
	writeWeekdayLabels(&buf)

	// Contribution calendar grid (only valid cells).
	buf.WriteString("  <g class=\"gk-grid\">\n")
	for x := 0; x < board.Width && x < len(board.Cells); x++ {
		for y := 0; y < board.Height && y < len(board.Cells[x]); y++ {
			cell := board.Cells[x][y]
			if !cell.Valid {
				continue
			}
			level := int(cell.Intensity)
			if level < 0 {
				level = 0
			} else if level > 4 {
				level = 4
			}
			fill := pal.levels[level]
			if level == 0 && (x+y)%2 == 1 && pal.level0Alt != "" {
				fill = pal.level0Alt
			}
			fmt.Fprintf(&buf,
				"    <rect class=\"gk-cell\" x=\"%.1f\" y=\"%.1f\" width=\"%.1f\" height=\"%.1f\" rx=\"%.1f\" fill=\"%s\"/>\n",
				cellX(x), cellY(y), cellSize, cellSize, cellRadius, fill,
			)
		}
	}
	buf.WriteString("  </g>\n")

	for i, tour := range tours {
		writeOverlay(&buf, pal, tour, i, animated, viewW)
	}

	// Footer caption and muted intensity legend.
	writeFooter(&buf, pal, gridW, len(route.Steps), opts.AnnotationMode)

	buf.WriteString("</svg>\n")
	return buf.Bytes(), nil
}

func writeOverlay(buf *bytes.Buffer, pal palette, tour Tour, index int, animated bool, viewW float64) {
	route, annots := tour.Route, tour.Annotations
	hasKnight := route.HasStart || len(route.Steps) > 0
	var startCoord, endCoord calendar.Coord
	if len(route.Steps) > 0 {
		if route.HasStart {
			startCoord = route.Start
		} else {
			startCoord = route.Steps[0].From
		}
		endCoord = route.Steps[len(route.Steps)-1].To
	} else if route.HasStart {
		startCoord = route.Start
		endCoord = route.Start
	}

	visitedList, visitedStepIdx := collectFirstVisits(startCoord, hasKnight, route.Steps)
	// Without animations, only the first overlay should be visible.
	opacity := 0
	if index == 0 {
		opacity = 1
	}
	fmt.Fprintf(buf, "  <g class=\"gk-tour gk-route-%d\" opacity=\"%d\">\n", index, opacity)

	// Visited cell outlines (start cell first, then each newly visited cell).
	for i, c := range visitedList {
		cls := fmt.Sprintf("gk-visited gk-v-%d", visitedStepIdx[i])
		if i == 0 {
			cls = "gk-visited gk-v-start"
		}
		fmt.Fprintf(buf,
			"    <rect class=\"%s\" x=\"%.1f\" y=\"%.1f\" width=\"%.1f\" height=\"%.1f\" rx=\"%.1f\"/>\n",
			cls, cellX(c.X), cellY(c.Y), cellSize, cellSize, cellRadius,
		)
	}

	// Subtle dashed jump trails (quadratic Bezier arcs).
	for i, step := range route.Steps {
		d := arcPath(step.From, step.To)
		fmt.Fprintf(buf, "    <path class=\"gk-trail gk-t-%d\" d=\"%s\"/>\n", i, d)
	}

	// Subtle landing highlight pulses (animated mode only).
	if animated {
		for i, step := range route.Steps {
			accent := pal.visitedStroke
			if len(annots) > 0 {
				accent = pal.accentFor(annots[i].Kind)
			}
			fmt.Fprintf(buf,
				"    <rect class=\"gk-pulse gk-p-%d\" x=\"%.1f\" y=\"%.1f\" width=\"%.1f\" height=\"%.1f\" rx=\"%.1f\" fill=\"%s\" stroke=\"%s\" stroke-width=\"1.2\"/>\n",
				i, cellX(step.To.X), cellY(step.To.Y), cellSize, cellSize, cellRadius, accent, accent,
			)
		}
	}

	// Start position dot marker.
	if hasKnight {
		fmt.Fprintf(buf,
			"    <circle class=\"gk-start-dot\" cx=\"%.2f\" cy=\"%.2f\" r=\"1.8\"/>\n",
			centerX(startCoord.X), centerY(startCoord.Y),
		)
	}

	// Custom vector Staunton chess knight with grounded shadow.
	if hasKnight {
		endX := centerX(endCoord.X)
		endY := centerY(endCoord.Y)
		fmt.Fprintf(buf, "    <g class=\"gk-knight-pos\" transform=\"translate(%.2f, %.2f)\">\n", endX, endY)
		fmt.Fprintf(buf, "      <ellipse class=\"gk-knight-shadow\" cx=\"0\" cy=\"6.1\" rx=\"5.2\" ry=\"1.8\" fill=\"%s\"/>\n", pal.knightShadow)
		buf.WriteString("      <g class=\"gk-knight-hop\">\n")
		writeKnightGlyph(buf, pal)
		buf.WriteString("      </g>\n")
		buf.WriteString("    </g>\n")
	}

	// Annotation badges.
	if len(annots) > 0 && len(route.Steps) > 0 {
		if animated {
			for i, step := range route.Steps {
				writeBadge(buf, pal, step.To, annots[i], i, i == len(route.Steps)-1, viewW)
			}
		} else {
			last := len(route.Steps) - 1
			writeBadge(buf, pal, route.Steps[last].To, annots[last], last, true, viewW)
		}
	}

	buf.WriteString("  </g>\n")
}

type tourTiming struct {
	leadIn   float64
	stepDur  float64
	tailRest float64
	total    float64
	steps    int
}

func computeTiming(steps int, loop bool) tourTiming {
	tail := animTailFinite
	if loop {
		tail = animTailLoop
	}
	if steps <= 0 {
		return tourTiming{leadIn: animLeadIn, stepDur: animStepDur, tailRest: tail, total: 1}
	}
	return tourTiming{
		leadIn:   animLeadIn,
		stepDur:  animStepDur,
		tailRest: tail,
		total:    animLeadIn + float64(steps)*animStepDur + tail,
		steps:    steps,
	}
}

func (tm tourTiming) stepTimes(i int) (tStart, tLift, tMid, tLand, tEnd float64) {
	tStart = tm.leadIn + float64(i)*tm.stepDur
	tLift = tStart + 0.06*tm.stepDur
	tMid = tStart + 0.27*tm.stepDur
	tLand = tStart + 0.48*tm.stepDur
	tEnd = tStart + tm.stepDur
	return
}

func (tm tourTiming) pct(t float64) string {
	if tm.total <= 0 {
		return "0.000%"
	}
	v := t / tm.total * 100.0
	if v < 0 {
		v = 0
	} else if v > 100 {
		v = 100
	}
	return fmt.Sprintf("%.3f%%", v)
}

func writeCSS(buf *bytes.Buffer, pal palette, tours []Tour, animated bool, opts Options, tm tourTiming) {
	fmt.Fprintf(buf, "    .gk-label { font-family: %s; font-size: 9px; fill: %s; }\n", fontFamily, pal.mutedText)
	fmt.Fprintf(buf, "    .gk-footer { font-family: %s; font-size: 9px; fill: %s; }\n", fontFamily, pal.mutedText)
	fmt.Fprintf(buf, "    .gk-cell { stroke: %s; stroke-width: 1; }\n", pal.cellStroke)
	fmt.Fprintf(buf, "    .gk-visited { fill: none; stroke: %s; stroke-width: 1.35; opacity: %.2f; }\n", pal.visitedStroke, pal.visitedOpacity)
	fmt.Fprintf(buf, "    .gk-trail { fill: none; stroke: %s; stroke-width: 1.1; stroke-dasharray: 2.2 2.6; stroke-linecap: round; opacity: %.2f; }\n", pal.trailStroke, pal.trailOpacity)
	fmt.Fprintf(buf, "    .gk-start-dot { fill: %s; opacity: 0.55; }\n", pal.visitedStroke)
	fmt.Fprintf(buf, "    .gk-badge-sym { font-family: %s; font-size: 8.5px; font-weight: 800; fill: #ffffff; }\n", fontFamily)

	if !animated {
		return
	}

	iter := "1"
	fillMode := "forwards"
	if opts.Loop {
		iter = "infinite"
		fillMode = "both"
	}
	dur := fmt.Sprintf("%.2fs", tm.total)

	// Base animated states.
	fmt.Fprintf(buf, "    .gk-pulse { opacity: 0; pointer-events: none; }\n")
	fmt.Fprintf(buf, "    .gk-badge { opacity: 0; }\n")
	fmt.Fprintf(buf, "    .gk-knight-hop { transform-origin: 0px 0px; }\n")
	fmt.Fprintf(buf, "    .gk-knight-shadow { transform-origin: 0px 6.1px; }\n")

	// Each overlay is visible for one slot of the full cycle. All child
	// animations share a one-slot clock, including on subsequent cycles.
	if opts.Loop {
		cycle := tourTiming{total: tm.total * float64(len(tours))}
		fmt.Fprintf(buf, "    @keyframes gk-loop-fade { 0%%, %s { opacity: 1; visibility: visible; } %s, 100%% { opacity: 0; visibility: hidden; } }\n",
			cycle.pct(tm.total-animLoopFadeSecs), cycle.pct(tm.total-0.08))
		for i := range tours {
			fmt.Fprintf(buf, "    .gk-route-%d { animation: gk-loop-fade %.2fs linear %.2fs infinite; }\n",
				i, cycle.total, float64(i)*tm.total)
		}
		// A named random value offsets every overlay by the same whole
		// number of slots. The per-step animations thus stay synchronized.
		if opts.RandomStart && len(tours) > 1 {
			fmt.Fprintf(buf, "    @supports (animation-delay: random(--gk-start, 0s, 1s, 1s)) {\n")
			for i := range tours {
				fmt.Fprintf(buf, "      .gk-route-%d { animation-delay: calc(%.2fs - random(--gk-start, 0s, %.2fs, %.2fs)); }\n",
					i, float64(i)*tm.total, cycle.total-tm.total, tm.total)
			}
			buf.WriteString("    }\n")
		}
	}

	for index, tour := range tours {
		route := tour.Route
		startCoord := route.Steps[0].From
		endCoord := route.Steps[len(route.Steps)-1].To
		fmt.Fprintf(buf, "    .gk-route-%d .gk-knight-pos { animation: gk-move-%d %s linear %s %s; }\n", index, index, dur, iter, fillMode)
		fmt.Fprintf(buf, "    @keyframes gk-move-%d {\n", index)
		fmt.Fprintf(buf, "      0%% { transform: translate(%.2fpx, %.2fpx); }\n", centerX(startCoord.X), centerY(startCoord.Y))
		for i, step := range route.Steps {
			_, tLift, _, tLand, _ := tm.stepTimes(i)
			fmt.Fprintf(buf, "      %s { transform: translate(%.2fpx, %.2fpx); animation-timing-function: cubic-bezier(0.22, 1, 0.36, 1); }\n",
				tm.pct(tLift), centerX(step.From.X), centerY(step.From.Y))
			fmt.Fprintf(buf, "      %s { transform: translate(%.2fpx, %.2fpx); }\n",
				tm.pct(tLand), centerX(step.To.X), centerY(step.To.Y))
		}
		fmt.Fprintf(buf, "      100%% { transform: translate(%.2fpx, %.2fpx); }\n", centerX(endCoord.X), centerY(endCoord.Y))
		buf.WriteString("    }\n")
	}

	route := tours[0].Route
	// Vertical hop arc keyframes.
	fmt.Fprintf(buf, "    .gk-knight-hop { animation: gk-hop %s linear %s %s; }\n", dur, iter, fillMode)
	buf.WriteString("    @keyframes gk-hop {\n")
	buf.WriteString("      0% { transform: translateY(0px) scale(1); }\n")
	for i := range route.Steps {
		_, tLift, tMid, tLand, _ := tm.stepTimes(i)
		fmt.Fprintf(buf, "      %s { transform: translateY(0px) scale(1); animation-timing-function: ease-out; }\n", tm.pct(tLift))
		fmt.Fprintf(buf, "      %s { transform: translateY(-9.5px) scale(1.18); animation-timing-function: ease-in; }\n", tm.pct(tMid))
		fmt.Fprintf(buf, "      %s { transform: translateY(0px) scale(1); }\n", tm.pct(tLand))
	}
	buf.WriteString("      100% { transform: translateY(0px) scale(1); }\n")
	buf.WriteString("    }\n")

	// Ground shadow scaling synced with hop.
	fmt.Fprintf(buf, "    .gk-knight-shadow { animation: gk-shadow %s linear %s %s; }\n", dur, iter, fillMode)
	buf.WriteString("    @keyframes gk-shadow {\n")
	buf.WriteString("      0% { transform: scale(1); opacity: 1; }\n")
	for i := range route.Steps {
		_, tLift, tMid, tLand, _ := tm.stepTimes(i)
		fmt.Fprintf(buf, "      %s { transform: scale(1); opacity: 1; animation-timing-function: ease-out; }\n", tm.pct(tLift))
		fmt.Fprintf(buf, "      %s { transform: scale(0.72); opacity: 0.45; animation-timing-function: ease-in; }\n", tm.pct(tMid))
		fmt.Fprintf(buf, "      %s { transform: scale(1); opacity: 1; }\n", tm.pct(tLand))
	}
	buf.WriteString("      100% { transform: scale(1); opacity: 1; }\n")
	buf.WriteString("    }\n")

	// Newly visited cell outlines (start cell index 0 stays visible from 0%).
	for i := range route.Steps {
		_, _, _, tLand, _ := tm.stepTimes(i)
		fmt.Fprintf(buf, "    .gk-v-%d { opacity: 0; animation: gk-vk-%d %s linear %s %s; }\n", i, i, dur, iter, fillMode)
		fmt.Fprintf(buf, "    @keyframes gk-vk-%d { 0%% { opacity: 0; } %s { opacity: 0; } %s { opacity: %.2f; } 100%% { opacity: %.2f; } }\n",
			i, tm.pct(tLand-0.04), tm.pct(tLand+0.06), pal.visitedOpacity, pal.visitedOpacity)
	}

	// Progressive trail segments and landing pulses.
	for i := range route.Steps {
		_, _, _, tLand, _ := tm.stepTimes(i)
		fmt.Fprintf(buf, "    .gk-t-%d { opacity: 0; animation: gk-tk-%d %s linear %s %s; }\n", i, i, dur, iter, fillMode)
		fmt.Fprintf(buf, "    @keyframes gk-tk-%d { 0%% { opacity: 0; } %s { opacity: 0; } %s { opacity: %.2f; } 100%% { opacity: %.2f; } }\n",
			i, tm.pct(tLand-0.06), tm.pct(tLand+0.06), pal.trailOpacity, pal.trailOpacity)

		fmt.Fprintf(buf, "    .gk-p-%d { animation: gk-pk-%d %s linear %s %s; }\n", i, i, dur, iter, fillMode)
		fmt.Fprintf(buf, "    @keyframes gk-pk-%d { 0%% { opacity: 0; } %s { opacity: 0; } %s { opacity: 0.42; } %s { opacity: 0.18; } %s { opacity: 0; } 100%% { opacity: 0; } }\n",
			i, tm.pct(tLand-0.02), tm.pct(tLand+0.04), tm.pct(tLand+0.30), tm.pct(tLand+0.44))
	}

	// Landing badges share step timing across all routes.
	lastIdx := len(route.Steps) - 1
	for i := range route.Steps {
		_, _, _, tLand, tEnd := tm.stepTimes(i)
		fmt.Fprintf(buf, "    .gk-b-%d { animation: gk-bk-%d %s linear %s %s; }\n", i, i, dur, iter, fillMode)
		if i == lastIdx {
			fmt.Fprintf(buf,
				"    @keyframes gk-bk-%d { 0%% { opacity: 0; transform: scale(0.35); } %s { opacity: 0; transform: scale(0.35); animation-timing-function: cubic-bezier(0.22, 1.4, 0.36, 1); } %s { opacity: 1; transform: scale(1.14); animation-timing-function: ease-out; } %s { opacity: 1; transform: scale(1); } 100%% { opacity: 1; transform: scale(1); } }\n",
				i, tm.pct(tLand-0.02), tm.pct(tLand+0.08), tm.pct(tLand+0.15))
		} else {
			fmt.Fprintf(buf,
				"    @keyframes gk-bk-%d { 0%% { opacity: 0; transform: scale(0.35); } %s { opacity: 0; transform: scale(0.35); animation-timing-function: cubic-bezier(0.22, 1.4, 0.36, 1); } %s { opacity: 1; transform: scale(1.14); animation-timing-function: ease-out; } %s { opacity: 1; transform: scale(1); } %s { opacity: 1; transform: scale(1); } %s { opacity: 0; transform: scale(0.88); } 100%% { opacity: 0; transform: scale(0.88); } }\n",
				i, tm.pct(tLand-0.02), tm.pct(tLand+0.08), tm.pct(tLand+0.15), tm.pct(tEnd-0.09), tm.pct(tEnd-0.01))
		}
	}

	// Respect reduced motion preference by resting in the final state.
	buf.WriteString("    @media (prefers-reduced-motion: reduce) {\n")
	// Fall back to the opacity and position attributes on each SVG group.
	buf.WriteString("      .gk-tour, .gk-tour * { animation: none !important; }\n")
	fmt.Fprintf(buf, "      .gk-visited { opacity: %.2f; }\n", pal.visitedOpacity)
	fmt.Fprintf(buf, "      .gk-trail { opacity: %.2f; }\n", pal.trailOpacity)
	buf.WriteString("      .gk-pulse { opacity: 0; }\n")
	buf.WriteString("      .gk-badge { opacity: 0; }\n")
	buf.WriteString("      .gk-badge-final { opacity: 1; transform: scale(1); }\n")
	buf.WriteString("    }\n")
}

func writeMonthLabels(buf *bytes.Buffer, board *calendar.Board) {
	buf.WriteString("  <g class=\"gk-months\">\n")
	lastLabelX := -1000.0
	var lastMonth time.Month

	for x := 0; x < board.Width && x < len(board.Cells); x++ {
		var labelTime time.Time
		found := false

		// Prefer the column where a month begins (day 1).
		for y := 0; y < board.Height && y < len(board.Cells[x]); y++ {
			cell := board.Cells[x][y]
			if !cell.Valid {
				continue
			}
			t, err := time.Parse("2006-01-02", cell.Date)
			if err != nil {
				continue
			}
			if t.Day() == 1 {
				labelTime = t
				found = true
				break
			}
			if !found && x == 0 {
				labelTime = t
				found = true
			}
		}

		if !found {
			continue
		}
		m := labelTime.Month()
		lx := cellX(x)
		if m != lastMonth && lx-lastLabelX >= minMonthLabelGap {
			fmt.Fprintf(buf, "    <text class=\"gk-label\" x=\"%.1f\" y=\"18\">%s</text>\n", lx, labelTime.Format("Jan"))
			lastLabelX = lx
			lastMonth = m
		}
	}
	buf.WriteString("  </g>\n")
}

func writeWeekdayLabels(buf *bytes.Buffer) {
	type wLabel struct {
		row  int
		text string
	}
	labels := []wLabel{
		{1, "Mon"},
		{3, "Wed"},
		{5, "Fri"},
	}
	buf.WriteString("  <g class=\"gk-weekdays\">\n")
	for _, wl := range labels {
		fmt.Fprintf(buf, "    <text class=\"gk-label\" x=\"24\" y=\"%.1f\" text-anchor=\"end\">%s</text>\n",
			cellY(wl.row)+cellSize/2+3.0, wl.text)
	}
	buf.WriteString("  </g>\n")
}

func writeKnightGlyph(buf *bytes.Buffer, pal palette) {
	// Hand-crafted Staunton chess knight silhouette facing right, centered at (0,0).
	const silhouette = "M -5.0 6.0 L 5.0 6.0 L 4.5 4.4 L 3.8 4.0 " +
		"C 4.0 2.3 2.5 0.9 1.4 0.2 " +
		"C 1.0 -0.1 1.0 -0.6 1.5 -0.9 " +
		"C 2.2 -0.4 3.3 -0.2 4.2 -0.4 " +
		"C 5.0 -0.6 5.3 -1.3 5.0 -2.1 " +
		"L 2.8 -4.4 " +
		"C 2.1 -5.1 1.1 -5.6 0.2 -5.7 " +
		"L -0.4 -7.2 L -1.5 -5.8 L -2.3 -6.8 L -2.9 -5.1 " +
		"C -4.8 -3.3 -5.1 0.2 -3.7 4.0 L -4.5 4.4 Z"
	fmt.Fprintf(buf,
		"        <path d=\"%s\" fill=\"%s\" stroke=\"%s\" stroke-width=\"%.1f\" stroke-linejoin=\"round\" paint-order=\"stroke\"/>\n",
		silhouette, pal.knightFill, pal.knightHalo, pal.knightHaloW,
	)
	// Subtle eye dot and collar notch to sharpen knight legibility at small sizes.
	fmt.Fprintf(buf, "        <circle cx=\"1.6\" cy=\"-3.7\" r=\"0.75\" fill=\"%s\"/>\n", pal.knightHalo)
	fmt.Fprintf(buf, "        <path d=\"M -3.9 4.4 L 3.9 4.4\" fill=\"none\" stroke=\"%s\" stroke-width=\"0.65\" opacity=\"0.55\"/>\n", pal.knightHalo)
}

type chessBadgeLayout struct {
	circleX float64
	circleY float64
	minX    float64
	maxX    float64
	minY    float64
	maxY    float64
}

func computeBadgeLayout(to calendar.Coord, _ annotations.Annotation, viewW float64) chessBadgeLayout {
	cx := centerX(to.X)
	cy := centerY(to.Y)

	// Classic Chess.com placement: circular badge perched on the top-right corner of the square.
	circleX := cx + 6.5
	circleY := cy - 6.5

	// Flip to top-left corner if perched on the right edge of the calendar.
	if circleX+badgeCircleR > viewW-6.0 {
		circleX = cx - 6.5
	}
	circleX = clamp(circleX, 6.0+badgeCircleR, viewW-6.0-badgeCircleR)

	return chessBadgeLayout{
		circleX: circleX,
		circleY: circleY,
		minX:    circleX - badgeCircleR,
		maxX:    circleX + badgeCircleR,
		minY:    circleY - badgeCircleR,
		maxY:    circleY + badgeCircleR,
	}
}

func writeBadge(
	buf *bytes.Buffer,
	pal palette,
	to calendar.Coord,
	ann annotations.Annotation,
	stepIdx int,
	isFinal bool,
	viewW float64,
) {
	lay := computeBadgeLayout(to, ann, viewW)
	accent := pal.accentFor(ann.Kind)
	cls := fmt.Sprintf("gk-badge gk-b-%d", stepIdx)
	if isFinal {
		cls += " gk-badge-final"
	}

	// Anchor statically at the Chess.com corner circle center so scale-pop animations
	// originate cleanly at (0, 0) across all browsers without transform-origin quirks.
	fmt.Fprintf(buf, "    <g transform=\"translate(%.2f, %.2f)\">\n", lay.circleX, lay.circleY)
	fmt.Fprintf(buf, "      <g class=\"%s\">\n", cls)
	fmt.Fprintf(buf, "        <title>%s (%s)</title>\n", escapeXML(ann.Label), escapeXML(ann.Symbol))
	fmt.Fprintf(buf,
		"        <circle cx=\"0\" cy=\"0\" r=\"%.1f\" fill=\"%s\" stroke=\"%s\" stroke-width=\"1.35\"/>\n",
		badgeCircleR, accent, pal.knightHalo,
	)
	fmt.Fprintf(buf,
		"        <text class=\"gk-badge-sym\" x=\"0\" y=\"3.0\" text-anchor=\"middle\">%s</text>\n",
		escapeXML(ann.Symbol),
	)
	buf.WriteString("      </g>\n")
	buf.WriteString("    </g>\n")
}

func writeFooter(buf *bytes.Buffer, pal palette, gridW float64, moveCount int, mode annotations.Mode) {
	buf.WriteString("  <g class=\"gk-footer-group\">\n")

	caption := footerCaption(moveCount, mode, gridW)
	fmt.Fprintf(buf, "    <text class=\"gk-footer\" x=\"%.1f\" y=\"146\">%s</text>\n", padLeft, escapeXML(caption))

	if gridW >= 150.0 {
		rightEdge := padLeft + gridW
		swSize := 8.0
		swGap := 2.5
		swRightEnd := rightEdge - 25.0
		fmt.Fprintf(buf, "    <text class=\"gk-footer\" x=\"%.1f\" y=\"146\" text-anchor=\"end\">More</text>\n", rightEdge)
		for i := 0; i < 5; i++ {
			sx := swRightEnd - float64(5-i)*swSize - float64(4-i)*swGap
			fmt.Fprintf(buf,
				"    <rect class=\"gk-cell\" x=\"%.1f\" y=\"139\" width=\"%.1f\" height=\"%.1f\" rx=\"1.8\" fill=\"%s\"/>\n",
				sx, swSize, swSize, pal.levels[i],
			)
		}
		lessX := swRightEnd - 5.0*swSize - 4.0*swGap - 4.0
		fmt.Fprintf(buf, "    <text class=\"gk-footer\" x=\"%.1f\" y=\"146\" text-anchor=\"end\">Less</text>\n", lessX)
	}

	buf.WriteString("  </g>\n")
}

func footerCaption(moveCount int, mode annotations.Mode, gridW float64) string {
	if gridW < 280.0 {
		return "git-knight · simulated"
	}
	if moveCount == 0 {
		return "git-knight · simulated tour (static)"
	}
	unit := "moves"
	if moveCount == 1 {
		unit = "move"
	}
	if mode == annotations.ModeHeuristic {
		return fmt.Sprintf("git-knight · simulated tour (%d %s, heuristic)", moveCount, unit)
	}
	if mode == annotations.ModeContributions {
		return fmt.Sprintf("git-knight · simulated tour (%d %s, contributions)", moveCount, unit)
	}
	return fmt.Sprintf("git-knight · simulated tour (%d %s)", moveCount, unit)
}

func buildAccessibleText(username string, totalContribs, moveCount int, mode annotations.Mode) (title, desc string) {
	if username != "" {
		title = fmt.Sprintf("git-knight tour for %s", username)
	} else {
		title = "git-knight simulated contribution calendar tour"
	}

	var b strings.Builder
	b.WriteString("Playful simulated chess knight tour (not a real chess engine evaluation)")
	if username != "" {
		fmt.Fprintf(&b, " across %s's contribution calendar", username)
	} else {
		b.WriteString(" across a contribution calendar")
	}
	fmt.Fprintf(&b, ": %d total contributions, %d", totalContribs, moveCount)
	if moveCount == 1 {
		b.WriteString(" move")
	} else {
		b.WriteString(" moves")
	}
	if mode == annotations.ModeHeuristic {
		b.WriteString(" with heuristic annotations")
	} else if mode == annotations.ModeContributions {
		b.WriteString(" with contribution-based annotations (busy days earn !!, ! or ✓; quiet days are drawn at random)")
	} else if mode == annotations.ModeRandom {
		b.WriteString(" with playful random annotations")
	}
	b.WriteByte('.')
	return title, b.String()
}

func collectFirstVisits(start calendar.Coord, hasStart bool, steps []knight.Step) ([]calendar.Coord, []int) {
	seen := make(map[calendar.Coord]bool, len(steps)+1)
	coords := make([]calendar.Coord, 0, len(steps)+1)
	stepIdx := make([]int, 0, len(steps)+1)

	if hasStart {
		seen[start] = true
		coords = append(coords, start)
		stepIdx = append(stepIdx, -1)
	}
	for i, step := range steps {
		if !seen[step.To] {
			seen[step.To] = true
			coords = append(coords, step.To)
			stepIdx = append(stepIdx, i)
		}
	}
	return coords, stepIdx
}

func arcPath(from, to calendar.Coord) string {
	x1, y1 := centerX(from.X), centerY(from.Y)
	x2, y2 := centerX(to.X), centerY(to.Y)
	mx := (x1 + x2) / 2.0
	my := (y1 + y2) / 2.0
	dx := x2 - x1
	dy := y2 - y1
	dist := math.Hypot(dx, dy)
	if dist == 0 {
		return fmt.Sprintf("M %.2f %.2f L %.2f %.2f", x1, y1, x2, y2)
	}
	nx := -dy / dist
	ny := dx / dist
	if ny > 0 {
		nx = -nx
		ny = -ny
	}
	const bend = 6.5
	qx := mx + nx*bend
	qy := my + ny*bend
	return fmt.Sprintf("M %.2f %.2f Q %.2f %.2f %.2f %.2f", x1, y1, qx, qy, x2, y2)
}

func cellX(x int) float64   { return padLeft + float64(x)*pitch }
func cellY(y int) float64   { return padTop + float64(y)*pitch }
func centerX(x int) float64 { return cellX(x) + cellSize/2.0 }
func centerY(y int) float64 { return cellY(y) + cellSize/2.0 }

func clamp(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func escapeXML(s string) string {
	var buf bytes.Buffer
	if err := xml.EscapeText(&buf, []byte(s)); err != nil {
		return ""
	}
	return buf.String()
}
