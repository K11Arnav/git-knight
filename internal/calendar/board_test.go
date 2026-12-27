package calendar

import (
	"testing"
	"time"
)

func makeContinuousCalendar(t *testing.T, startDate string, numWeeks int, countFn func(dayIdx int, date string) (int, string)) RawCalendar {
	t.Helper()
	start, err := time.Parse("2006-01-02", startDate)
	if err != nil {
		t.Fatalf("invalid startDate %q: %v", startDate, err)
	}

	weeks := make([]RawWeek, numWeeks)
	total := 0
	dayIdx := 0
	cur := start

	for x := 0; x < numWeeks; x++ {
		startWeekday := 0
		if x == 0 {
			startWeekday = int(cur.Weekday())
		}
		var days []RawDay
		for y := startWeekday; y < 7; y++ {
			dateStr := cur.Format("2006-01-02")
			count, level := countFn(dayIdx, dateStr)
			total += count
			days = append(days, RawDay{
				Date:              dateStr,
				Weekday:           int(cur.Weekday()),
				ContributionCount: count,
				ContributionLevel: level,
			})
			cur = cur.AddDate(0, 0, 1)
			dayIdx++
		}
		weeks[x] = RawWeek{ContributionDays: days}
	}

	return RawCalendar{
		Username:           "octocat",
		TotalContributions: total,
		Weeks:              weeks,
	}
}

func TestParseContributionLevel(t *testing.T) {
	tests := []struct {
		name    string
		input   string
		want    Intensity
		wantErr bool
	}{
		{name: "none", input: "NONE", want: IntensityNone},
		{name: "first", input: "FIRST_QUARTILE", want: IntensityFirstQuartile},
		{name: "second", input: "SECOND_QUARTILE", want: IntensitySecondQuartile},
		{name: "third", input: "THIRD_QUARTILE", want: IntensityThirdQuartile},
		{name: "fourth", input: "FOURTH_QUARTILE", want: IntensityFourthQuartile},
		{name: "empty", input: "", wantErr: true},
		{name: "lowercase", input: "none", wantErr: true},
		{name: "whitespace", input: " NONE ", wantErr: true},
		{name: "unknown", input: "FIFTH_QUARTILE", wantErr: true},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, err := ParseContributionLevel(tc.input)
			if tc.wantErr {
				if err == nil {
					t.Fatalf("ParseContributionLevel(%q) expected error, got %v", tc.input, got)
				}
				return
			}
			if err != nil {
				t.Fatalf("ParseContributionLevel(%q) unexpected error: %v", tc.input, err)
			}
			if got != tc.want {
				t.Fatalf("ParseContributionLevel(%q) = %v, want %v", tc.input, got, tc.want)
			}
		})
	}
}

