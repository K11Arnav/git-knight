package calendar

import (
	"errors"
	"fmt"
	"time"
)

const daysPerWeek = 7

// Intensity represents the GitHub contribution intensity level for a day.
type Intensity int

const (
	IntensityNone Intensity = iota
	IntensityFirstQuartile
	IntensitySecondQuartile
	IntensityThirdQuartile
	IntensityFourthQuartile
)

// RawCalendar mirrors the GitHub contribution calendar payload.
type RawCalendar struct {
	Username           string    `json:"username,omitempty"`
	TotalContributions int       `json:"totalContributions"`
	Weeks              []RawWeek `json:"weeks"`
}

// RawWeek represents a single column (Sunday through Saturday) in RawCalendar.
type RawWeek struct {
	ContributionDays []RawDay `json:"contributionDays"`
}

// RawDay represents a single day entry within a RawWeek.
type RawDay struct {
	Date              string `json:"date"`
	Weekday           int    `json:"weekday"`
	ContributionCount int    `json:"contributionCount"`
	ContributionLevel string `json:"contributionLevel"`
}

// ParseContributionLevel converts a GitHub GraphQL ContributionLevel enum string into an Intensity.
func ParseContributionLevel(level string) (Intensity, error) {
	switch level {
	case "NONE":
		return IntensityNone, nil
	case "FIRST_QUARTILE":
		return IntensityFirstQuartile, nil
	case "SECOND_QUARTILE":
		return IntensitySecondQuartile, nil
	case "THIRD_QUARTILE":
		return IntensityThirdQuartile, nil
	case "FOURTH_QUARTILE":
		return IntensityFourthQuartile, nil
	default:
		return IntensityNone, fmt.Errorf("unknown contribution level %q", level)
	}
}

// Coord represents a grid coordinate where X is the week column and Y is the weekday row.
type Coord struct {
	X int
	Y int
}

// Cell represents a single slot in the contribution calendar grid.
type Cell struct {
	Coord     Coord
	Valid     bool
	Date      string
	Weekday   int
	WeekIndex int
	Count     int
	Intensity Intensity
}

// Board represents a validated contribution calendar as a Width x 7 grid of Cells.
type Board struct {
	Username           string
	TotalContributions int
	Width              int
	Height             int
	Cells              [][]Cell
	ValidCount         int
	ActiveCount        int
}

// NewBoard validates raw and constructs a Width x 7 Board.
// Partial first and last weeks leave missing weekday slots as Valid: false.
func NewBoard(raw RawCalendar) (*Board, error) {
	if len(raw.Weeks) == 0 {
		return nil, errors.New("calendar must contain at least one week")
	}
	if raw.TotalContributions < 0 {
		return nil, fmt.Errorf("totalContributions must be non-negative, got %d", raw.TotalContributions)
	}

	width := len(raw.Weeks)
	cells := make([][]Cell, width)
	for x := 0; x < width; x++ {
		col := make([]Cell, daysPerWeek)
		for y := 0; y < daysPerWeek; y++ {
			col[y] = Cell{
				Coord:     Coord{X: x, Y: y},
				Valid:     false,
				WeekIndex: x,
				Weekday:   y,
			}
		}
		cells[x] = col
	}

	seenDates := make(map[string]struct{})
	validCount := 0
	activeCount := 0

	for x, week := range raw.Weeks {
		for _, day := range week.ContributionDays {
			parsedDate, err := time.Parse("2006-01-02", day.Date)
			if err != nil {
				return nil, fmt.Errorf("week %d: invalid date %q: %w", x, day.Date, err)
			}
			if day.Weekday < 0 || day.Weekday >= daysPerWeek {
				return nil, fmt.Errorf("week %d date %s: weekday %d out of range [0, 6]", x, day.Date, day.Weekday)
			}
			if int(parsedDate.Weekday()) != day.Weekday {
				return nil, fmt.Errorf(
					"week %d date %s: weekday mismatch: got %d, want %d (%s)",
					x, day.Date, day.Weekday, int(parsedDate.Weekday()), parsedDate.Weekday(),
				)
			}
			if day.ContributionCount < 0 {
				return nil, fmt.Errorf("week %d date %s: contributionCount must be non-negative, got %d", x, day.Date, day.ContributionCount)
			}
			intensity, err := ParseContributionLevel(day.ContributionLevel)
			if err != nil {
				return nil, fmt.Errorf("week %d date %s: %w", x, day.Date, err)
			}

			y := day.Weekday
			if cells[x][y].Valid {
				return nil, fmt.Errorf("week %d: duplicate weekday %d (existing date %s, new date %s)", x, y, cells[x][y].Date, day.Date)
			}
			if _, exists := seenDates[day.Date]; exists {
				return nil, fmt.Errorf("week %d: duplicate date %s", x, day.Date)
			}
			seenDates[day.Date] = struct{}{}

			cells[x][y] = Cell{
				Coord:     Coord{X: x, Y: y},
				Valid:     true,
				Date:      day.Date,
				Weekday:   y,
				WeekIndex: x,
				Count:     day.ContributionCount,
				Intensity: intensity,
			}
			validCount++
			if day.ContributionCount > 0 {
				activeCount++
			}
		}
	}

	if validCount == 0 {
		return nil, errors.New("calendar contains no valid contribution days")
	}

	return &Board{
		Username:           raw.Username,
		TotalContributions: raw.TotalContributions,
		Width:              width,
		Height:             daysPerWeek,
		Cells:              cells,
		ValidCount:         validCount,
		ActiveCount:        activeCount,
	}, nil
}

// InBounds reports whether c lies within the [0, Width) x [0, Height) grid.
func (b *Board) InBounds(c Coord) bool {
	if b == nil {
		return false
	}
	return c.X >= 0 && c.X < b.Width && c.Y >= 0 && c.Y < b.Height &&
		c.X < len(b.Cells) && c.Y < len(b.Cells[c.X])
}

// IsValid reports whether c is within bounds and represents a populated calendar day.
func (b *Board) IsValid(c Coord) bool {
	if !b.InBounds(c) {
		return false
	}
	return b.Cells[c.X][c.Y].Valid
}

// CellAt returns the Cell at c and true if c is in bounds, or a zero Cell and false otherwise.
func (b *Board) CellAt(c Coord) (Cell, bool) {
	if !b.InBounds(c) {
		return Cell{}, false
	}
	return b.Cells[c.X][c.Y], true
}

// ValidCells returns all populated cells in column-major order (X ascending, then Y ascending).
func (b *Board) ValidCells() []Cell {
	if b == nil {
		return nil
	}
	out := make([]Cell, 0, b.ValidCount)
	for x := 0; x < b.Width && x < len(b.Cells); x++ {
		for y := 0; y < b.Height && y < len(b.Cells[x]); y++ {
			if b.Cells[x][y].Valid {
				out = append(out, b.Cells[x][y])
			}
		}
	}
	return out
}
