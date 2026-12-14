# CI and development

## Toolchains

Go 1.27.5 with CGO enabled, Node.js 22 LTS, Vue CLI 5 / Webpack 5, Vue 2.7.16, Jest 27, Babel Loader 8.4+ (OpenSSL 3 compatibility) and Alpine 3.23. Use a C compiler for SQLite. The SQLite CGO driver is pinned to v1.14.49 (including the upstream musl large-file API fix), matching the driver version in the upstream GORM SQLite lockfile. Both native Ubuntu tests and the production Alpine image must pass. The Vue 3 migration and backend dependency/security audit are deliberately separate changes.

Dependency lockfiles have been regenerated and committed. Update locks intentionally with go mod tidy and npm install --package-lock-only; normal CI uses npm ci and Go -mod=readonly.

## Local tests

From the repository root:

    cd server
    go test -mod=readonly -covermode=atomic -coverpkg=./... -coverprofile=coverage.out ./...

CI excludes the fixture generator/helper packages from its coverage denominator.
    go tool cover -html=coverage.out -o coverage.html

    cd ../ui
    npm ci
    npm run test:ci
    npm run build

The unified Jest configuration runs all *.unit.js files (including the restored component and current-contract state tests). Coverage measures application sources, not merely the test files. The legacy mock API and obsolete Cypress harness are superseded by the real-server browser suite.

## Synthetic database

The integration suite constructs temporary SQLite databases using the real application migrations. To create a reusable example database (never point this command at an existing database):

    cd server
    go run ./cmd/fixture -config /tmp/hammond-example

Use admin@example.test or driver@example.test, with password fixture-only-password. All sample records are fictional and include shared vehicles, mile/km odometers, same-day fillups, a partial and missed fillup, an imported entry, an expense, a synthetic maintenance attachment, and processed/unprocessed quick entries. Fuel economy tests generate additional unit-combination fixtures including imperial gallons. No uploaded/production DB or actual identifiers are included. Attachment files are generated in <config>/assets by default; set -assets to the desired data directory. Stored attachment paths are absolute, so run the test server with access to that directory.

The container smoke test initializes a clean app, logs in, creates a vehicle, creates two timed fillups and an expense, and checks the real API and report.

## Image publishing

PRs and branch pushes build and test; only successful master builds and published releases publish multiarch (amd64/arm64) images to ghcr.io/zhoob2004/hammond. No Docker Hub credentials are needed. Tags: edge for master, sha-<full commit> for immutable version identification, the Git release tag, and latest for non-prerelease releases.

GitHub Actions uploads Go and Jest coverage reports. CI also runs Chromium through Playwright against the same production container after the HTTP smoke test creates its synthetic records. Failed browser cases upload traces, screenshots and console output. For local browser testing, use an empty disposable container, run scripts/smoke.py against it once, install scripts/requirements-e2e.txt, run python -m playwright install chromium, then python scripts/browser_test.py http://127.0.0.1:3000. Do not run the smoke or browser suite against a production database. Responsive chart bounds remain tracked in #4.