func TestNewBoard_PartialFirstAndLastWeeks(t *testing.T) {
	// 2025-01-01 is Wednesday (weekday 3).
	// Week 0: Wed(3), Thu(4), Fri(5), Sat(6) -> 4 valid days, 0..2 blank.
	// Week 1: Sun(0)..Sat(6) -> 7 valid days.
	// Week 2: Sun(0), Mon(1), Tue(2) -> 3 valid days, 3..6 blank.
	raw := RawCalendar{
		Username:           "partial-user",
		TotalContributions: 6,
		Weeks: []RawWeek{
			{
				ContributionDays: []RawDay{
					{Date: "2025-01-01", Weekday: 3, ContributionCount: 1, ContributionLevel: "FIRST_QUARTILE"},
					{Date: "2025-01-02", Weekday: 4, ContributionCount: 0, ContributionLevel: "NONE"},
					{Date: "2025-01-03", Weekday: 5, ContributionCount: 2, ContributionLevel: "SECOND_QUARTILE"},
					{Date: "2025-01-04", Weekday: 6, ContributionCount: 0, ContributionLevel: "NONE"},
				},
			},
			{
				ContributionDays: []RawDay{
					{Date: "2025-01-05", Weekday: 0, ContributionCount: 0, ContributionLevel: "NONE"},
					{Date: "2025-01-06", Weekday: 1, ContributionCount: 0, ContributionLevel: "NONE"},
					{Date: "2025-01-07", Weekday: 2, ContributionCount: 3, ContributionLevel: "THIRD_QUARTILE"},
					{Date: "2025-01-08", Weekday: 3, ContributionCount: 0, ContributionLevel: "NONE"},
					{Date: "2025-01-09", Weekday: 4, ContributionCount: 0, ContributionLevel: "NONE"},
					{Date: "2025-01-10", Weekday: 5, ContributionCount: 0, ContributionLevel: "NONE"},
					{Date: "2025-01-11", Weekday: 6, ContributionCount: 0, ContributionLevel: "NONE"},
				},
			},
			{
				ContributionDays: []RawDay{
					{Date: "2025-01-12", Weekday: 0, ContributionCount: 0, ContributionLevel: "NONE"},
					{Date: "2025-01-13", Weekday: 1, ContributionCount: 0, ContributionLevel: "NONE"},
					{Date: "2025-01-14", Weekday: 2, ContributionCount: 0, ContributionLevel: "NONE"},
				},
			},
		},
	}

	b, err := NewBoard(raw)
	if err != nil {
		t.Fatalf("NewBoard unexpected error: %v", err)
	}

	if b.Width != 3 || b.Height != 7 {
		t.Fatalf("dimensions = %dx%d, want 3x7", b.Width, b.Height)
	}
	if b.ValidCount != 14 {
		t.Fatalf("ValidCount = %d, want 14", b.ValidCount)
	}
	if b.ActiveCount != 3 {
		t.Fatalf("ActiveCount = %d, want 3", b.ActiveCount)
	}

	blankCoords := []Coord{
		{0, 0}, {0, 1}, {0, 2},
		{2, 3}, {2, 4}, {2, 5}, {2, 6},
	}
	for _, c := range blankCoords {
		if !b.InBounds(c) {
			t.Errorf("InBounds(%+v) = false, want true", c)
		}
		if b.IsValid(c) {
			t.Errorf("IsValid(%+v) = true, want false for blank slot", c)
		}
		cell, ok := b.CellAt(c)
		if !ok {
			t.Errorf("CellAt(%+v) ok = false, want true for in-bounds blank slot", c)
		}
		if cell.Valid {
			t.Errorf("CellAt(%+v).Valid = true, want false", c)
		}
		if cell.Coord != c || cell.WeekIndex != c.X || cell.Weekday != c.Y {
			t.Errorf("blank cell metadata mismatch at %+v: %+v", c, cell)
		}
	}

	if !b.IsValid(Coord{0, 3}) {
		t.Fatalf("IsValid({0, 3}) = false, want true")
	}
	cell, ok := b.CellAt(Coord{1, 2})
	if !ok || !cell.Valid || cell.Date != "2025-01-07" || cell.Count != 3 || cell.Intensity != IntensityThirdQuartile {
		t.Fatalf("CellAt({1, 2}) = %+v, ok=%v; unexpected", cell, ok)
	}
}

func TestNewBoard_LeapYearDates(t *testing.T) {
	// 2024-02-29 is Thursday (weekday 4).
	validLeap := RawCalendar{
		TotalContributions: 4,
		Weeks: []RawWeek{
			{
				ContributionDays: []RawDay{
					{Date: "2024-02-29", Weekday: 4, ContributionCount: 4, ContributionLevel: "FOURTH_QUARTILE"},
				},
			},
		},
	}

	b, err := NewBoard(validLeap)
	if err != nil {
		t.Fatalf("expected 2024-02-29 to succeed, got error: %v", err)
	}
	if !b.IsValid(Coord{0, 4}) {
		t.Fatalf("expected {0, 4} to be valid")
	}

	invalidLeap := RawCalendar{
		TotalContributions: 1,
		Weeks: []RawWeek{
			{
				ContributionDays: []RawDay{
					{Date: "2025-02-29", Weekday: 6, ContributionCount: 1, ContributionLevel: "FIRST_QUARTILE"},
				},
			},
		},
	}
	if _, err := NewBoard(invalidLeap); err == nil {
		t.Fatalf("expected 2025-02-29 to be rejected")
	}
}

