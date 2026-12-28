package knight

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"github.com/K11Arnav/git-knight/internal/calendar"
)

func makeRectBoard(width int, active map[calendar.Coord]int) *calendar.Board {
	cells := make([][]calendar.Cell, width)
	validCount := 0
	activeCount := 0
	total := 0
	for x := 0; x < width; x++ {
		col := make([]calendar.Cell, 7)
		for y := 0; y < 7; y++ {
			c := calendar.Coord{X: x, Y: y}
			count := active[c]
			intensity := calendar.IntensityNone
			switch {
			case count >= 10:
				intensity = calendar.IntensityFourthQuartile
			case count >= 6:
				intensity = calendar.IntensityThirdQuartile
			case count >= 3:
				intensity = calendar.IntensitySecondQuartile
			case count >= 1:
				intensity = calendar.IntensityFirstQuartile
			}
			col[y] = calendar.Cell{
				Coord:     c,
				Valid:     true,
				WeekIndex: x,
				Weekday:   y,
				Count:     count,
				Intensity: intensity,
			}
			validCount++
			if count > 0 {
				activeCount++
				total += count
			}
		}
		cells[x] = col
	}
	return &calendar.Board{
		Username:           "test-user",
		TotalContributions: total,
		Width:              width,
		Height:             7,
		Cells:              cells,
		ValidCount:         validCount,
		ActiveCount:        activeCount,
	}
}

func makeCustomBoard(width, height int, validCoords []calendar.Coord) *calendar.Board {
	cells := make([][]calendar.Cell, width)
	for x := 0; x < width; x++ {
		cells[x] = make([]calendar.Cell, height)
		for y := 0; y < height; y++ {
			cells[x][y] = calendar.Cell{
				Coord:     calendar.Coord{X: x, Y: y},
				Valid:     false,
				WeekIndex: x,
				Weekday:   y,
			}
		}
	}
	validCount := 0
	for _, c := range validCoords {
		if c.X >= 0 && c.X < width && c.Y >= 0 && c.Y < height && !cells[c.X][c.Y].Valid {
			cells[c.X][c.Y].Valid = true
			validCount++
		}
	}
	return &calendar.Board{
		Width:      width,
		Height:     height,
		Cells:      cells,
		ValidCount: validCount,
	}
}

