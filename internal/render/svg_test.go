package render

import (
	"bytes"
	"encoding/json"
	"encoding/xml"
	"fmt"
	"io"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/K11Arnav/git-knight/internal/annotations"
	"github.com/K11Arnav/git-knight/internal/calendar"
	"github.com/K11Arnav/git-knight/internal/knight"
)

func makeSyntheticBoard(t *testing.T, weeks int, username string) *calendar.Board {
	t.Helper()
	start := time.Date(2026, 1, 4, 0, 0, 0, 0, time.UTC) // Sunday
	raw := calendar.RawCalendar{
		Username: username,
		Weeks:    make([]calendar.RawWeek, weeks),
	}
	levels := []string{"NONE", "FIRST_QUARTILE", "SECOND_QUARTILE", "THIRD_QUARTILE", "FOURTH_QUARTILE"}
	total := 0
	for w := 0; w < weeks; w++ {
		days := make([]calendar.RawDay, 0, 7)
		for d := 0; d < 7; d++ {
			dt := start.AddDate(0, 0, w*7+d)
			cnt := (w*3 + d) % 6
			lvl := levels[0]
			if cnt > 0 {
				lvl = levels[min(cnt, 4)]
			}
			total += cnt
			days = append(days, calendar.RawDay{
				Date:              dt.Format("2006-01-02"),
				Weekday:           d,
				ContributionCount: cnt,
				ContributionLevel: lvl,
			})
		}
		raw.Weeks[w] = calendar.RawWeek{ContributionDays: days}
	}
	raw.TotalContributions = total
	board, err := calendar.NewBoard(raw)
	if err != nil {
		t.Fatalf("NewBoard failed: %v", err)
	}
	return board
}

func loadFixtureBoard(t *testing.T) *calendar.Board {
	t.Helper()
	data, err := os.ReadFile("../../testdata/calendar.json")
	if err != nil {
		t.Fatalf("read fixture: %v", err)
	}
	var payload struct {
		Data struct {
			User struct {
				ContributionsCollection struct {
					ContributionCalendar calendar.RawCalendar `json:"contributionCalendar"`
				} `json:"contributionsCollection"`
			} `json:"user"`
		} `json:"data"`
	}
	if err := json.Unmarshal(data, &payload); err != nil {
		t.Fatalf("unmarshal fixture: %v", err)
	}
	raw := payload.Data.User.ContributionsCollection.ContributionCalendar
	raw.Username = "fixture-user"
	board, err := calendar.NewBoard(raw)
	if err != nil {
		t.Fatalf("NewBoard(fixture) failed: %v", err)
	}
	return board
}

func assertValidXML(t *testing.T, svg []byte) xml.StartElement {
	t.Helper()
	dec := xml.NewDecoder(bytes.NewReader(svg))
	var root xml.StartElement
	hasRoot := false
	for {
		tok, err := dec.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			t.Fatalf("invalid XML: %v\nSVG:\n%s", err, string(svg))
		}
		if se, ok := tok.(xml.StartElement); ok && !hasRoot {
			root = se
			hasRoot = true
		}
	}
	if !hasRoot {
		t.Fatal("empty SVG document")
	}
	if root.Name.Local != "svg" {
		t.Fatalf("root element = %q, want svg", root.Name.Local)
	}
	if !strings.HasSuffix(string(svg), "</svg>\n") {
		t.Fatalf("SVG must end with </svg>\\n")
	}
	if !strings.HasPrefix(string(svg), `<svg xmlns="http://www.w3.org/2000/svg"`) {
		t.Fatalf("SVG must start with proper <svg xmlns=...>")
	}
	return root
}

func assertSafeSVG(t *testing.T, svg []byte) {
	t.Helper()
	s := string(svg)
	lower := strings.ToLower(s)
	// Strip the single allowed SVG namespace declaration before scanning for URLs.
	sanitized := strings.Replace(lower, `xmlns="http://www.w3.org/2000/svg"`, "", 1)

	forbidden := []string{
		"<script",
		"javascript:",
		"http://",
		"https://",
		"@import",
		"<foreignobject",
		"onload=",
		"onclick=",
		"onerror=",
	}
	for _, token := range forbidden {
		if strings.Contains(sanitized, token) {
			t.Fatalf("SVG contains forbidden token %q", token)
		}
	}
}

func attrVal(el xml.StartElement, name string) string {
	for _, a := range el.Attr {
		if a.Name.Local == name {
			return a.Value
		}
	}
	return ""
}

func TestRenderValidation(t *testing.T) {
	board := makeSyntheticBoard(t, 10, "alice")
	route := knight.Plan(board, knight.PlanOptions{MaxMoves: 5, Seed: 7})
	annots, err := annotations.Generate(route, annotations.Config{Mode: annotations.ModeRandom, Seed: 7})
	if err != nil {
		t.Fatalf("Generate annotations: %v", err)
	}

	if _, err := Render(nil, route, annots, Options{}); err == nil {
		t.Fatal("expected error for nil board")
	}
	if _, err := Render(board, route, annots, Options{Theme: "neon"}); err == nil {
		t.Fatal("expected error for unknown theme")
	}
	if _, err := Render(board, route, annots[:2], Options{}); err == nil {
		t.Fatal("expected error for mismatched annotations length")
	}

	badBoard := &calendar.Board{Width: 10, Height: 6}
	if _, err := Render(badBoard, route, nil, Options{}); err == nil {
		t.Fatal("expected error for non-7 height board")
	}
}

