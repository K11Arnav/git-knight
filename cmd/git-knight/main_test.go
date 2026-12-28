package main

import (
	"bytes"
	"context"
	"encoding/xml"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/K11Arnav/git-knight/internal/knight"
)

const fixtureCalendarPath = "../../testdata/calendar.json"

var expectedSVGFiles = []string{
	"git-knight-light.svg",
	"git-knight-dark.svg",
	"git-knight-static.svg",
}

func fixedNow() time.Time {
	return time.Date(2026, 6, 15, 12, 0, 0, 0, time.UTC)
}

func noEnv(string) string {
	return ""
}

func assertValidSVGFile(t *testing.T, path string) []byte {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	if len(data) == 0 {
		t.Fatalf("%s is empty", path)
	}
	text := string(data)
	if !strings.HasPrefix(text, "<svg") {
		t.Fatalf("%s does not start with <svg: %q", path, text[:min(len(text), 40)])
	}
	if !strings.HasSuffix(text, "</svg>\n") {
		tail := text
		if len(tail) > 40 {
			tail = tail[len(tail)-40:]
		}
		t.Fatalf("%s does not end with </svg>\\n: %q", path, tail)
	}

	dec := xml.NewDecoder(bytes.NewReader(data))
	for {
		_, err := dec.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			t.Fatalf("%s failed XML parsing: %v", path, err)
		}
	}
	return data
}

func TestOfflineFixtureEndToEndAndDeterminism(t *testing.T) {
	out1 := filepath.Join(t.TempDir(), "out1")
	var stdout1, stderr1 bytes.Buffer
	err := run(
		context.Background(),
		[]string{"--fixture", fixtureCalendarPath, "--seed", "42", "--moves", "24", "--output", out1},
		noEnv,
		fixedNow,
		&stdout1,
		&stderr1,
	)
	if err != nil {
		t.Fatalf("first run failed: %v (stderr: %s)", err, stderr1.String())
	}

	files1 := make(map[string][]byte, len(expectedSVGFiles))
	for _, name := range expectedSVGFiles {
		files1[name] = assertValidSVGFile(t, filepath.Join(out1, name))
	}

	outText := stdout1.String()
	for _, want := range []string{"moves:", "24", "seed:", "42", "annotations:", "random", "git-knight-light.svg", "git-knight-dark.svg", "git-knight-static.svg"} {
		if !strings.Contains(outText, want) {
			t.Errorf("stdout summary missing %q:\n%s", want, outText)
		}
	}

	// Determinism: running twice with --seed 42 produces byte-for-byte identical outputs.
	out2 := filepath.Join(t.TempDir(), "out2")
	var stdout2, stderr2 bytes.Buffer
	err = run(
		context.Background(),
		[]string{"--fixture", fixtureCalendarPath, "--seed", "42", "--moves", "24", "--output", out2},
		noEnv,
		fixedNow,
		&stdout2,
		&stderr2,
	)
	if err != nil {
		t.Fatalf("second run failed: %v", err)
	}
	for _, name := range expectedSVGFiles {
		data2 := assertValidSVGFile(t, filepath.Join(out2, name))
		if !bytes.Equal(files1[name], data2) {
			t.Errorf("%s differed between two runs with identical seed 42", name)
		}
	}

	// Variation: running with --seed 99 produces different animated SVG output.
	out3 := filepath.Join(t.TempDir(), "out3")
	var stdout3, stderr3 bytes.Buffer
	err = run(
		context.Background(),
		[]string{"--fixture", fixtureCalendarPath, "--seed", "99", "--moves", "24", "--output", out3},
		noEnv,
		fixedNow,
		&stdout3,
		&stderr3,
	)
	if err != nil {
		t.Fatalf("seed 99 run failed: %v", err)
	}
	light99 := assertValidSVGFile(t, filepath.Join(out3, "git-knight-light.svg"))
	dark99 := assertValidSVGFile(t, filepath.Join(out3, "git-knight-dark.svg"))
	_ = assertValidSVGFile(t, filepath.Join(out3, "git-knight-static.svg"))

	if bytes.Equal(files1["git-knight-light.svg"], light99) {
		t.Errorf("expected git-knight-light.svg to differ between seed 42 and seed 99")
	}
	if bytes.Equal(files1["git-knight-dark.svg"], dark99) {
		t.Errorf("expected git-knight-dark.svg to differ between seed 42 and seed 99")
	}
}

