package annotations

import (
	"fmt"
	"math/rand"
	"strconv"
	"strings"

	"github.com/K11Arnav/git-knight/internal/calendar"
	"github.com/K11Arnav/git-knight/internal/knight"
)

type Mode string

const (
	ModeRandom    Mode = "random"
	ModeHeuristic Mode = "heuristic"
)

type Kind string

const (
	KindBrilliant  Kind = "brilliant"
	KindGreat      Kind = "great"
	KindBest       Kind = "best"
	KindInaccuracy Kind = "inaccuracy"
	KindMistake    Kind = "mistake"
	KindBlunder    Kind = "blunder"
)

type Spec struct {
	Kind   Kind
	Symbol string
	Label  string
	Weight int
}

type Annotation struct {
	StepIndex int
	Kind      Kind
	Symbol    string
	Label     string
	Reason    string
}

type Config struct {
	Mode    Mode
	Seed    int64
	Weights map[Kind]int
}

func DefaultSpecs() []Spec {
	return []Spec{
		{KindBrilliant, "!!", "Brilliant", 5},
		{KindGreat, "!", "Great", 15},
		{KindBest, "✓", "Best", 35},
		{KindInaccuracy, "?!", "Inaccuracy", 20},
		{KindMistake, "?", "Mistake", 15},
		{KindBlunder, "??", "Blunder", 10},
	}
}

func ParseMode(s string) (Mode, error) {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case string(ModeRandom):
		return ModeRandom, nil
	case string(ModeHeuristic):
		return ModeHeuristic, nil
	default:
		return "", fmt.Errorf("unknown annotation mode %q (want random or heuristic)", s)
	}
}

func ParseWeights(s string) (map[Kind]int, error) {
	weights := make(map[Kind]int)
	if strings.TrimSpace(s) == "" {
		return nil, fmt.Errorf("weights must not be empty")
	}
	for _, part := range strings.Split(s, ",") {
		pair := strings.SplitN(strings.TrimSpace(part), "=", 2)
		if len(pair) != 2 {
			return nil, fmt.Errorf("invalid weight entry %q (want kind=weight)", part)
		}
		kind := Kind(strings.ToLower(strings.TrimSpace(pair[0])))
		if !isKnownKind(kind) {
			return nil, fmt.Errorf("unknown annotation kind %q", pair[0])
		}
		if _, duplicate := weights[kind]; duplicate {
			return nil, fmt.Errorf("duplicate annotation kind %q", kind)
		}
		value, err := strconv.Atoi(strings.TrimSpace(pair[1]))
		if err != nil || value < 0 {
			return nil, fmt.Errorf("weight for %q must be a non-negative integer", kind)
		}
		weights[kind] = value
	}
	if total(weights) <= 0 {
		return nil, fmt.Errorf("total weight must be greater than zero")
	}
	return weights, nil
}

func Generate(route knight.Route, cfg Config) ([]Annotation, error) {
	mode := cfg.Mode
	if mode == "" {
		mode = ModeRandom
	}
	if mode != ModeRandom && mode != ModeHeuristic {
		return nil, fmt.Errorf("unknown annotation mode %q", mode)
	}
	if len(route.Steps) == 0 {
		return []Annotation{}, nil
	}

	out := make([]Annotation, 0, len(route.Steps))
	if mode == ModeRandom {
		specs, err := randomSpecs(cfg.Weights)
		if err != nil {
			return nil, err
		}
		rng := rand.New(rand.NewSource(cfg.Seed ^ int64(0x517cc1b727220a95)))
		for _, step := range route.Steps {
			spec := draw(specs, rng)
			out = append(out, Annotation{step.Index, spec.Kind, spec.Symbol, spec.Label, "Simulated knight tour annotation"})
		}
		return out, nil
	}
	for _, step := range route.Steps {
		spec, reason := evaluate(step)
		out = append(out, Annotation{step.Index, spec.Kind, spec.Symbol, spec.Label, reason})
	}
	return out, nil
}