func TestLegalNeighborsCornersEdgesInteriorAndBlanks(t *testing.T) {
	board := makeRectBoard(10, nil)
	// Punch out partial-week blanks near top-left and bottom-right.
	board.Cells[1][2].Valid = false // blocks (0,0)->(1,2)
	board.Cells[8][4].Valid = false // blocks (9,6)->(8,4)
	board.Cells[2][1].Valid = false // blocks (0,0)->(2,1) and (4,2)->(2,1)
	board.ValidCount -= 3

	// Nil board and invalid cells return nil.
	if got := LegalNeighbors(nil, calendar.Coord{X: 0, Y: 0}); got != nil {
		t.Fatalf("LegalNeighbors(nil) = %v, want nil", got)
	}
	if got := LegalNeighbors(board, calendar.Coord{X: -1, Y: 0}); got != nil {
		t.Fatalf("LegalNeighbors(out-of-bounds) = %v, want nil", got)
	}
	if got := LegalNeighbors(board, calendar.Coord{X: 1, Y: 2}); got != nil {
		t.Fatalf("LegalNeighbors(blank cell) = %v, want nil", got)
	}

	// Top-left corner (0,0) has both (1,2) and (2,1) blanked out -> 0 neighbors.
	gotTopLeft := LegalNeighbors(board, calendar.Coord{X: 0, Y: 0})
	if len(gotTopLeft) != 0 {
		t.Fatalf("top-left with blanked neighbors = %v, want empty", gotTopLeft)
	}

	// Bottom-left corner (0,6): legal offsets in KnightOffsets order are (2,5), (1,4).
	wantBL := []calendar.Coord{{X: 2, Y: 5}, {X: 1, Y: 4}}
	if got := LegalNeighbors(board, calendar.Coord{X: 0, Y: 6}); !reflect.DeepEqual(got, wantBL) {
		t.Fatalf("bottom-left (0,6) = %v, want %v", got, wantBL)
	}

	// Top-right corner (9,0): legal offsets in KnightOffsets order are (7,1), (8,2).
	wantTR := []calendar.Coord{{X: 7, Y: 1}, {X: 8, Y: 2}}
	if got := LegalNeighbors(board, calendar.Coord{X: 9, Y: 0}); !reflect.DeepEqual(got, wantTR) {
		t.Fatalf("top-right (9,0) = %v, want %v", got, wantTR)
	}

	// Bottom-right corner (9,6): (8,4) is blanked out, leaving only (7,5).
	wantBR := []calendar.Coord{{X: 7, Y: 5}}
	if got := LegalNeighbors(board, calendar.Coord{X: 9, Y: 6}); !reflect.DeepEqual(got, wantBR) {
		t.Fatalf("bottom-right (9,6) = %v, want %v", got, wantBR)
	}

	// Top edge (5,0): 4 possible moves within bounds.
	wantEdge := []calendar.Coord{{X: 6, Y: 2}, {X: 7, Y: 1}, {X: 3, Y: 1}, {X: 4, Y: 2}}
	if got := LegalNeighbors(board, calendar.Coord{X: 5, Y: 0}); !reflect.DeepEqual(got, wantEdge) {
		t.Fatalf("top-edge (5,0) = %v, want %v", got, wantEdge)
	}

	// Interior (4,2): all 8 offsets except (2,1) which is blanked out -> 7 neighbors in KnightOffsets order.
	wantInterior := []calendar.Coord{
		{X: 5, Y: 4},
		{X: 6, Y: 3},
		{X: 6, Y: 1},
		{X: 5, Y: 0},
		{X: 3, Y: 0},
		{X: 2, Y: 3},
		{X: 3, Y: 4},
	}
	gotInterior := LegalNeighbors(board, calendar.Coord{X: 4, Y: 2})
	if !reflect.DeepEqual(gotInterior, wantInterior) {
		t.Fatalf("interior (4,2) = %v, want %v", gotInterior, wantInterior)
	}
	for _, c := range gotInterior {
		if !board.IsValid(c) {
			t.Fatalf("returned non-valid neighbor %v", c)
		}
	}
}

func TestIsLegalMove(t *testing.T) {
	board := makeRectBoard(6, nil)
	board.Cells[3][4].Valid = false
	board.ValidCount--

	from := calendar.Coord{X: 2, Y: 2}
	cases := []struct {
		name string
		b    *calendar.Board
		from calendar.Coord
		to   calendar.Coord
		want bool
	}{
		{"valid 1x2", board, from, calendar.Coord{X: 3, Y: 0}, true},
		{"valid 2x1", board, from, calendar.Coord{X: 4, Y: 3}, true},
		{"adjacent orthogonal", board, from, calendar.Coord{X: 2, Y: 3}, false},
		{"diagonal", board, from, calendar.Coord{X: 3, Y: 3}, false},
		{"same cell", board, from, from, false},
		{"blank target cell", board, from, calendar.Coord{X: 3, Y: 4}, false},
		{"blank source cell", board, calendar.Coord{X: 3, Y: 4}, from, false},
		{"valid edge target", board, from, calendar.Coord{X: 0, Y: 1}, true},
		{"out of bounds negative", board, calendar.Coord{X: 0, Y: 1}, calendar.Coord{X: -1, Y: 3}, false},
		{"out of bounds high", board, calendar.Coord{X: 5, Y: 5}, calendar.Coord{X: 6, Y: 3}, false},
		{"nil board", nil, from, calendar.Coord{X: 4, Y: 3}, false},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := IsLegalMove(tc.b, tc.from, tc.to); got != tc.want {
				t.Fatalf("IsLegalMove(%v -> %v) = %v, want %v", tc.from, tc.to, got, tc.want)
			}
		})
	}
}