func TestOfflineFixtureModesAndOptions(t *testing.T) {
	t.Run("heuristic mode", func(t *testing.T) {
		outDir := t.TempDir()
		var stdout, stderr bytes.Buffer
		err := run(
			context.Background(),
			[]string{"--fixture", fixtureCalendarPath, "--seed", "42", "--annotation-mode", "heuristic", "--output", outDir},
			noEnv,
			fixedNow,
			&stdout,
			&stderr,
		)
		if err != nil {
			t.Fatalf("run failed: %v", err)
		}
		for _, name := range expectedSVGFiles {
			data := assertValidSVGFile(t, filepath.Join(outDir, name))
			if !strings.Contains(string(data), "heuristic") {
				t.Errorf("%s expected heuristic indicator in SVG", name)
			}
		}
	})

	t.Run("contributions mode", func(t *testing.T) {
		outDir := t.TempDir()
		var stdout, stderr bytes.Buffer
		err := run(
			context.Background(),
			[]string{"--fixture", fixtureCalendarPath, "--seed", "42", "--annotation-mode", "contributions", "--contribution-thresholds", "brilliant=8,great=3,best=1", "--weights", "blunder=100", "--output", outDir},
			noEnv,
			fixedNow,
			&stdout,
			&stderr,
		)
		if err != nil {
			t.Fatalf("run failed: %v", err)
		}
		for _, name := range expectedSVGFiles {
			data := assertValidSVGFile(t, filepath.Join(outDir, name))
			if !strings.Contains(string(data), "contributions") {
				t.Errorf("%s expected contributions indicator in SVG", name)
			}
		}
	})

	t.Run("loop mode", func(t *testing.T) {
		outDir := t.TempDir()
		var stdout, stderr bytes.Buffer
		err := run(
			context.Background(),
			[]string{"--fixture", fixtureCalendarPath, "--seed", "42", "--loop", "--output", outDir},
			noEnv,
			fixedNow,
			&stdout,
			&stderr,
		)
		if err != nil {
			t.Fatalf("run failed: %v", err)
		}
		light := string(assertValidSVGFile(t, filepath.Join(outDir, "git-knight-light.svg")))
		dark := string(assertValidSVGFile(t, filepath.Join(outDir, "git-knight-dark.svg")))
		static := string(assertValidSVGFile(t, filepath.Join(outDir, "git-knight-static.svg")))

		if !strings.Contains(light, "gk-loop-fade") || !strings.Contains(light, "infinite") {
			t.Errorf("light SVG in loop mode missing loop animation keyframes")
		}
		if !strings.Contains(dark, "gk-loop-fade") || !strings.Contains(dark, "infinite") {
			t.Errorf("dark SVG in loop mode missing loop animation keyframes")
		}
		if strings.Contains(static, "gk-loop-fade") || strings.Contains(static, "@keyframes") {
			t.Errorf("static SVG should remain non-animated even when --loop is set")
		}
	})

	t.Run("custom weights", func(t *testing.T) {
		outDir := t.TempDir()
		var stdout, stderr bytes.Buffer
		err := run(
			context.Background(),
			[]string{"--fixture", fixtureCalendarPath, "--seed", "42", "--weights", "brilliant=100", "--output", outDir},
			noEnv,
			fixedNow,
			&stdout,
			&stderr,
		)
		if err != nil {
			t.Fatalf("run failed: %v", err)
		}
		light := string(assertValidSVGFile(t, filepath.Join(outDir, "git-knight-light.svg")))
		if !strings.Contains(light, "Brilliant") {
			t.Errorf("expected Brilliant annotation badges with --weights brilliant=100")
		}
		for _, forbidden := range []string{"Great", "Inaccuracy", "Mistake", "Blunder"} {
			if strings.Contains(light, forbidden) {
				t.Errorf("did not expect %q badge when weight brilliant=100", forbidden)
			}
		}
	})

	t.Run("zero moves", func(t *testing.T) {
		outDir := t.TempDir()
		var stdout, stderr bytes.Buffer
		err := run(
			context.Background(),
			[]string{"--fixture", fixtureCalendarPath, "--seed", "42", "--moves", "0", "--output", outDir},
			noEnv,
			fixedNow,
			&stdout,
			&stderr,
		)
		if err != nil {
			t.Fatalf("run failed: %v", err)
		}
		for _, name := range expectedSVGFiles {
			data := string(assertValidSVGFile(t, filepath.Join(outDir, name)))
			if !strings.Contains(data, "static") {
				t.Errorf("%s expected static tour caption for 0 moves", name)
			}
			if strings.Contains(data, "@keyframes") {
				t.Errorf("%s should not contain animation keyframes for 0 moves", name)
			}
		}
	})

	t.Run("fixture with user sets username and default seed", func(t *testing.T) {
		outDir := t.TempDir()
		var stdout, stderr bytes.Buffer
		err := run(
			context.Background(),
			[]string{"--fixture", fixtureCalendarPath, "--user", "K11Arnav", "--output", outDir},
			noEnv,
			fixedNow,
			&stdout,
			&stderr,
		)
		if err != nil {
			t.Fatalf("run failed: %v", err)
		}
		wantSeed := knight.DefaultSeed("K11Arnav", fixedNow().UTC())
		if !strings.Contains(stdout.String(), "K11Arnav") {
			t.Errorf("stdout missing username K11Arnav:\n%s", stdout.String())
		}
		if !strings.Contains(stdout.String(), strconv.FormatInt(wantSeed, 10)) {
			t.Errorf("stdout missing expected default seed %d:\n%s", wantSeed, stdout.String())
		}
		if !strings.Contains(stdout.String(), "fixture") {
			t.Errorf("stdout missing fixture source:\n%s", stdout.String())
		}
		for _, name := range expectedSVGFiles {
			data := string(assertValidSVGFile(t, filepath.Join(outDir, name)))
			if !strings.Contains(data, "K11Arnav") {
				t.Errorf("%s expected username K11Arnav in accessible SVG text", name)
			}
		}
	})
}

