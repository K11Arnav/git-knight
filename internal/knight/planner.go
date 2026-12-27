package knight

import (
	"hash/fnv"
	"math"
	"math/rand"
	"sort"
	"strings"
	"time"

	"github.com/K11Arnav/git-knight/internal/calendar"
)

// DefaultMaxMoves is the default number of knight moves planned for a calendar tour.
const DefaultMaxMoves = 24

const scoreTemperature = 4.0

// CandidateEval captures the evaluation metrics for a single legal onward move.
type CandidateEval struct {
	To           calendar.Coord
	Unvisited    bool
	Contribution int
	Intensity    calendar.Intensity
	OnwardDegree int // total legal neighbors from To
	OnwardFresh  int // unvisited legal neighbors from To (assuming To is now visited)
	Score        float64
}

// Step records a single move in a planned knight route along with all evaluated candidates.
type Step struct {
	Index      int // 1-based move number
	From       calendar.Coord
	To         calendar.Coord
	Candidates []CandidateEval // all legal neighbors evaluated at this step (deterministic order)
	Revisit    bool
	TargetCell calendar.Cell
}

// Route represents a deterministic, seeded knight tour over a contribution calendar board.
type Route struct {
	Seed     int64
	Start    calendar.Coord
	HasStart bool
	Steps    []Step
	Stalled  bool // true if stopped early before reaching MaxMoves because no legal moves remained
}

// PlanOptions configures route planning.
type PlanOptions struct {
	MaxMoves int // if < 0, clamp to 0; note: 0 means static placement at Start with 0 moves
	Seed     int64
}

type startCandidate struct {
	coord calendar.Coord
	score float64
}

// DefaultSeed deterministically hashes a normalized username and UTC date into an int64 seed.
func DefaultSeed(username string, utcDate time.Time) int64 {
	key := strings.ToLower(strings.TrimSpace(username)) + ":" + utcDate.UTC().Format("2006-01-02")
	h := fnv.New64a()
	_, _ = h.Write([]byte(key))
	return int64(h.Sum64())
}

// Plan constructs a seeded knight route over board according to opts.
func Plan(board *calendar.Board, opts PlanOptions) Route {
	maxMoves := opts.MaxMoves
	if maxMoves < 0 {
		maxMoves = 0
	}
	if board == nil || board.ValidCount == 0 {
		return Route{
			Seed:     opts.Seed,
			HasStart: false,
			Stalled:  maxMoves > 0,
		}
	}

	rng := rand.New(rand.NewSource(opts.Seed))
	start, hasMoves, ok := selectStart(board, rng)
	if !ok {
		return Route{
			Seed:     opts.Seed,
			HasStart: false,
			Stalled:  maxMoves > 0,
		}
	}
	if !hasMoves {
		return Route{
			Seed:     opts.Seed,
			Start:    start,
			HasStart: true,
			Stalled:  maxMoves > 0,
		}
	}

	route := Route{
		Seed:     opts.Seed,
		Start:    start,
		HasStart: true,
		Steps:    make([]Step, 0, maxMoves),
	}

	visited := make(map[calendar.Coord]bool, maxMoves+1)
	visited[start] = true

	current := start
	var prev calendar.Coord
	hasPrev := false

	for i := 1; i <= maxMoves; i++ {
		neighbors := LegalNeighbors(board, current)
		if len(neighbors) == 0 {
			route.Stalled = true
			break
		}

		evals := evaluateNeighbors(board, current, neighbors, visited, prev, hasPrev, i, maxMoves)
		chosen := pickNextMove(evals, prev, hasPrev, rng)

		targetCell, _ := board.CellAt(chosen)
		route.Steps = append(route.Steps, Step{
			Index:      i,
			From:       current,
			To:         chosen,
			Candidates: evals,
			Revisit:    visited[chosen],
			TargetCell: targetCell,
		})

		visited[chosen] = true
		prev = current
		hasPrev = true
		current = chosen
	}

	return route
}

func selectStart(board *calendar.Board, rng *rand.Rand) (start calendar.Coord, hasMoves bool, ok bool) {
	bandCols := int(math.Ceil(float64(board.Width) * 0.15))
	if bandCols < 8 {
		bandCols = 8
	}
	if bandCols > board.Width {
		bandCols = board.Width
	}

	candidates := collectStartCandidates(board, 0, bandCols)
	if len(candidates) == 0 {
		candidates = collectStartCandidates(board, 0, board.Width)
	}
	if len(candidates) == 0 {
		first, found := firstValidCoord(board)
		return first, false, found
	}

	sort.Slice(candidates, func(i, j int) bool {
		if candidates[i].score != candidates[j].score {
			return candidates[i].score > candidates[j].score
		}
		if candidates[i].coord.X != candidates[j].coord.X {
			return candidates[i].coord.X < candidates[j].coord.X
		}
		return candidates[i].coord.Y < candidates[j].coord.Y
	})

	poolSize := min(len(candidates), 6)
	scores := make([]float64, poolSize)
	for i := 0; i < poolSize; i++ {
		scores[i] = candidates[i].score
	}
	idx := weightedIndex(scores, rng, scoreTemperature)
	return candidates[idx].coord, true, true
}

