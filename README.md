# ReviewGraph

**Review Git diffs by requirement.**

A feature can span several files, and a single changed line can serve more than one feature. ReviewGraph gives you a local workbench for tracing each requirement through the diff, and reading the rationale alongside each block of code.

![One authorization block serves both Create order and Cancel order, with a different explanation for each requirement.](docs/review-flow.png)

## What you can do

- **Follow a requirement through the code.** Select a requirement, browse its file tree or open the execution graph, and jump from the graph to changed files and unchanged callers or dependencies.
- **Inspect the change in context.** Read the full committed diff, switch between the before and after source, and check Codex’s rationale against the annotated evidence. Solid and dashed edges distinguish observed and inferred relationships.
- **Understand a whole diff block.** Read how it changes behavior and why that matters for the selected requirement. A shared block appears in each requirement it supports, with the explanation for that requirement above the diff.

![The Create order requirement leads to the order controller. Observed calls reach the order service and the unchanged permissions check.](docs/execution-path.png)

For example, the order controller calls an unchanged permission check before it reaches the order service. You can open the permission check to verify its behavior while keeping your review focused on changed lines.

## 🚀 Try it locally

**Offline.** Download the [standalone HTML](examples/demo/demo.html) using GitHub’s **Download raw file** button, then open the downloaded file in your browser. This path only needs a browser.

**Local server.** With [Go 1.23+](https://go.dev/dl/) and [Git](https://git-scm.com/downloads) installed, run these commands on your machine. The demo uses fictional code and needs no Codex account or API key.

```sh
git clone https://github.com/noknov/review-graph.git
cd review-graph
go run . serve --demo --open
```

If the browser doesn’t open automatically, paste the full `http://127.0.0.1:…` URL printed by the command into your browser. Leave the terminal running during the review and press **Ctrl+C** to stop it.

**Try this in the demo**

1. Select **Create order** and expand **Explanation** on the shared authorization block.
2. Switch to **Cancel order**. The diff stays the same, and the explanation shifts to how cancellation uses the shared check.
3. Select the unchanged permissions file in the **Execution graph** below the diff. Its source opens above the graph.

## 🔍 Review your own branch

### Install the CLI and Codex skill

On macOS or Linux with Homebrew, install from the project's tap. Link the skill once so Codex follows the installed CLI version.

```sh
brew tap noknov/review-graph https://github.com/noknov/review-graph.git
brew install --HEAD noknov/review-graph/review-graph
mkdir -p ~/.agents/skills/reviewgraph
ln -sf "$(brew --prefix review-graph)/share/review-graph/SKILL.md" ~/.agents/skills/reviewgraph/SKILL.md
```

If Homebrew prompts you to trust the formula, run `brew trust --formula noknov/review-graph/review-graph` and retry the install.

Already installed with Go? Make sure `command -v review-graph` points to Homebrew’s binary. [Migration, project-local skills and Go installation](docs/usage.md#setup)

### Update

```sh
brew upgrade --fetch-HEAD review-graph
```

This tracks `main` and updates the CLI, viewer and linked skill together. Open a new Codex session to load the updated instructions.

Render an existing report again with `review-graph render --dir "$out"` to apply the new layout to its saved annotations.

### Start a review

Open a new local Codex session in the repository you want to review and use the installed skill.

> $reviewgraph Review this branch against its PR merge base. Focus on compatibility for existing callers.

The CLI captures Git revisions and block IDs, validates references, and renders the offline page. Your agent chooses the requirements, language, call paths and explanations. It can add titled paragraphs for project-specific concerns such as compatibility or migration. Open the generated HTML and choose a requirement to browse its changes.

![The CLI captures Git and generates the template, Codex fills the block annotations, and the CLI renders standalone HTML.](docs/review-workflow.png)

### Use the CLI directly

Use `prepare` to capture a diff and create its annotation template in a fresh directory. After editing the annotations, run `render --dir DIRECTORY` to produce a standalone HTML file. Other agents can read the matching instructions with `review-graph skill`. Use `serve` to open the same report on loopback. [CLI examples](docs/usage.md#cli) · [Annotation format](skills/reviewgraph/SKILL.md#annotation-contract)

## Review scope and local data

ReviewGraph compares two commits. Staged, unstaged, and untracked work is outside that comparison. Unassigned lines and non-text changes that need manual inspection remain visible in the review summary.

The report runs offline and is read-only. Keep the HTML and its input files private because they can contain source code. The optional preview server listens on loopback.

## Development

```sh
go test ./...
go build .
```

[Browser tests and demo regeneration](PUBLISH.md) · [MIT license](LICENSE)