func TestValidationErrorsProduceNoOutput(t *testing.T) {
	tests := []struct {
		name string
		args []string
		env  func(string) string
	}{
		{
			name: "neither user nor fixture",
			args: []string{},
		},
		{
			name: "extra positional args",
			args: []string{"--fixture", fixtureCalendarPath, "extra-arg"},
		},
		{
			name: "negative moves",
			args: []string{"--fixture", fixtureCalendarPath, "--moves", "-1"},
		},
		{
			name: "excessive moves",
			args: []string{"--fixture", fixtureCalendarPath, "--moves", "999"},
		},
		{
			name: "empty output",
			args: []string{"--fixture", fixtureCalendarPath, "--output", ""},
		},
		{
			name: "invalid seed",
			args: []string{"--fixture", fixtureCalendarPath, "--seed", "abc"},
		},
		{
			name: "invalid annotation mode",
			args: []string{"--fixture", fixtureCalendarPath, "--annotation-mode", "bogus"},
		},
		{
			name: "invalid weights",
			args: []string{"--fixture", fixtureCalendarPath, "--weights", "bogus=10"},
		},
		{
			name: "invalid contribution thresholds",
			args: []string{"--fixture", fixtureCalendarPath, "--annotation-mode", "contributions", "--contribution-thresholds", "brilliant=1,great=5,best=1"},
		},
		{
			name: "missing GITHUB_TOKEN without fixture",
			args: []string{"--user", "K11Arnav"},
			env:  noEnv,
		},
		{
			name: "invalid username",
			args: []string{"--user", "-bad-"},
			env:  func(string) string { return "ghp_dummy_token_value" },
		},
		{
			name: "invalid username with fixture",
			args: []string{"--fixture", fixtureCalendarPath, "--user", "-bad-"},
		},
		{
			name: "missing fixture file",
			args: []string{"--fixture", "testdata/does-not-exist.json"},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			outDir := filepath.Join(t.TempDir(), "dist")
			args := append([]string(nil), tc.args...)
			hasOutputFlag := false
			for _, a := range args {
				if a == "--output" || strings.HasPrefix(a, "--output=") {
					hasOutputFlag = true
					break
				}
			}
			if !hasOutputFlag {
				args = append(args, "--output", outDir)
			}

			envFn := tc.env
			if envFn == nil {
				envFn = noEnv
			}

			var stdout, stderr bytes.Buffer
			err := run(context.Background(), args, envFn, fixedNow, &stdout, &stderr)
			if err == nil {
				t.Fatalf("expected error for %s, got nil", tc.name)
			}
			if strings.Contains(err.Error(), "ghp_dummy_token_value") ||
				strings.Contains(stdout.String(), "ghp_dummy_token_value") ||
				strings.Contains(stderr.String(), "ghp_dummy_token_value") {
				t.Fatalf("token leaked in output or error")
			}
			if _, statErr := os.Stat(outDir); !os.IsNotExist(statErr) {
				entries, readErr := os.ReadDir(outDir)
				if readErr == nil && len(entries) > 0 {
					t.Fatalf("expected no partial output files in %s, found %d", outDir, len(entries))
				}
			}
		})
	}
}