func TestNewBoard_ZeroContributionHistory(t *testing.T) {
	// 2024-01-07 is Sunday (weekday 0). 4 full weeks = 28 valid days.
	raw := makeContinuousCalendar(t, "2024-01-07", 4, func(int, string) (int, string) {
		return 0, "NONE"
	})

	b, err := NewBoard(raw)
	if err != nil {
		t.Fatalf("NewBoard failed on zero-contribution calendar: %v", err)
	}
	if b.TotalContributions != 0 {
		t.Fatalf("TotalContributions = %d, want 0", b.TotalContributions)
	}
	if b.ActiveCount != 0 {
		t.Fatalf("ActiveCount = %d, want 0", b.ActiveCount)
	}
	if b.ValidCount != 28 {
		t.Fatalf("ValidCount = %d, want 28", b.ValidCount)
	}
	for _, cell := range b.ValidCells() {
		if cell.Count != 0 || cell.Intensity != IntensityNone || !cell.Valid {
			t.Fatalf("unexpected cell in zero-contribution board: %+v", cell)
		}
	}
}

func TestNewBoard_VariableWidths(t *testing.T) {
	widths := []int{1, 12, 52, 54}
	for _, w := range widths {
		raw := makeContinuousCalendar(t, "2023-01-01", w, func(dayIdx int, _ string) (int, string) {
			if dayIdx%5 == 0 {
				return 2, "SECOND_QUARTILE"
			}
			return 0, "NONE"
		})

		b, err := NewBoard(raw)
		if err != nil {
			t.Fatalf("width %d: NewBoard error: %v", w, err)
		}
		if b.Width != w {
			t.Errorf("width %d: b.Width = %d, want %d", w, b.Width, w)
		}
		if b.Height != 7 {
			t.Errorf("width %d: b.Height = %d, want 7", w, b.Height)
		}
		if b.ValidCount != w*7 {
			t.Errorf("width %d: b.ValidCount = %d, want %d", w, b.ValidCount, w*7)
		}
	}
}

func TestNewBoard_MalformedData(t *testing.T) {
	tests := []struct {
		name string
		raw  RawCalendar
	}{
		{
			name: "nil weeks",
			raw:  RawCalendar{TotalContributions: 0, Weeks: nil},
		},
		{
			name: "empty weeks slice",
			raw:  RawCalendar{TotalContributions: 0, Weeks: []RawWeek{}},
		},
		{
			name: "all empty week slices",
			raw: RawCalendar{
				TotalContributions: 0,
				Weeks: []RawWeek{
					{ContributionDays: nil},
					{ContributionDays: []RawDay{}},
				},
			},
		},
		{
			name: "bad date format",
			raw: RawCalendar{
				Weeks: []RawWeek{
					{ContributionDays: []RawDay{{Date: "2024/01/07", Weekday: 0, ContributionCount: 0, ContributionLevel: "NONE"}}},
				},
			},
		},
		{
			name: "empty date",
			raw: RawCalendar{
				Weeks: []RawWeek{
					{ContributionDays: []RawDay{{Date: "", Weekday: 0, ContributionCount: 0, ContributionLevel: "NONE"}}},
				},
			},
		},
		{
			name: "weekday negative",
			raw: RawCalendar{
				Weeks: []RawWeek{
					{ContributionDays: []RawDay{{Date: "2024-01-07", Weekday: -1, ContributionCount: 0, ContributionLevel: "NONE"}}},
				},
			},
		},
		{
			name: "weekday above 6",
			raw: RawCalendar{
				Weeks: []RawWeek{
					{ContributionDays: []RawDay{{Date: "2024-01-07", Weekday: 7, ContributionCount: 0, ContributionLevel: "NONE"}}},
				},
			},
		},
		{
			name: "mismatched weekday",
			raw: RawCalendar{
				// 2024-01-08 is Monday (1), not Sunday (0).
				Weeks: []RawWeek{
					{ContributionDays: []RawDay{{Date: "2024-01-08", Weekday: 0, ContributionCount: 1, ContributionLevel: "FIRST_QUARTILE"}}},
				},
			},
		},
		{
			name: "negative contribution count",
			raw: RawCalendar{
				Weeks: []RawWeek{
					{ContributionDays: []RawDay{{Date: "2024-01-07", Weekday: 0, ContributionCount: -1, ContributionLevel: "NONE"}}},
				},
			},
		},
		{
			name: "negative total contributions",
			raw: RawCalendar{
				TotalContributions: -1,
				Weeks: []RawWeek{
					{ContributionDays: []RawDay{{Date: "2024-01-07", Weekday: 0, ContributionCount: 0, ContributionLevel: "NONE"}}},
				},
			},
		},
		{
			name: "unknown contribution level",
			raw: RawCalendar{
				Weeks: []RawWeek{
					{ContributionDays: []RawDay{{Date: "2024-01-07", Weekday: 0, ContributionCount: 1, ContributionLevel: "UNKNOWN"}}},
				},
			},
		},
		{
			name: "duplicate weekday in week",
			raw: RawCalendar{
				Weeks: []RawWeek{
					{ContributionDays: []RawDay{
						{Date: "2024-01-07", Weekday: 0, ContributionCount: 1, ContributionLevel: "FIRST_QUARTILE"},
						{Date: "2024-01-14", Weekday: 0, ContributionCount: 1, ContributionLevel: "FIRST_QUARTILE"},
					}},
				},
			},
		},
		{
			name: "duplicate date across weeks",
			raw: RawCalendar{
				Weeks: []RawWeek{
					{ContributionDays: []RawDay{
						{Date: "2024-01-07", Weekday: 0, ContributionCount: 1, ContributionLevel: "FIRST_QUARTILE"},
					}},
					{ContributionDays: []RawDay{
						{Date: "2024-01-07", Weekday: 0, ContributionCount: 1, ContributionLevel: "FIRST_QUARTILE"},
					}},
				},
			},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := NewBoard(tc.raw); err == nil {
				t.Fatalf("NewBoard(%s) expected error, got nil", tc.name)
			}
		})
	}
}

