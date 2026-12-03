# Using ReviewGraph

## Setup

For Homebrew on macOS or Linux, follow the [installation commands](../README.md#install-the-cli-and-codex-skill). Homebrew manages Go as a build dependency. The skill link points through Homebrew’s stable package prefix and follows subsequent upgrades. Linking replaces any existing `SKILL.md` at that location. Save your edits first if you customized that file.

When migrating from a Go installation, run `type -a review-graph` and put Homebrew’s bin directory first on your PATH if the old binary takes precedence. For a project-local Homebrew skill, use the same link command with `.agents/skills/reviewgraph` in the project root as the destination directory. Keep that machine-specific link local.

Alternatively, install with Go 1.23+ and Git. Add your Go binary directory to PATH before running the second command.

```sh
go install github.com/noknov/review-graph@main
review-graph skill --install
```

Put the Go binary directory on your `PATH`. It defaults to `$(go env GOPATH)/bin` when `GOBIN` is unset. Open a new local Codex session in the repository you want to review and invoke `$reviewgraph`. The installed skill tells Codex to fill the CLI’s template and generate the report using the same viewer each time.

For a project-scoped install, use `review-graph skill --install --skills-dir .agents/skills` from the project root. Installation replaces the bundled `reviewgraph/SKILL.md` at the chosen location. Keep project-specific guidance in your project instructions or review prompt. Other agents can read the same contract by running `review-graph skill`.

## Updating

For Homebrew, run `brew upgrade --fetch-HEAD review-graph`. For the Go installation, repeat `go install github.com/noknov/review-graph@main && review-graph skill --install`. For a project-scoped installation, append the original `--skills-dir .agents/skills` from the project root. Start a new agent session after updating. To select a specific revision, replace `@main` with its commit hash. Run `review-graph render --dir "$out"` on a prepared report directory to refresh its standalone HTML.

## CLI

Run these commands from the repository you’re reviewing. Replace `origin/main` with your PR’s target branch when needed.

```sh
base=$(git merge-base HEAD origin/main)
out=$(review-graph prepare --base "$base")
```

Fill the generated template with requirements, block explanations, and call paths. Blocks with an empty `requirements` array remain in the **Unassigned** view. The renderer checks block IDs, requirement IDs, and rationale fields against the snapshot. [Annotation format](../skills/reviewgraph/SKILL.md#annotation-contract)

```sh
review-graph render --dir "$out"
```

Open the resulting `$out/review.html` in a browser. Use `serve --snapshot "$out/snapshot.json" --annotations "$out/annotations.json"` to open a local session instead. `--open` opens that session in the system browser. The HTML may contain source code, so keep it private.

## Explore the demo

Under **Create order**, expand **Explanation** on the shared authorization block. Switch to **Cancel order** to see how the same code supports cancellation. Use **Execution graph** to follow the call into the unchanged permission check.