func TestRenderModesAndXMLSafety(t *testing.T) {
	board := makeSyntheticBoard(t, 53, "k11<arnav>&test")
	route := knight.Plan(board, knight.PlanOptions{MaxMoves: 24, Seed: 42})
	randAnnots, err := annotations.Generate(route, annotations.Config{Mode: annotations.ModeRandom, Seed: 42})
	if err != nil {
		t.Fatalf("Generate random: %v", err)
	}
	heurAnnots, err := annotations.Generate(route, annotations.Config{Mode: annotations.ModeHeuristic, Seed: 42})
	if err != nil {
		t.Fatalf("Generate heuristic: %v", err)
	}
	zeroRoute := knight.Plan(board, knight.PlanOptions{MaxMoves: 0, Seed: 42})

	cases := []struct {
		name      string
		route     knight.Route
		annots    []annotations.Annotation
		opts      Options
		wantAnim  bool
		wantLoop  bool
		wantSub   []string
		forbidSub []string
	}{
		{
			name:     "light animated finite",
			route:    route,
			annots:   randAnnots,
			opts:     Options{Theme: ThemeLight, Animated: true, Loop: false, AnnotationMode: annotations.ModeRandom},
			wantAnim: true,
			wantLoop: false,
			wantSub:  []string{"<title id=\"gk-title\">", "<desc id=\"gk-desc\">", "simulated", "prefers-reduced-motion: reduce", "forwards", "1 forwards"},
		},
		{
			name:     "dark animated finite",
			route:    route,
			annots:   randAnnots,
			opts:     Options{Theme: ThemeDark, Animated: true, Loop: false, AnnotationMode: annotations.ModeRandom},
			wantAnim: true,
			wantLoop: false,
			wantSub:  []string{"#171e1a", "#f5f5f2", "prefers-reduced-motion: reduce"},
		},
		{
			name:      "static no animations",
			route:     route,
			annots:    randAnnots,
			opts:      Options{Theme: ThemeLight, Animated: false, AnnotationMode: annotations.ModeRandom},
			wantAnim:  false,
			forbidSub: []string{"@keyframes", "animation:"},
		},
		{
			name:     "looping animated",
			route:    route,
			annots:   randAnnots,
			opts:     Options{Theme: ThemeDark, Animated: true, Loop: true, AnnotationMode: annotations.ModeRandom},
			wantAnim: true,
			wantLoop: true,
			wantSub:  []string{"infinite", "gk-loop-fade"},
		},
		{
			name:     "heuristic mode label",
			route:    route,
			annots:   heurAnnots,
			opts:     Options{Theme: ThemeLight, Animated: true, AnnotationMode: annotations.ModeHeuristic},
			wantAnim: true,
			wantSub:  []string{"heuristic"},
		},
		{
			name:      "zero-move stalled board",
			route:     zeroRoute,
			annots:    nil,
			opts:      Options{Theme: ThemeLight, Animated: true},
			wantAnim:  false,
			wantSub:   []string{"static"},
			forbidSub: []string{"@keyframes", "animation:"},
		},
		{
			name:     "default empty theme uses light",
			route:    route,
			annots:   nil,
			opts:     Options{Animated: false},
			wantAnim: false,
			wantSub:  []string{"#ecece7", "#3a3d3b"},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			svg, err := Render(board, tc.route, tc.annots, tc.opts)
			if err != nil {
				t.Fatalf("Render error: %v", err)
			}
			root := assertValidXML(t, svg)
			assertSafeSVG(t, svg)

			if got := attrVal(root, "viewBox"); got != "0 0 850 154" {
				t.Fatalf("viewBox = %q, want 0 0 850 154", got)
			}
			if got := attrVal(root, "width"); got != "850" {
				t.Fatalf("width = %q, want 850", got)
			}
			if got := attrVal(root, "height"); got != "154" {
				t.Fatalf("height = %q, want 154", got)
			}

			s := string(svg)
			if tc.wantAnim && !strings.Contains(s, "@keyframes") {
				t.Fatal("expected @keyframes in animated SVG")
			}
			if tc.wantLoop && !strings.Contains(s, "infinite") {
				t.Fatal("expected infinite iteration in looping SVG")
			}
			if tc.wantAnim && !tc.wantLoop && strings.Contains(s, "infinite") {
				t.Fatal("unexpected infinite iteration in finite SVG")
			}
			for _, sub := range tc.wantSub {
				if !strings.Contains(s, sub) {
					t.Fatalf("expected SVG to contain %q", sub)
				}
			}
			for _, sub := range tc.forbidSub {
				if strings.Contains(s, sub) {
					t.Fatalf("expected SVG NOT to contain %q", sub)
				}
			}
		})
	}
}