func TestBoard_BoundsCellAtAndValidCellsOrdering(t *testing.T) {
	// Start on 2024-01-05 (Friday, weekday 5) for 2 weeks:
	// Week 0: Fri(5), Sat(6)
	// Week 1: Sun(0)..Sat(6)
	raw := makeContinuousCalendar(t, "2024-01-05", 2, func(dayIdx int, _ string) (int, string) {
		return dayIdx, "FIRST_QUARTILE"
	})

	b, err := NewBoard(raw)
	if err != nil {
		t.Fatalf("NewBoard unexpected error: %v", err)
	}

	outOfBounds := []Coord{
		{-1, 0},
		{0, -1},
		{2, 0},
		{0, 7},
		{100, 100},
	}
	for _, c := range outOfBounds {
		if b.InBounds(c) {
			t.Errorf("InBounds(%+v) = true, want false", c)
		}
		if b.IsValid(c) {
			t.Errorf("IsValid(%+v) = true, want false", c)
		}
		if cell, ok := b.CellAt(c); ok || cell != (Cell{}) {
			t.Errorf("CellAt(%+v) = (%+v, %v), want (zero, false)", c, cell, ok)
		}
	}

	valid := b.ValidCells()
	if len(valid) != b.ValidCount || len(valid) != 9 {
		t.Fatalf("len(ValidCells()) = %d (ValidCount=%d), want 9", len(valid), b.ValidCount)
	}

	wantOrder := []Coord{
		{0, 5}, {0, 6},
		{1, 0}, {1, 1}, {1, 2}, {1, 3}, {1, 4}, {1, 5}, {1, 6},
	}
	for i, c := range wantOrder {
		if valid[i].Coord != c {
			t.Fatalf("ValidCells()[%d].Coord = %+v, want %+v", i, valid[i].Coord, c)
		}
		if valid[i].Count != i {
			t.Fatalf("ValidCells()[%d].Count = %d, want %d", i, valid[i].Count, i)
		}
	}

	var nilBoard *Board
	if nilBoard.InBounds(Coord{0, 0}) || nilBoard.IsValid(Coord{0, 0}) {
		t.Errorf("nil Board should return false for InBounds/IsValid")
	}
	if _, ok := nilBoard.CellAt(Coord{0, 0}); ok {
		t.Errorf("nil Board CellAt should return false")
	}
	if nilBoard.ValidCells() != nil {
		t.Errorf("nil Board ValidCells should return nil")
	}
}
