# Maintaining ReviewGraph

Run `go test ./...`, `go vet ./...`, and `go build .` before publishing. The public repository is [noknov/review-graph](https://github.com/noknov/review-graph).

## Demo

The demo generator creates two commits in a temporary Git repository and builds the review in memory. After changing the viewer, regenerate the standalone HTML from the repository root:

```sh
go run . render --demo --out examples/demo/demo.html
```

The optional browser check requires Node.js 22 or later, Playwright, and Chromium. It checks the running Go server and the offline viewer.

```sh
go build .
npm install --no-save --no-package-lock playwright
npx playwright install chromium
node tests/browser_demo.mjs
```

Set `CHROMIUM` to use an existing Chromium binary.

Only the synthetic demo data is intended for publication. Keep real review snapshots, local state, exported questions, and session URLs out of the repository.
