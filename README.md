# git-knight ♞

Turn your GitHub contribution calendar into an animated knight’s tour for your profile README.

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="./dist/git-knight-dark.svg">
  <img alt="A chess knight jumping across K11Arnav’s contribution calendar, leaving a trail of outlined days" src="./dist/git-knight-light.svg">
</picture>

[Add it to your profile](#add-it-to-your-profile) · [Agent prompt](#paste-this-in-your-agent-ide) · [Try it locally](#try-it-locally) · [View the static example](./dist/git-knight-static.svg)

The knight jumps in both directions across your calendar. After 24 legal moves, the trail fades and a different tour begins. The animation loops indefinitely. Each landing gets a chess symbol. A red `??` on a busy Tuesday says nothing about the code you shipped that day.

The board is a separate SVG image. GitHub’s own contribution chart stays where it is. You don’t need a chess account, a server, or a local Go installation to use it on your profile.

## Paste this in your agent IDE

Copy this prompt into your coding agent to set up git-knight for your own profile.

```text
Add git-knight to my GitHub profile using https://github.com/K11Arnav/git-knight.
Read the setup guide and identify my GitHub username. Ask if it’s unclear.

Use my existing git-knight fork or help me create one. Check that its output
branch is unused or already belongs to git-knight. Enable the daily workflow
and run Generate SVG assets with looping on and 24 moves. Use the built-in
Actions token. Never put credentials in a file or paste them into chat.

Verify the light and dark SVG URLs work publicly and show my calendar.
In my username/username README, add or update one theme-aware <picture>
using my fork’s output URLs and descriptive alt text. Preserve the rest of
my README. Show me the diff and ask before publishing the profile change.
```

## Add it to your profile

The easiest setup uses two public repositories. Your fork of `git-knight` generates the images each day. Your profile repository displays them with one HTML snippet.

### 1. Generate your first tour

1. [Fork git-knight](https://github.com/K11Arnav/git-knight/fork) to your personal account. Keep the name `git-knight` and copy just the default branch.
2. In **your fork**, open **Actions** and enable workflows if prompted. Select **Generate SVG assets**. If you see **Enable workflow**, click it to enable the [daily schedule](https://docs.github.com/en/actions/how-tos/manage-workflow-runs/disable-and-enable-workflows).
3. Click **Run workflow**, select `main`, leave the username blank to use your account, and click **Run workflow** again.
4. When the run succeeds, open **Code**, switch to the new `output` branch, and open `git-knight-light.svg`. You should see your own calendar.

The [workflow](.github/workflows/generate.yml) is scheduled for **03:17 UTC daily**. It checks all three images before publishing. If generation fails, the previous images stay available.

> **Keep `output` dedicated to git-knight.** Each publish replaces the contents of that branch with the three SVGs. If another workflow already uses `output`, run git-knight in a separate fork.

### 2. Paste this into your README

Open `README.md` in your public **`YOUR_USERNAME/YOUR_USERNAME`** repository. If you don’t have one yet, follow [GitHub’s profile README guide](https://docs.github.com/en/account-and-profile/how-tos/profile-customization/managing-your-profile-readme).

Replace **both** occurrences of `YOUR_USERNAME` with your GitHub login. If you renamed the fork, change the repository name between your login and `/output/` in both URLs.

```html
<picture>
  <source media="(prefers-color-scheme: dark)"
          srcset="https://raw.githubusercontent.com/YOUR_USERNAME/git-knight/output/git-knight-dark.svg">
  <img alt="A knight’s tour across my GitHub contribution calendar"
       src="https://raw.githubusercontent.com/YOUR_USERNAME/git-knight/output/git-knight-light.svg">
</picture>
```

Preview the README and commit the change. The image switches between light and dark themes and respects reduced-motion preferences. The URLs stay the same when the tour changes.

For a still image, use this single Markdown line instead.

```md
![Final position of a knight’s tour across my GitHub contribution calendar](https://raw.githubusercontent.com/YOUR_USERNAME/git-knight/output/git-knight-static.svg)
```

<details>
<summary>Prefer to run everything in your profile repository?</summary>

First make sure the `output` branch is unused. The workflow also needs `bin/git-knight` and `out/` for temporary build files. Keep those paths out of version control.

1. Copy `go.mod`, [cmd/](cmd/), [internal/](internal/), [testdata/](testdata/) and [LICENSE](LICENSE) into `tools/git-knight/` in your profile repository. Keep the module name in `go.mod` unchanged.
2. Copy [generate.yml](.github/workflows/generate.yml) to `.github/workflows/generate.yml` in the profile repository. Replace the **Build binary** step with the following step, keeping it aligned with the other steps.

   ```yaml
   - name: Build binary
     run: go build -C tools/git-knight -o "$GITHUB_WORKSPACE/bin/git-knight" ./cmd/git-knight
   ```

3. Commit those files to your default branch and run **Generate SVG assets** there.
4. In the embed above, change `YOUR_USERNAME/git-knight/output/` to `YOUR_USERNAME/YOUR_USERNAME/output/`, then replace every `YOUR_USERNAME` with your login.

</details>

## How the knight moves

Each column is a week, with Sunday at the top. Green squares show contribution activity. Even a day with zero contributions is a legal landing square. Empty spaces outside the calendar’s date range are off limits.

Each jump moves two squares horizontally and one vertically, or vice versa. It favors unvisited days with contributions, looks ahead for possible jumps, and can revisit a day to keep moving.

The daily workflow generates **12 randomized routes** for a full calendar at the default length. Each starts in a different part of the year. Browsers with CSS `random()` support can pick a different opening route on each load. Other browsers start with the first route. An explicit `--seed` fixes the starting route too.

The SVG plays one tour about every 27 seconds. It repeats the sequence after roughly five minutes because the routes are built into the image. The next daily run creates a new set. Very short calendars and longer tours can have fewer routes to keep the file small.

The generator picks the route first, then adds the badges. Changing the badge settings leaves the jumps alone.

| Badge | Meaning | Default chance |
| :---: | --- | ---: |
| `!!` | Brilliant | 5% |
| `!` | Great | 15% |
| `✓` | Best | 35% |
| `?!` | Inaccuracy | 20% |
| `?` | Mistake | 15% |
| `??` | Blunder | 10% |

**Random** mode draws from the table. **Heuristic** mode compares each jump with the other legal moves. For example, a jump to a busy, unvisited day with several ways out can earn `!!`. **Contributions** mode badges a landing by that day's contribution count — by default `!!` for 10 or more, `!` for 5 or more, and `✓` for any contribution. A zero-contribution day (or one below your `best` cutoff) falls back to the random draw, so `--weights` still controls those badges. All modes are simulations. You can read the [route planner](internal/knight/planner.go) and [badge rules](internal/annotations/annotations.go) in Go.

## Customize the daily tour

The **Run workflow** form lets you try a different username, move count, annotation mode, or loop setting for **one run**. The next scheduled run uses the defaults again.

- **Calendar owner** — Set the repository variable `GIT_KNIGHT_USER` under **Settings → Secrets and variables → Actions → Variables**. The image URLs still point to the repository that runs the workflow.
- **Length, badges and looping** — Edit the fallback values in [generate.yml](.github/workflows/generate.yml) on your default branch. For example, change `loop="${INPUT_LOOP:-true}"` to `loop="${INPUT_LOOP:-false}"` to play just one tour on scheduled runs.
- **Authentication** — Start with the built-in Actions token. The workflow requests `contents: write` to publish to its own repository. If GitHub denies the calendar query, you can supply a read-only, public-only token as the Actions secret `GIT_KNIGHT_TOKEN`. Keep private repository access disabled. The images are public.

### Badge days by contribution count

Set the annotation mode to `contributions` and each landing is badged by **how much you shipped that day**, instead of at random:

| Daily contributions | Badge | Default cutoff |
| ---: | :---: | ---: |
| 10 or more | `!!` Brilliant | `brilliant=10` |
| 5–9 | `!` Great | `great=5` |
| 1–4 | `✓` Best | `best=1` |
| 0 (or below your `best` cutoff) | random | controlled by `--weights` |

**This is fully configurable per user** — every calendar has a different shape, so tune the cutoffs to yours:

- **Low-activity calendar** (most busy days are 1–3 contributions): lower the cutoffs, e.g. `--contribution-thresholds brilliant=3,great=2,best=1`, or `!!` will almost never appear.
- **High-volume calendar** (many 10+ days): raise them, e.g. `brilliant=25,great=12,best=3`, so `!!` stays rare and meaningful.
- **Quiet days are your choice:** a landing below the `best` cutoff is drawn with `--weights`, exactly like random mode. Want every quiet day to be a `??`? Pass `--weights blunder=100`. Want no negative badges on quiet days? Pass `--weights brilliant=5,great=15,best=80`. Unlisted badges get zero weight.
- Cutoffs must satisfy `brilliant > great > best` (all positive); you may specify just one or two and the rest keep their defaults.

```sh
# Busy days earn !!, ! or ✓; quiet days are always ?? for this user.
go run ./cmd/git-knight --user YOUR_USERNAME \
  --annotation-mode contributions \
  --contribution-thresholds brilliant=8,great=3,best=1 \
  --weights blunder=100 --output dist
```

For the automated daily tour, pick `contributions` (and optionally fill in `contribution_thresholds`) in **Run workflow** for a one-off run. To keep it for scheduled runs, edit the fallbacks in [generate.yml](.github/workflows/generate.yml): change `annotation_mode="${INPUT_ANNOTATION_MODE:-random}"` to `:-contributions`, set the threshold fallback the same way (`"${INPUT_CONTRIBUTION_THRESHOLDS:-brilliant=8,great=3,best=1}"`), and add a weights line such as `args+=(--weights "blunder=100")` next to the other `args+=` lines if you want non-default quiet-day badges.

## Try it locally

Clone the project with Git and install **Go 1.24 or newer**. The included [sample calendar](testdata/calendar.json) works offline without credentials.

```sh
git clone https://github.com/K11Arnav/git-knight.git
cd git-knight
```

From the repository root, generate a repeatable tour with a fixed seed.

```sh
go run ./cmd/git-knight --fixture testdata/calendar.json --seed 42 --output out
```

Open `out/git-knight-light.svg` or `out/git-knight-dark.svg` in a browser to watch the tour. `out/git-knight-static.svg` shows the first tour’s final position in the light theme. Each file is self-contained, with no JavaScript, external fonts, or remote images.

For live data, set `GITHUB_TOKEN` in your environment to a token with public-only access. Replace `YOUR_USERNAME` with the account to display.

```sh
go run ./cmd/git-knight --user YOUR_USERNAME --output out
```

The [GitHub client](internal/github/client.go) requests calendar totals, dates, counts and activity levels through GraphQL. A failed live request stops generation. The sample data is only used when you pass `--fixture`.

| Flag | What it controls |
| --- | --- |
| `--user` | GitHub login for live data. With a fixture, sets the name used in the image and for the daily seed. |
| `--fixture` | Read a local calendar JSON file instead of contacting GitHub. |
| `--output` | Directory for the three SVGs. Defaults to `dist`. |
| `--moves` | Up to 200 jumps. Defaults to 24. Use `0` for a stationary knight. |
| `--seed` | Integer for repeatable results with the same calendar and options. Defaults to a value derived from the username and UTC date. |
| `--annotation-mode` | `random` (default), `heuristic` or `contributions`. |
| `--weights` | Relative weights for random draws — all of random mode, and quiet days in contributions mode. Unlisted badges get zero weight. |
| `--contribution-thresholds` | Contributions mode only. Minimum daily counts for `!!`/`!`/`✓`, e.g. `brilliant=10,great=5,best=1` (the defaults). Days below `best` are drawn at random. |
| `--loop` | Loop through randomized tours by default. Use `--loop=false` to play once. |

For example, make a short looping tour with only `!!` and `??`, with Brilliant three times as likely as Blunder.

```sh
go run ./cmd/git-knight --fixture testdata/calendar.json --seed 42 \
  --moves 12 --loop --weights brilliant=3,blunder=1 --output out
```

Badge busy days by their contribution count instead. Quiet days still use the random weights:

```sh
go run ./cmd/git-knight --fixture testdata/calendar.json --seed 42 \
  --annotation-mode contributions --contribution-thresholds brilliant=8,great=3,best=1 \
  --weights brilliant=5,great=15,best=35,inaccuracy=20,mistake=15,blunder=10 --output out
```

See [Badge days by contribution count](#badge-days-by-contribution-count) for tuning the cutoffs to your own calendar and for keeping contributions mode on scheduled daily runs.

## Troubleshooting

| Symptom | What to check |
| --- | --- |
| No **Run workflow** button | Open **Generate SVG assets** in your own fork. Check that Actions is enabled and [the workflow is on the default branch](https://docs.github.com/en/actions/how-tos/manage-workflow-runs/manually-run-a-workflow). |
| Broken image | Open the raw image URL in a signed-out browser. Check that the fork is public, the first run succeeded, and the URL points to `output`. |
| The example still shows K11Arnav | The preview at the top of this project uses a saved snapshot in `dist/`. Your profile should reference your fork’s `output` branch. |
| The knight stopped moving | Allow a few seconds for the trail to fade. Check that looping is enabled, the URL uses the light or dark SVG, and your device allows motion. |
| Publishing fails with a permissions error | Check repository or organization rules for writes to `output`. The optional calendar token only affects fetching data. |

## Development

The generator uses only the Go standard library. To run the same checks as [CI](.github/workflows/ci.yml), start at the repository root.

```sh
gofmt -l .
go vet ./...
go test ./...
go test -race ./...
go build -o bin/git-knight ./cmd/git-knight
./bin/git-knight --fixture testdata/calendar.json --seed 42 --moves 24 --output dist-ci
```

Inspired by [Platane/snk](https://github.com/Platane/snk). Released under the [MIT License](LICENSE).
