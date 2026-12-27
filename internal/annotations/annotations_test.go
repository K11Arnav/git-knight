package annotations

import (
	"reflect"
	"testing"

	"github.com/K11Arnav/git-knight/internal/calendar"
	"github.com/K11Arnav/git-knight/internal/knight"
)

func TestDefaultSpecs(t *testing.T) {
	specs := DefaultSpecs()
	wantKinds := []Kind{KindBrilliant, KindGreat, KindBest, KindInaccuracy, KindMistake, KindBlunder}
	wantSymbols := []string{"!!", "!", "✓", "?!", "?", "??"}
	wantLabels := []string{"Brilliant", "Great", "Best", "Inaccuracy", "Mistake", "Blunder"}
	total := 0
	for i, spec := range specs {
		if spec.Kind != wantKinds[i] || spec.Symbol != wantSymbols[i] || spec.Label != wantLabels[i] {
			t.Errorf("spec[%d] = %+v", i, spec)
		}
		total += spec.Weight
	}
	if total != 100 {
		t.Fatalf("weights sum to %d, want 100", total)
	}
	specs[0].Label = "changed"
	if DefaultSpecs()[0].Label != "Brilliant" {
		t.Fatal("DefaultSpecs did not return a fresh slice")
	}
}

func TestParseMode(t *testing.T) {
	for input, want := range map[string]Mode{" random ": ModeRandom, "HEURISTIC": ModeHeuristic, "Contributions": ModeContributions} {
		got, err := ParseMode(input)
		if err != nil || got != want {
			t.Errorf("ParseMode(%q) = %q, %v; want %q", input, got, err, want)
		}
	}
	if _, err := ParseMode("other"); err == nil {
		t.Fatal("expected invalid mode error")
	}
}

func TestParseWeights(t *testing.T) {
	got, err := ParseWeights("Brilliant=5,great=15,best=35,inaccuracy=20,mistake=15,blunder=10")
	if err != nil || got[KindBest] != 35 || len(got) != 6 {
		t.Fatalf("ParseWeights = %v, %v", got, err)
	}
	for _, input := range []string{"unknown=1", "best=-1", "best=0", "broken", "best=1,best=2"} {
		if _, err := ParseWeights(input); err == nil {
			t.Errorf("ParseWeights(%q) unexpectedly succeeded", input)
		}
	}
}

func TestRandomGeneration(t *testing.T) {
	route := routeWithSteps(1000)
	a, err := Generate(route, Config{Seed: 42})
	if err != nil {
		t.Fatal(err)
	}
	b, _ := Generate(route, Config{Seed: 42})
	if !reflect.DeepEqual(a, b) {
		t.Fatal("same seed produced different annotations")
	}
	c, _ := Generate(route, Config{Seed: 43})
	if reflect.DeepEqual(a, c) {
		t.Fatal("different seeds produced identical annotations")
	}
	lookup := make(map[Kind]Spec)
	for _, spec := range DefaultSpecs() {
		lookup[spec.Kind] = spec
	}
	counts := make(map[Kind]int)
	for _, annotation := range a {
		spec, ok := lookup[annotation.Kind]
		if !ok || annotation.Symbol != spec.Symbol || annotation.Label != spec.Label {
			t.Fatalf("invalid annotation: %+v", annotation)
		}
		counts[annotation.Kind]++
	}
	for _, spec := range DefaultSpecs() {
		rate := float64(counts[spec.Kind]) / float64(len(a))
		if diff := rate - float64(spec.Weight)/100; diff < -0.06 || diff > 0.06 {
			t.Errorf("%s distribution %.3f outside tolerance", spec.Kind, rate)
		}
	}
	for _, annotation := range mustGenerate(t, routeWithSteps(100), Config{Weights: map[Kind]int{KindBrilliant: 100}}) {
		if annotation.Kind != KindBrilliant {
			t.Fatalf("custom weights yielded %s", annotation.Kind)
		}
	}
	for _, weights := range []map[Kind]int{{KindBest: -1}, {KindBest: 0}, {Kind("unknown"): 1}} {
		if _, err := Generate(routeWithSteps(1), Config{Weights: weights}); err == nil {
			t.Errorf("invalid weights %v succeeded", weights)
		}
	}
}