func randomSpecs(weights map[Kind]int) ([]Spec, error) {
	specs := DefaultSpecs()
	if len(weights) != 0 {
		for kind := range weights {
			if !isKnownKind(kind) {
				return nil, fmt.Errorf("unknown annotation kind %q", kind)
			}
		}
		for i := range specs {
			specs[i].Weight = weights[specs[i].Kind]
		}
	}
	sum := 0
	for _, spec := range specs {
		if spec.Weight < 0 {
			return nil, fmt.Errorf("weight for %q must be non-negative", spec.Kind)
		}
		sum += spec.Weight
	}
	if sum <= 0 {
		return nil, fmt.Errorf("total weight must be greater than zero")
	}
	return specs, nil
}

func draw(specs []Spec, rng *rand.Rand) Spec {
	sum := 0
	for _, s := range specs {
		sum += s.Weight
	}
	n := rng.Intn(sum)
	for _, s := range specs {
		n -= s.Weight
		if n < 0 {
			return s
		}
	}
	return specs[len(specs)-1]
}

func evaluate(step knight.Step) (Spec, string) {
	var chosen knight.CandidateEval
	found := false
	var best knight.CandidateEval
	hasBest := false
	hasUnvisited := false
	hasFresh := false
	hasDegree := false
	hasHighActivity := false
	for _, candidate := range step.Candidates {
		if candidate.Unvisited {
			hasUnvisited = true
		}
		if candidate.OnwardFresh > 0 {
			hasFresh = true
		}
		if candidate.OnwardDegree > 0 {
			hasDegree = true
		}
		if candidate.Unvisited && candidate.Contribution > 0 && candidate.OnwardFresh > 0 {
			hasHighActivity = true
		}
		if !hasBest || candidate.Score > best.Score {
			best, hasBest = candidate, true
		}
		if candidate.To == step.To {
			chosen, found = candidate, true
		}
	}
	if !found {
		chosen = knight.CandidateEval{To: step.To, Unvisited: !step.Revisit, Contribution: step.TargetCell.Count, Intensity: step.TargetCell.Intensity}
	}
	gap := 0.0
	if hasBest {
		gap = best.Score - chosen.Score
	}
	if (chosen.OnwardDegree == 0 && hasDegree) ||
		(step.Revisit && hasHighActivity && gap >= 35) || gap >= 40 {
		return specFor(KindBlunder), "Entered a dead end or made a major scoring drop"
	}
	if (step.Revisit && hasUnvisited) ||
		(chosen.OnwardFresh == 0 && hasFresh) || gap >= 18 {
		return specFor(KindMistake), "Missed an available unvisited or stronger continuation"
	}
	if gap >= 6 {
		return specFor(KindInaccuracy), "Chose a weaker continuation than the best available move"
	}
	if gap <= 1.5 && chosen.Unvisited &&
		(chosen.Intensity >= calendar.IntensityThirdQuartile || chosen.Contribution >= 3) &&
		chosen.OnwardFresh >= 2 && len(step.Candidates) >= 2 {
		return specFor(KindBrilliant), "Unvisited high-activity square with strong onward mobility"
	}
	if gap <= 2.5 && chosen.Unvisited && chosen.Contribution > 0 && chosen.OnwardFresh >= 1 {
		return specFor(KindGreat), "Unvisited contribution square with onward continuation"
	}
	return specFor(KindBest), "Sound continuation across the available route"
}

func specFor(kind Kind) Spec {
	for _, spec := range DefaultSpecs() {
		if spec.Kind == kind {
			return spec
		}
	}
	panic("unknown annotation kind")
}

func isKnownKind(kind Kind) bool {
	switch kind {
	case KindBrilliant, KindGreat, KindBest, KindInaccuracy, KindMistake, KindBlunder:
		return true
	default:
		return false
	}
}

func total(weights map[Kind]int) int {
	sum := 0
	for _, weight := range weights {
		sum += weight
	}
	return sum
}
