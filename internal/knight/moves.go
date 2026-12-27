package knight

import "github.com/K11Arnav/git-knight/internal/calendar"

// KnightOffsets defines the 8 legal chess knight moves in a fixed deterministic order.
var KnightOffsets = [8]calendar.Coord{
	{X: 1, Y: 2},
	{X: 2, Y: 1},
	{X: 2, Y: -1},
	{X: 1, Y: -2},
	{X: -1, Y: -2},
	{X: -2, Y: -1},
	{X: -2, Y: 1},
	{X: -1, Y: 2},
}

// IsLegalMove reports whether moving from from to to is a valid chess knight move
// between two valid calendar cells on board.
func IsLegalMove(board *calendar.Board, from, to calendar.Coord) bool {
	if board == nil || !board.IsValid(from) || !board.IsValid(to) {
		return false
	}
	dx := absInt(to.X - from.X)
	dy := absInt(to.Y - from.Y)
	return (dx == 1 && dy == 2) || (dx == 2 && dy == 1)
}

// LegalNeighbors returns all valid calendar cells reachable from from in a single knight move,
// ordered deterministically by KnightOffsets. Returns nil if board is nil or from is not valid.
func LegalNeighbors(board *calendar.Board, from calendar.Coord) []calendar.Coord {
	if board == nil || !board.IsValid(from) {
		return nil
	}
	neighbors := make([]calendar.Coord, 0, len(KnightOffsets))
	for _, off := range KnightOffsets {
		to := calendar.Coord{X: from.X + off.X, Y: from.Y + off.Y}
		if board.IsValid(to) {
			neighbors = append(neighbors, to)
		}
	}
	return neighbors
}

func absInt(v int) int {
	if v < 0 {
		return -v
	}
	return v
}