func TestHeuristicVerdicts(t *testing.T) {
	tests := []struct {
		name string
		step knight.Step
		want Kind
	}{
		{"blunder", knight.Step{To: coord(1), Candidates: []knight.CandidateEval{{To: coord(1), OnwardDegree: 0, Score: 1}, {To: coord(2), OnwardDegree: 2, OnwardFresh: 1, Score: 3}}}, KindBlunder},
		{"mistake revisit", knight.Step{To: coord(1), Revisit: true, Candidates: []knight.CandidateEval{{To: coord(1), OnwardDegree: 1, Score: 2}, {To: coord(2), Unvisited: true, OnwardDegree: 1, OnwardFresh: 1, Score: 3}}}, KindMistake},
		{"inaccuracy", knight.Step{To: coord(1), Candidates: []knight.CandidateEval{{To: coord(1), Score: 0}, {To: coord(2), Score: 8}}}, KindInaccuracy},
		{"brilliant", knight.Step{To: coord(1), Candidates: []knight.CandidateEval{{To: coord(1), Unvisited: true, Contribution: 3, Intensity: calendar.IntensityThirdQuartile, OnwardFresh: 2, Score: 10}, {To: coord(2), Score: 10}}}, KindBrilliant},
		{"great", knight.Step{To: coord(1), Candidates: []knight.CandidateEval{{To: coord(1), Unvisited: true, Contribution: 1, OnwardFresh: 1, Score: 10}, {To: coord(2), Score: 10}}}, KindGreat},
		{"best", knight.Step{To: coord(1), Candidates: []knight.CandidateEval{{To: coord(1), Unvisited: true, Score: 10}, {To: coord(2), Score: 10}}}, KindBest},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			route := knight.Route{Steps: []knight.Step{test.step}}
			got, err := Generate(route, Config{Mode: ModeHeuristic, Seed: 1})
			if err != nil || got[0].Kind != test.want {
				t.Fatalf("got %+v, %v; want %s", got, err, test.want)
			}
			other, _ := Generate(route, Config{Mode: ModeHeuristic, Seed: 999})
			if !reflect.DeepEqual(got, other) {
				t.Fatal("heuristic output depends on seed")
			}
		})
	}
}

func TestContributionsMode(t *testing.T) {
	stepWithCount := func(i, count int) knight.Step {
		return knight.Step{Index: i + 1, To: coord(i), TargetCell: calendar.Cell{Count: count}}
	}
	route := knight.Route{Steps: []knight.Step{
		stepWithCount(0, 25), stepWithCount(1, 10), stepWithCount(2, 9),
		stepWithCount(3, 5), stepWithCount(4, 4), stepWithCount(5, 1),
	}}
	got := mustGenerate(t, route, Config{Mode: ModeContributions, Seed: 42})
	want := []Kind{KindBrilliant, KindBrilliant, KindGreat, KindGreat, KindBest, KindBest}
	for i, annotation := range got {
		if annotation.Kind != want[i] {
			t.Errorf("step %d (%d contributions) = %s, want %s", i, route.Steps[i].TargetCell.Count, annotation.Kind, want[i])
		}
	}
	// Deterministic for the same seed, and busy days ignore the seed.
	again := mustGenerate(t, route, Config{Mode: ModeContributions, Seed: 42})
	if !reflect.DeepEqual(got, again) {
		t.Fatal("same seed produced different contribution annotations")
	}
	other := mustGenerate(t, route, Config{Mode: ModeContributions, Seed: 999})
	if !reflect.DeepEqual(got, other) {
		t.Fatal("contribution tiers should not depend on seed when no day falls back to random")
	}
}

