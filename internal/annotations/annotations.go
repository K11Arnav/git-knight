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
	ModeRandom        Mode = "random"
	ModeHeuristic     Mode = "heuristic"
	ModeContributions Mode = "contributions"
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
	// ContributionThresholds overrides the per-day count cutoffs used by
	// ModeContributions. Nil means DefaultContributionThresholds().
	ContributionThresholds *ContributionThresholds
}

// ContributionThresholds holds the minimum daily contribution count that
// earns each positive badge in ModeContributions.
type ContributionThresholds struct {
	Brilliant int
	Great     int
	Best      int
}

func DefaultContributionThresholds() ContributionThresholds {
	return ContributionThresholds{Brilliant: 10, Great: 5, Best: 1}
}

func (t ContributionThresholds) validate() error {
	if t.Brilliant <= 0 || t.Great <= 0 || t.Best <= 0 {
		return fmt.Errorf("contribution thresholds must be positive, got brilliant=%d,great=%d,best=%d", t.Brilliant, t.Great, t.Best)
	}
	if !(t.Brilliant > t.Great && t.Great > t.Best) {
		return fmt.Errorf("contribution thresholds must satisfy brilliant > great > best, got brilliant=%d,great=%d,best=%d", t.Brilliant, t.Great, t.Best)
	}
	return nil
}

// ParseContributionThresholds parses e.g. "brilliant=10,great=5,best=1".
// Omitted kinds keep their defaults.
func ParseContributionThresholds(s string) (ContributionThresholds, error) {
	thresholds := DefaultContributionThresholds()
	if strings.TrimSpace(s) == "" {
		return thresholds, fmt.Errorf("contribution thresholds must not be empty")
	}
	seen := make(map[string]bool)
	for _, part := range strings.Split(s, ",") {
		pair := strings.SplitN(strings.TrimSpace(part), "=", 2)
		if len(pair) != 2 {
			return thresholds, fmt.Errorf("invalid contribution threshold entry %q (want kind=count)", part)
		}
		name := strings.ToLower(strings.TrimSpace(pair[0]))
		value, err := strconv.Atoi(strings.TrimSpace(pair[1]))
		if err != nil {
			return thresholds, fmt.Errorf("contribution threshold for %q must be an integer", pair[0])
		}
		if seen[name] {
			return thresholds, fmt.Errorf("duplicate contribution threshold %q", pair[0])
		}
		seen[name] = true
		switch name {
		case string(KindBrilliant):
			thresholds.Brilliant = value
		case string(KindGreat):
			thresholds.Great = value
		case string(KindBest):
			thresholds.Best = value
		default:
			return thresholds, fmt.Errorf("unknown contribution threshold kind %q (want brilliant, great or best)", pair[0])
		}
	}
	if err := thresholds.validate(); err != nil {
		return thresholds, err
	}
	return thresholds, nil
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
	case string(ModeContributions):
		return ModeContributions, nil
	default:
		return "", fmt.Errorf("unknown annotation mode %q (want random, heuristic or contributions)", s)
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
	if mode != ModeRandom && mode != ModeHeuristic && mode != ModeContributions {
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
	if mode == ModeContributions {
		thresholds := DefaultContributionThresholds()
		if cfg.ContributionThresholds != nil {
			thresholds = *cfg.ContributionThresholds
		}
		if err := thresholds.validate(); err != nil {
			return nil, err
		}
		specs, err := randomSpecs(cfg.Weights)
		if err != nil {
			return nil, err
		}
		rng := rand.New(rand.NewSource(cfg.Seed ^ int64(0x517cc1b727220a95)))
		for _, step := range route.Steps {
			count := landingCount(step)
			switch {
			case count >= thresholds.Brilliant:
				spec := specFor(KindBrilliant)
				out = append(out, Annotation{step.Index, spec.Kind, spec.Symbol, spec.Label, fmt.Sprintf("Landed on a %d-contribution day", count)})
			case count >= thresholds.Great:
				spec := specFor(KindGreat)
				out = append(out, Annotation{step.Index, spec.Kind, spec.Symbol, spec.Label, fmt.Sprintf("Landed on a %d-contribution day", count)})
			case count >= thresholds.Best:
				spec := specFor(KindBest)
				out = append(out, Annotation{step.Index, spec.Kind, spec.Symbol, spec.Label, fmt.Sprintf("Landed on a %d-contribution day", count)})
			default:
				spec := draw(specs, rng)
				out = append(out, Annotation{step.Index, spec.Kind, spec.Symbol, spec.Label, "Simulated knight tour annotation"})
			}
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

// landingCount returns the contribution count of the square a step lands
// on, preferring the step's target cell and falling back to the matching
// evaluated candidate.
func landingCount(step knight.Step) int {
	if step.TargetCell.Count > 0 {
		return step.TargetCell.Count
	}
	for _, candidate := range step.Candidates {
		if candidate.To == step.To {
			return candidate.Contribution
		}
	}
	return step.TargetCell.Count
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
