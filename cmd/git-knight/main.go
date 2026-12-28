package main

import (
	"bytes"
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/K11Arnav/git-knight/internal/annotations"
	"github.com/K11Arnav/git-knight/internal/calendar"
	"github.com/K11Arnav/git-knight/internal/github"
	"github.com/K11Arnav/git-knight/internal/knight"
	"github.com/K11Arnav/git-knight/internal/render"
)

const maxAllowedMoves = 200

type svgArtifact struct {
	filename string
	opts     render.Options
	data     []byte
}

func main() {
	err := run(context.Background(), os.Args[1:], os.Getenv, time.Now, os.Stdout, os.Stderr)
	if err != nil {
		if errors.Is(err, flag.ErrHelp) {
			os.Exit(0)
		}
		fmt.Fprintf(os.Stderr, "git-knight: %v\n", err)
		os.Exit(1)
	}
}

func run(
	ctx context.Context,
	args []string,
	lookupEnv func(string) string,
	now func() time.Time,
	stdout, stderr io.Writer,
) error {
	if ctx == nil {
		ctx = context.Background()
	}
	if lookupEnv == nil {
		lookupEnv = func(string) string { return "" }
	}
	if now == nil {
		now = time.Now
	}
	if stdout == nil {
		stdout = io.Discard
	}
	if stderr == nil {
		stderr = io.Discard
	}

	var (
		user           string
		fixturePath    string
		seedStr        string
		moves          int
		outDir         string
		annotationMode string
		weightsStr     string
		thresholdsStr  string
		loop           bool
	)

	fs := flag.NewFlagSet("git-knight", flag.ContinueOnError)
	fs.SetOutput(stderr)
	fs.StringVar(&user, "user", "", "GitHub username to fetch via GraphQL API (or display/seed username with --fixture)")
	fs.StringVar(&fixturePath, "fixture", "", "Path to local contribution calendar JSON fixture (offline mode)")
	fs.StringVar(&seedStr, "seed", "", "Explicit base-10 int64 seed for deterministic tour and annotations")
	fs.IntVar(&moves, "moves", knight.DefaultMaxMoves, "Maximum number of knight moves (0..200)")
	fs.StringVar(&outDir, "output", "dist", "Output directory for generated SVG files")
	fs.StringVar(&annotationMode, "annotation-mode", string(annotations.ModeRandom), "Annotation mode: random, heuristic or contributions")
	fs.StringVar(&weightsStr, "weights", "", "Comma-separated weight overrides for random draws (random mode, and quiet days in contributions mode; e.g. brilliant=5,great=15,best=35,inaccuracy=20,mistake=15,blunder=10)")
	fs.StringVar(&thresholdsStr, "contribution-thresholds", "", "Minimum daily contribution counts for contributions mode (e.g. brilliant=10,great=5,best=1; defaults brilliant=10,great=5,best=1)")
	fs.BoolVar(&loop, "loop", true, "Cycle through randomized tours indefinitely (use --loop=false for one tour)")

	if err := fs.Parse(args); err != nil {
		return err
	}
	if fs.NArg() > 0 {
		return fmt.Errorf("unexpected positional arguments: %s", strings.Join(fs.Args(), " "))
	}

	fixturePath = strings.TrimSpace(fixturePath)
	outDir = strings.TrimSpace(outDir)
	seedStr = strings.TrimSpace(seedStr)

	if user == "" && fixturePath == "" {
		return errors.New("either --user or --fixture must be provided")
	}
	if user != "" {
		if err := github.ValidateUsername(user); err != nil {
			return fmt.Errorf("invalid --user: %w", err)
		}
	}
	if moves < 0 || moves > maxAllowedMoves {
		return fmt.Errorf("--moves must be between 0 and %d, got %d", maxAllowedMoves, moves)
	}
	if outDir == "" {
		return errors.New("--output directory must not be empty")
	}

	mode, err := annotations.ParseMode(annotationMode)
	if err != nil {
		return fmt.Errorf("invalid --annotation-mode: %w", err)
	}

	var weights map[annotations.Kind]int
	if weightsStr != "" {
		weights, err = annotations.ParseWeights(weightsStr)
		if err != nil {
			return fmt.Errorf("invalid --weights: %w", err)
		}
	}

	var thresholds *annotations.ContributionThresholds
	if thresholdsStr != "" {
		parsed, parseErr := annotations.ParseContributionThresholds(thresholdsStr)
		if parseErr != nil {
			return fmt.Errorf("invalid --contribution-thresholds: %w", parseErr)
		}
		thresholds = &parsed
	}

	var (
		seed        int64
		hasExplicit bool
	)
	if seedStr != "" {
		seed, err = strconv.ParseInt(seedStr, 10, 64)
		if err != nil {
			return fmt.Errorf("invalid --seed %q: must be a base-10 64-bit integer", seedStr)
		}
		hasExplicit = true
	}

	var raw calendar.RawCalendar
	if fixturePath != "" {
		raw, err = github.LoadFixture(fixturePath)
		if err != nil {
			return err
		}
		if user != "" {
			raw.Username = user
		}
	} else {
		token := strings.TrimSpace(lookupEnv("GITHUB_TOKEN"))
		if token == "" {
			return errors.New("GITHUB_TOKEN environment variable is required when --fixture is not provided")
		}
		client := github.NewClient(github.ClientOptions{Token: token})
		raw, err = client.FetchCalendar(ctx, user)
		if err != nil {
			return err
		}
	}

	if !hasExplicit {
		seedUser := user
		if seedUser == "" {
			seedUser = strings.TrimSpace(raw.Username)
		}
		if seedUser == "" {
			seedUser = "fixture"
		}
		seed = knight.DefaultSeed(seedUser, now().UTC())
	}

	board, err := calendar.NewBoard(raw)
	if err != nil {
		return fmt.Errorf("build calendar board: %w", err)
	}

	routes := knight.PlanTours(board, knight.PlanOptions{MaxMoves: moves, Seed: seed}, loop)
	tours := make([]render.Tour, len(routes))
	for i, route := range routes {
		annots, err := annotations.Generate(route, annotations.Config{
			Mode:                   mode,
			Seed:                   route.Seed,
			Weights:                weights,
			ContributionThresholds: thresholds,
		})
		if err != nil {
			return fmt.Errorf("generate annotations: %w", err)
		}
		tours[i] = render.Tour{Route: route, Annotations: annots}
	}

	artifacts := []svgArtifact{
		{
			filename: "git-knight-light.svg",
			opts: render.Options{
				Theme:          render.ThemeLight,
				Animated:       true,
				Loop:           loop,
				RandomStart:    !hasExplicit,
				AnnotationMode: mode,
				Username:       board.Username,
			},
		},
		{
			filename: "git-knight-dark.svg",
			opts: render.Options{
				Theme:          render.ThemeDark,
				Animated:       true,
				Loop:           loop,
				RandomStart:    !hasExplicit,
				AnnotationMode: mode,
				Username:       board.Username,
			},
		},
		{
			filename: "git-knight-static.svg",
			opts: render.Options{
				Theme:          render.ThemeLight,
				Animated:       false,
				Loop:           false,
				AnnotationMode: mode,
				Username:       board.Username,
			},
		},
	}

	// Render all SVG outputs in memory before touching the output directory.
	for i := range artifacts {
		data, renderErr := render.RenderTours(board, tours, artifacts[i].opts)
		if renderErr != nil {
			return fmt.Errorf("render %s: %w", artifacts[i].filename, renderErr)
		}
		artifacts[i].data = data
	}

	if err := os.MkdirAll(outDir, 0o755); err != nil {
		return fmt.Errorf("create output directory %q: %w", outDir, err)
	}

	writtenPaths := make([]string, 0, len(artifacts))
	for _, art := range artifacts {
		outPath, writeErr := writeFileAtomic(outDir, art.filename, art.data)
		if writeErr != nil {
			return fmt.Errorf("write %s: %w", art.filename, writeErr)
		}
		writtenPaths = append(writtenPaths, outPath)
	}

	source := "github"
	if fixturePath != "" {
		source = fmt.Sprintf("fixture (%s)", fixturePath)
	}
	displayUser := strings.TrimSpace(board.Username)
	if displayUser == "" {
		displayUser = "(fixture)"
	}

	var summary bytes.Buffer
	fmt.Fprintf(&summary, "git-knight generated %d SVG files\n", len(writtenPaths))
	fmt.Fprintf(&summary, "  user:          %s\n", displayUser)
	fmt.Fprintf(&summary, "  source:        %s\n", source)
	fmt.Fprintf(&summary, "  contributions: %d\n", board.TotalContributions)
	fmt.Fprintf(&summary, "  moves:         %d (requested %d)\n", len(routes[0].Steps), moves)
	fmt.Fprintf(&summary, "  tours:         %d\n", len(tours))
	fmt.Fprintf(&summary, "  seed:          %d\n", seed)
	fmt.Fprintf(&summary, "  annotations:   %s\n", mode)
	fmt.Fprintf(&summary, "  loop:          %t\n", loop)
	for _, p := range writtenPaths {
		fmt.Fprintf(&summary, "  wrote:         %s\n", p)
	}
	if _, err := stdout.Write(summary.Bytes()); err != nil {
		return fmt.Errorf("write summary: %w", err)
	}

	return nil
}

func writeFileAtomic(dir, filename string, data []byte) (string, error) {
	target := filepath.Join(dir, filename)
	tmp, err := os.CreateTemp(dir, filename+".*.tmp")
	if err != nil {
		return "", err
	}
	tmpName := tmp.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tmpName)
		}
	}()

	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return "", err
	}
	if err := tmp.Chmod(0o644); err != nil {
		_ = tmp.Close()
		return "", err
	}
	if err := tmp.Close(); err != nil {
		return "", err
	}
	if err := os.Rename(tmpName, target); err != nil {
		return "", err
	}
	cleanup = false
	return target, nil
}