func TestLivePublicCalendar(t *testing.T) {
	if os.Getenv("GITHUB_TOKEN") == "" {
		t.Skip("GITHUB_TOKEN not set; skipping live GitHub GraphQL integration test")
	}

	outDir := filepath.Join(t.TempDir(), "live")
	var stdout, stderr bytes.Buffer
	err := run(
		context.Background(),
		[]string{"--user", "K11Arnav", "--moves", "24", "--output", outDir},
		os.Getenv,
		time.Now,
		&stdout,
		&stderr,
	)
	if err != nil {
		t.Fatalf("live run failed: %v (stderr: %s)", err, stderr.String())
	}
	for _, name := range expectedSVGFiles {
		assertValidSVGFile(t, filepath.Join(outDir, name))
	}
}

func TestTourPlayback(t *testing.T) {
	for _, tc := range []struct {
		name        string
		flags       []string
		count       int
		randomStart bool
	}{
		{"default", nil, 12, true},
		{"fixed seed", []string{"--seed", "0"}, 12, false},
		{"once", []string{"--loop=false"}, 1, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			out := t.TempDir()
			args := append([]string{"--fixture", fixtureCalendarPath, "--output", out}, tc.flags...)
			if err := run(context.Background(), args, noEnv, fixedNow, io.Discard, io.Discard); err != nil {
				t.Fatal(err)
			}
			for _, name := range expectedSVGFiles {
				s := string(assertValidSVGFile(t, filepath.Join(out, name)))
				if name == "git-knight-static.svg" {
					if strings.Contains(s, "@keyframes") || strings.Count(s, "class=\"gk-tour ") != 1 {
						t.Fatal("expected one still tour")
					}
					continue
				}
				if strings.Count(s, "@keyframes gk-move-") != tc.count || strings.Count(s, "class=\"gk-tour ") != tc.count || strings.Count(s, "class=\"gk-badge gk-b-") != 24*tc.count {
					t.Fatalf("%s missing routes or landing badges", name)
				}
				if strings.Contains(s, "random(--gk-start") != tc.randomStart || strings.Contains(s, "infinite") != (tc.count > 1) {
					t.Fatalf("%s incorrect playback settings", name)
				}
				if tc.count > 1 && !strings.Contains(s, "gk-loop-fade 321.00s linear 294.25s infinite") {
					t.Fatalf("%s missing final time slot", name)
				}
			}
		})
	}
}