func TestPlanEmptyAndNilBoards(t *testing.T) {
	rNil := Plan(nil, PlanOptions{MaxMoves: DefaultMaxMoves, Seed: 42})
	if rNil.HasStart || !rNil.Stalled || len(rNil.Steps) != 0 {
		t.Fatalf("nil board route = %+v, want HasStart=false, Stalled=true, 0 steps", rNil)
	}

	empty := makeCustomBoard(5, 7, nil)
	rEmpty := Plan(empty, PlanOptions{MaxMoves: 10, Seed: 42})
	if rEmpty.HasStart || !rEmpty.Stalled || len(rEmpty.Steps) != 0 {
		t.Fatalf("empty board route = %+v, want HasStart=false, Stalled=true, 0 steps", rEmpty)
	}

	rZero := Plan(empty, PlanOptions{MaxMoves: 0, Seed: 42})
	if rZero.HasStart || rZero.Stalled {
		t.Fatalf("empty board MaxMoves=0 route = %+v, want HasStart=false, Stalled=false", rZero)
	}
}

func TestPlanStalledBoards(t *testing.T) {
	t.Run("1x1 isolated cell", func(t *testing.T) {
		b := makeCustomBoard(1, 1, []calendar.Coord{{X: 0, Y: 0}})
		r := Plan(b, PlanOptions{MaxMoves: DefaultMaxMoves, Seed: 7})
		if !r.HasStart || r.Start != (calendar.Coord{X: 0, Y: 0}) {
			t.Fatalf("expected Start=(0,0), got HasStart=%v Start=%v", r.HasStart, r.Start)
		}
		if len(r.Steps) != 0 || !r.Stalled {
			t.Fatalf("expected 0 steps and Stalled=true, got %d steps, Stalled=%v", len(r.Steps), r.Stalled)
		}
	})

	t.Run("2x2 board has no knight moves", func(t *testing.T) {
		b := makeCustomBoard(2, 2, []calendar.Coord{
			{X: 0, Y: 0}, {X: 1, Y: 0},
			{X: 0, Y: 1}, {X: 1, Y: 1},
		})
		r := Plan(b, PlanOptions{MaxMoves: 5, Seed: 9})
		if !r.HasStart || len(r.Steps) != 0 || !r.Stalled {
			t.Fatalf("2x2 board route = %+v, want HasStart=true, 0 steps, Stalled=true", r)
		}
	})

	t.Run("MaxMoves zero static placement", func(t *testing.T) {
		b := makeCustomBoard(1, 1, []calendar.Coord{{X: 0, Y: 0}})
		r := Plan(b, PlanOptions{MaxMoves: -5, Seed: 7})
		if !r.HasStart || len(r.Steps) != 0 || r.Stalled {
			t.Fatalf("negative/zero MaxMoves route = %+v, want HasStart=true, 0 steps, Stalled=false", r)
		}
	})

	t.Run("isolated 2-cell knight pair legally revisits", func(t *testing.T) {
		b := makeCustomBoard(3, 3, []calendar.Coord{{X: 0, Y: 0}, {X: 1, Y: 2}})
		r := Plan(b, PlanOptions{MaxMoves: 4, Seed: 11})
		if !r.HasStart || r.Stalled || len(r.Steps) != 4 {
			t.Fatalf("isolated pair route = %+v, want 4 legal bouncing steps, Stalled=false", r)
		}
		assertRouteLegal(t, b, r, 4)
		if r.Steps[0].Revisit {
			t.Fatalf("step 1 should not be a revisit")
		}
		if !r.Steps[1].Revisit {
			t.Fatalf("step 2 returning to start should be marked Revisit=true")
		}
	})
}

func TestPlanRevisitEscape(t *testing.T) {
	// 3x3 board with center (1,1) missing forms an 8-cycle of knight moves.
	var coords []calendar.Coord
	for x := 0; x < 3; x++ {
		for y := 0; y < 3; y++ {
			if x == 1 && y == 1 {
				continue
			}
			coords = append(coords, calendar.Coord{X: x, Y: y})
		}
	}
	b := makeCustomBoard(3, 3, coords)
	r := Plan(b, PlanOptions{MaxMoves: 16, Seed: 123})
	if !r.HasStart || r.Stalled || len(r.Steps) != 16 {
		t.Fatalf("3x3 perimeter route = %+v, want 16 steps without stall", r)
	}
	assertRouteLegal(t, b, r, 16)

	revisitCount := 0
	for _, s := range r.Steps {
		if s.Revisit {
			revisitCount++
		}
	}
	if revisitCount == 0 {
		t.Fatalf("expected legal revisits on 8-cell board during 16-move route")
	}
}