func TestContributionsModeQuietDaysFallBackToRandom(t *testing.T) {
	route := knight.Route{Steps: []knight.Step{
		{Index: 1, TargetCell: calendar.Cell{Count: 0}},
		{Index: 2, TargetCell: calendar.Cell{Count: 0}},
	}}
	// Custom weights fully control zero-contribution days.
	for _, annotation := range mustGenerate(t, route, Config{
		Mode: ModeContributions, Seed: 7, Weights: map[Kind]int{KindBlunder: 100},
	}) {
		if annotation.Kind != KindBlunder {
			t.Fatalf("zero-contribution day = %s, want blunder from custom weights", annotation.Kind)
		}
	}
	// Same seed reproduces the fallback draws.
	a := mustGenerate(t, routeWithSteps(50), Config{Mode: ModeContributions, Seed: 3})
	b := mustGenerate(t, routeWithSteps(50), Config{Mode: ModeContributions, Seed: 3})
	if !reflect.DeepEqual(a, b) {
		t.Fatal("zero-day fallback is not deterministic for a fixed seed")
	}
	// A custom Best threshold above 1 sends low days to the random fallback too.
	low := knight.Route{Steps: []knight.Step{{Index: 1, TargetCell: calendar.Cell{Count: 2}}}}
	thresholds := ContributionThresholds{Brilliant: 20, Great: 10, Best: 3}
	for _, annotation := range mustGenerate(t, low, Config{
		Mode: ModeContributions, Seed: 1, ContributionThresholds: &thresholds,
		Weights: map[Kind]int{KindMistake: 100},
	}) {
		if annotation.Kind != KindMistake {
			t.Fatalf("below-threshold day = %s, want mistake from custom weights", annotation.Kind)
		}
	}
}

func TestParseContributionThresholds(t *testing.T) {
	got, err := ParseContributionThresholds("brilliant=8,great=3")
	if err != nil || got != (ContributionThresholds{Brilliant: 8, Great: 3, Best: 1}) {
		t.Fatalf("ParseContributionThresholds = %+v, %v", got, err)
	}
	for _, input := range []string{"", "brilliant=5,great=5,best=1", "brilliant=5,great=3,best=3", "great=0", "best=-1", "mistake=2", "broken", "best=1,best=2"} {
		if _, err := ParseContributionThresholds(input); err == nil {
			t.Errorf("ParseContributionThresholds(%q) unexpectedly succeeded", input)
		}
	}
	route := routeWithSteps(1)
	for _, thresholds := range []ContributionThresholds{{Brilliant: 1, Great: 2, Best: 3}, {Brilliant: 10, Great: 5, Best: 0}} {
		if _, err := Generate(route, Config{Mode: ModeContributions, ContributionThresholds: &thresholds}); err == nil {
			t.Errorf("invalid thresholds %+v unexpectedly accepted", thresholds)
		}
	}
}

func TestEmptyAndInvalidMode(t *testing.T) {
	got, err := Generate(knight.Route{}, Config{})
	if err != nil || got == nil || len(got) != 0 {
		t.Fatalf("empty route = %#v, %v", got, err)
	}
	if _, err := Generate(knight.Route{}, Config{Mode: "invalid"}); err == nil {
		t.Fatal("expected invalid mode error even for empty route")
	}
}

func routeWithSteps(n int) knight.Route {
	steps := make([]knight.Step, n)
	for i := range steps {
		steps[i].Index = i + 1
	}
	return knight.Route{Steps: steps}
}

func coord(x int) calendar.Coord { return calendar.Coord{X: x} }

func mustGenerate(t *testing.T, route knight.Route, cfg Config) []Annotation {
	t.Helper()
	got, err := Generate(route, cfg)
	if err != nil {
		t.Fatal(err)
	}
	return got
}