func collectStartCandidates(board *calendar.Board, startX, endX int) []startCandidate {
	var out []startCandidate
	for x := startX; x < endX && x < len(board.Cells); x++ {
		for y := 0; y < board.Height && y < len(board.Cells[x]); y++ {
			c := calendar.Coord{X: x, Y: y}
			if !board.IsValid(c) {
				continue
			}
			deg := len(LegalNeighbors(board, c))
			if deg == 0 {
				continue
			}
			cell, _ := board.CellAt(c)
			score := -float64(c.X)*1.5 + float64(deg)*1.5
			if cell.Count > 0 {
				score += 8.0 + float64(cell.Intensity)*3.0
			}
			out = append(out, startCandidate{coord: c, score: score})
		}
	}
	return out
}

func firstValidCoord(board *calendar.Board) (calendar.Coord, bool) {
	for x := 0; x < board.Width && x < len(board.Cells); x++ {
		for y := 0; y < board.Height && y < len(board.Cells[x]); y++ {
			c := calendar.Coord{X: x, Y: y}
			if board.IsValid(c) {
				return c, true
			}
		}
	}
	return calendar.Coord{}, false
}

func evaluateNeighbors(
	board *calendar.Board,
	current calendar.Coord,
	neighbors []calendar.Coord,
	visited map[calendar.Coord]bool,
	prev calendar.Coord,
	hasPrev bool,
	stepIndex int,
	maxMoves int,
) []CandidateEval {
	evals := make([]CandidateEval, 0, len(neighbors))
	for _, to := range neighbors {
		unvisited := !visited[to]
		cell, _ := board.CellAt(to)
		onward := LegalNeighbors(board, to)
		onwardDegree := len(onward)

		onwardFresh := 0
		for _, n := range onward {
			if !visited[n] && n != to {
				onwardFresh++
			}
		}

		score := 0.0
		if unvisited {
			score += 40.0
		} else {
			score -= 15.0
		}

		if unvisited && cell.Count > 0 {
			score += 10.0 + float64(cell.Intensity)*4.5
		} else if !unvisited && cell.Count > 0 {
			score += 2.0
		}

		if onwardDegree == 0 && stepIndex < maxMoves {
			score -= 50.0
		} else if onwardFresh == 0 && stepIndex < maxMoves {
			score -= 12.0
		} else {
			score += float64(min(onwardFresh, 5)) * 2.0
		}

		dx := to.X - current.X
		if dx > 0 {
			score += 3.5
		} else if dx < 0 {
			score -= 1.5
		}

		if hasPrev && to == prev {
			score -= 18.0
		}

		evals = append(evals, CandidateEval{
			To:           to,
			Unvisited:    unvisited,
			Contribution: cell.Count,
			Intensity:    cell.Intensity,
			OnwardDegree: onwardDegree,
			OnwardFresh:  onwardFresh,
			Score:        score,
		})
	}
	return evals
}

func pickNextMove(evals []CandidateEval, prev calendar.Coord, hasPrev bool, rng *rand.Rand) calendar.Coord {
	unvisited := make([]CandidateEval, 0, len(evals))
	for _, ev := range evals {
		if ev.Unvisited {
			unvisited = append(unvisited, ev)
		}
	}

	if len(unvisited) > 0 {
		sort.SliceStable(unvisited, func(i, j int) bool {
			return unvisited[i].Score > unvisited[j].Score
		})
		poolSize := min(len(unvisited), 4)
		scores := make([]float64, poolSize)
		for i := 0; i < poolSize; i++ {
			scores[i] = unvisited[i].Score
		}
		idx := weightedIndex(scores, rng, scoreTemperature)
		return unvisited[idx].To
	}

	// All legal neighbors are already visited; escape dead end while avoiding immediate backtrack if possible.
	pool := make([]CandidateEval, 0, len(evals))
	for _, ev := range evals {
		if !(hasPrev && ev.To == prev) {
			pool = append(pool, ev)
		}
	}
	if len(pool) == 0 {
		pool = append(pool, evals...)
	}

	sort.SliceStable(pool, func(i, j int) bool {
		if pool[i].OnwardFresh != pool[j].OnwardFresh {
			return pool[i].OnwardFresh > pool[j].OnwardFresh
		}
		return pool[i].Score > pool[j].Score
	})

	poolSize := min(len(pool), 4)
	scores := make([]float64, poolSize)
	for i := 0; i < poolSize; i++ {
		scores[i] = pool[i].Score
	}
	idx := weightedIndex(scores, rng, scoreTemperature)
	return pool[idx].To
}

func weightedIndex(scores []float64, rng *rand.Rand, temp float64) int {
	if len(scores) <= 1 {
		return 0
	}
	best := scores[0]
	for _, s := range scores[1:] {
		if s > best {
			best = s
		}
	}

	weights := make([]float64, len(scores))
	total := 0.0
	for i, s := range scores {
		w := math.Exp((s - best) / temp)
		weights[i] = w
		total += w
	}
	if total <= 0 || math.IsNaN(total) || math.IsInf(total, 0) {
		return 0
	}

	target := rng.Float64() * total
	cumulative := 0.0
	for i, w := range weights {
		cumulative += w
		if target < cumulative {
			return i
		}
	}
	return len(scores) - 1
}