func TestPlanZeroActivityBoard(t *testing.T) {
	b := makeRectBoard(53, nil)
	r := Plan(b, PlanOptions{MaxMoves: DefaultMaxMoves, Seed: 99})
	if !r.HasStart || r.Stalled || len(r.Steps) != DefaultMaxMoves {
		t.Fatalf("zero-activity board route: HasStart=%v Stalled=%v len(Steps)=%d", r.HasStart, r.Stalled, len(r.Steps))
	}
	assertRouteLegal(t, b, r, DefaultMaxMoves)
}

func TestPlanDeterminismAndSeedVariation(t *testing.T) {
	active := map[calendar.Coord]int{
		{X: 1, Y: 3}:  5,
		{X: 3, Y: 2}:  12,
		{X: 5, Y: 4}:  8,
		{X: 8, Y: 1}:  4,
		{X: 10, Y: 5}: 15,
		{X: 14, Y: 2}: 7,
	}
	b := makeRectBoard(53, active)

	r1 := Plan(b, PlanOptions{MaxMoves: DefaultMaxMoves, Seed: 20261227})
	r2 := Plan(b, PlanOptions{MaxMoves: DefaultMaxMoves, Seed: 20261227})
	if !reflect.DeepEqual(r1, r2) {
		t.Fatalf("same seed produced different routes")
	}
	assertRouteLegal(t, b, r1, DefaultMaxMoves)

	// Try several distinct seeds and ensure routes are not all identical.
	distinct := false
	for seed := int64(1); seed <= 20; seed++ {
		other := Plan(b, PlanOptions{MaxMoves: DefaultMaxMoves, Seed: seed})
		assertRouteLegal(t, b, other, DefaultMaxMoves)
		if !reflect.DeepEqual(r1.Steps, other.Steps) || r1.Start != other.Start {
			distinct = true
			break
		}
	}
	if !distinct {
		t.Fatalf("different seeds produced identical routes")
	}
}

func TestDefaultSeed(t *testing.T) {
	d1 := time.Date(2026, 12, 27, 8, 19, 0, 0, time.UTC)
	d2 := time.Date(2026, 12, 28, 0, 0, 0, 0, time.UTC)
	// Same instant in a non-UTC offset should produce the same seed as UTC.
	est := time.FixedZone("EST", -5*3600)
	d1Est := d1.In(est)

	s1 := DefaultSeed("K11Arnav", d1)
	s1Case := DefaultSeed("  k11arnav ", d1Est)
	if s1 != s1Case {
		t.Fatalf("expected case/whitespace/timezone-normalized seed equality: %d != %d", s1, s1Case)
	}

	sDiffDate := DefaultSeed("K11Arnav", d2)
	if s1 == sDiffDate {
		t.Fatalf("expected different UTC date to yield different seed: %d", s1)
	}

	sDiffUser := DefaultSeed("octocat", d1)
	if s1 == sDiffUser {
		t.Fatalf("expected different username to yield different seed: %d", s1)
	}
}

func TestPlanRealFixture(t *testing.T) {
	fixturePath := filepath.Join("..", "..", "testdata", "calendar.json")
	rawBytes, err := os.ReadFile(fixturePath)
	if err != nil {
		t.Fatalf("read fixture %s: %v", fixturePath, err)
	}

	var envelope struct {
		Data struct {
			User struct {
				ContributionsCollection struct {
					ContributionCalendar calendar.RawCalendar `json:"contributionCalendar"`
				} `json:"contributionsCollection"`
			} `json:"user"`
		} `json:"data"`
	}
	if err := json.Unmarshal(rawBytes, &envelope); err != nil {
		t.Fatalf("unmarshal fixture: %v", err)
	}

	rawCal := envelope.Data.User.ContributionsCollection.ContributionCalendar
	rawCal.Username = "K11Arnav"
	board, err := calendar.NewBoard(rawCal)
	if err != nil {
		t.Fatalf("NewBoard: %v", err)
	}

	seed := DefaultSeed(board.Username, time.Date(2026, 12, 27, 0, 0, 0, 0, time.UTC))
	route := Plan(board, PlanOptions{MaxMoves: DefaultMaxMoves, Seed: seed})
	if !route.HasStart || route.Stalled || len(route.Steps) != DefaultMaxMoves {
		t.Fatalf("fixture route invalid state: HasStart=%v Stalled=%v len(Steps)=%d", route.HasStart, route.Stalled, len(route.Steps))
	}
	assertRouteLegal(t, board, route, DefaultMaxMoves)

	// Confirm the tour visits active contribution squares.
	activeVisited := 0
	if c, ok := board.CellAt(route.Start); ok && c.Count > 0 {
		activeVisited++
	}
	for _, step := range route.Steps {
		if step.TargetCell.Count > 0 {
			activeVisited++
		}
	}
	if activeVisited == 0 {
		t.Fatalf("expected fixture tour to visit at least one active contribution square")
	}
}