func TestDynamicWidth(t *testing.T) {
	board := makeSyntheticBoard(t, 10, "bob")
	route := knight.Plan(board, knight.PlanOptions{MaxMoves: 4, Seed: 1})
	svg, err := Render(board, route, nil, Options{Theme: ThemeLight, Animated: false})
	if err != nil {
		t.Fatalf("Render error: %v", err)
	}
	root := assertValidXML(t, svg)
	assertSafeSVG(t, svg)

	// 30 + (10*15 - 3) + 28 = 205
	wantVB := "0 0 205 154"
	if got := attrVal(root, "viewBox"); got != wantVB {
		t.Fatalf("viewBox = %q, want %q", got, wantVB)
	}
	if got := attrVal(root, "width"); got != "205" {
		t.Fatalf("width = %q, want 205", got)
	}
}

func TestCornerBadgeClamping(t *testing.T) {
	widths := []int{10, 53}
	specs := annotations.DefaultSpecs()

	for _, w := range widths {
		board := makeSyntheticBoard(t, w, "corner-test")
		viewW := padLeft + (float64(w)*pitch - cellGap) + padRight
		viewH := padTop + (7.0*pitch - cellGap) + padBottom

		corners := []calendar.Coord{
			{X: 0, Y: 0},
			{X: w - 1, Y: 0},
			{X: 0, Y: 6},
			{X: w - 1, Y: 6},
		}

		for _, corner := range corners {
			for _, sp := range specs {
				ann := annotations.Annotation{
					StepIndex: 1,
					Kind:      sp.Kind,
					Symbol:    sp.Symbol,
					Label:     sp.Label,
				}
				lay := computeBadgeLayout(corner, ann, viewW)
				if lay.minX < 4 || lay.maxX > viewW-4 {
					t.Fatalf("W=%d corner=%v kind=%s: horizontal overflow [%.1f, %.1f] outside [4, %.1f]",
						w, corner, sp.Kind, lay.minX, lay.maxX, viewW-4)
				}
				if lay.minY < 2 || lay.maxY > viewH-2 {
					t.Fatalf("W=%d corner=%v kind=%s: vertical overflow [%.1f, %.1f] outside [2, %.1f]",
						w, corner, sp.Kind, lay.minY, lay.maxY, viewH-2)
				}
			}
		}

		// Also verify full Render() produces valid XML with badges at all 4 corners.
		steps := make([]knight.Step, 0, len(corners))
		annots := make([]annotations.Annotation, 0, len(corners))
		prev := calendar.Coord{X: 2, Y: 1}
		for i, c := range corners {
			steps = append(steps, knight.Step{Index: i + 1, From: prev, To: c})
			sp := specs[i%len(specs)]
			annots = append(annots, annotations.Annotation{
				StepIndex: i + 1,
				Kind:      sp.Kind,
				Symbol:    sp.Symbol,
				Label:     sp.Label,
			})
			prev = c
		}
		route := knight.Route{Start: calendar.Coord{X: 2, Y: 1}, HasStart: true, Steps: steps}
		svg, err := Render(board, route, annots, Options{Theme: ThemeLight, Animated: true})
		if err != nil {
			t.Fatalf("W=%d corner Render failed: %v", w, err)
		}
		assertValidXML(t, svg)
		assertSafeSVG(t, svg)
	}
}

func TestRenderFixtureEndToEnd(t *testing.T) {
	board := loadFixtureBoard(t)
	route := knight.Plan(board, knight.PlanOptions{MaxMoves: knight.DefaultMaxMoves, Seed: 12345})
	annots, err := annotations.Generate(route, annotations.Config{Mode: annotations.ModeHeuristic, Seed: 12345})
	if err != nil {
		t.Fatalf("Generate heuristic annotations: %v", err)
	}

	variants := []struct {
		name string
		opts Options
	}{
		{"light animated", Options{Theme: ThemeLight, Animated: true, AnnotationMode: annotations.ModeHeuristic}},
		{"dark animated", Options{Theme: ThemeDark, Animated: true, AnnotationMode: annotations.ModeHeuristic}},
		{"static", Options{Theme: ThemeLight, Animated: false, AnnotationMode: annotations.ModeHeuristic}},
	}

	for _, v := range variants {
		t.Run(v.name, func(t *testing.T) {
			svg, err := Render(board, route, annots, v.opts)
			if err != nil {
				t.Fatalf("Render(%s) error: %v", v.name, err)
			}
			if len(svg) < 1000 {
				t.Fatalf("Render(%s) unexpectedly short: %d bytes", v.name, len(svg))
			}
			assertValidXML(t, svg)
			assertSafeSVG(t, svg)
			if !strings.Contains(string(svg), fmt.Sprintf("(%d moves", len(route.Steps))) && len(route.Steps) > 1 {
				t.Fatalf("expected move count (%d moves) in footer", len(route.Steps))
			}
		})
	}
}