func assertRouteLegal(t *testing.T, board *calendar.Board, route Route, maxMoves int) {
	t.Helper()
	if !route.HasStart {
		t.Fatalf("route missing start")
	}
	if !board.IsValid(route.Start) {
		t.Fatalf("route start %v is not valid on board", route.Start)
	}
	if len(route.Steps) > maxMoves {
		t.Fatalf("route has %d steps, exceeds maxMoves %d", len(route.Steps), maxMoves)
	}

	cur := route.Start
	for i, step := range route.Steps {
		if step.Index != i+1 {
			t.Fatalf("step %d has Index=%d, want %d", i, step.Index, i+1)
		}
		if step.From != cur {
			t.Fatalf("step %d From=%v, want %v", step.Index, step.From, cur)
		}
		if !IsLegalMove(board, step.From, step.To) {
			t.Fatalf("step %d move %v -> %v is not legal", step.Index, step.From, step.To)
		}
		expectedNeighbors := LegalNeighbors(board, step.From)
		if len(step.Candidates) != len(expectedNeighbors) {
			t.Fatalf("step %d evaluated %d candidates, want %d", step.Index, len(step.Candidates), len(expectedNeighbors))
		}
		for j, cand := range step.Candidates {
			if cand.To != expectedNeighbors[j] {
				t.Fatalf("step %d candidate[%d].To = %v, want %v", step.Index, j, cand.To, expectedNeighbors[j])
			}
		}
		cell, ok := board.CellAt(step.To)
		if !ok || !cell.Valid || step.TargetCell != cell {
			t.Fatalf("step %d TargetCell = %+v, want %+v", step.Index, step.TargetCell, cell)
		}
		cur = step.To
	}
}

func TestLoopRoutes(t *testing.T) {
	board := makeRectBoard(53, nil)
	opts := PlanOptions{MaxMoves: 24, Seed: 42}
	routes := PlanTours(board, opts, true)
	if len(routes) != 12 || !reflect.DeepEqual(routes, PlanTours(board, opts, true)) {
		t.Fatal("expected twelve reproducible routes")
	}
	starts := map[calendar.Coord]bool{}
	left, right := 0, 0
	for _, route := range routes {
		assertRouteLegal(t, board, route, opts.MaxMoves)
		if starts[route.Start] || len(route.Steps) != opts.MaxMoves {
			t.Fatalf("duplicate start or incomplete route at %v", route.Start)
		}
		starts[route.Start] = true
		for _, step := range route.Steps {
			if step.To.X < step.From.X {
				left++
			} else {
				right++
			}
		}
	}
	if left < 100 || right < 100 {
		t.Fatalf("expected substantial travel both ways, got %d left and %d right", left, right)
	}
	if got := PlanTours(board, PlanOptions{MaxMoves: 200}, true); len(got) != 2 {
		t.Fatalf("expected two long tours, got %d", len(got))
	}
	pair := makeCustomBoard(3, 3, []calendar.Coord{{X: 0, Y: 0}, {X: 1, Y: 2}})
	got := PlanTours(pair, opts, true)
	if len(got) != 2 || got[0].Start == got[1].Start {
		t.Fatal("a single legal edge should alternate between its endpoints")
	}
}
