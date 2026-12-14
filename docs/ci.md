# CI and development

## Toolchains

Go 1.27.5 with CGO enabled, Node.js 22 LTS, Vue CLI 5 / Webpack 5, Vue 2.7.16, Jest 27, Babel Loader 8.4+ (OpenSSL 3 compatibility), and Alpine 3.23. Use a C compiler for SQLite. The SQLite CGO driver is pinned to v1.14.49, including the upstream musl large-file API fix. Both native Ubuntu tests and the production Alpine image must pass. Dependency and Vue framework migrations remain separate changes.

Update dependency locks intentionally with go mod tidy and npm install --package-lock-only. CI uses npm ci and Go -mod=readonly.

## Local tests

From the repository root:

    cd server
    packages=$(go list -mod=readonly ./... | grep -vE '/(cmd/fixture|internal/testfixture)$' | paste -sd, -)
    go test -mod=readonly -covermode=atomic -coverpkg="$packages" -coverprofile=coverage.out ./...
    go tool cover -func=coverage.out
    go tool cover -html=coverage.out -o coverage.html

    cd ../ui
    npm ci
    npm run test:ci
    npm run build

CI excludes the fixture generator/helper packages from its coverage denominator and enforces a 50% backend statement-coverage floor (measured baseline: 50.1%).

The unified Jest configuration runs all *.unit.js files. Coverage includes every JavaScript file and original JavaScript script block in src, including unimported and bootstrap/router/store modules. Generated template/render code is not counted as script coverage; mounted components and browser tests cover template behavior. A transformer self-test checks executed/unexecuted branches at known SFC line numbers. The integrity audit rejects missing production scripts or mappings outside original script blocks and distinguishes declarative-only and template-only components from missing instrumentation. The corrected baseline is 22.98% statements (223/970), 23.42% branches (89/380), 20.12% functions (94/467), and 22.51% lines (213/946). Jest floors are 22.9%, 23.4%, 20.1%, and 22.5%. Raise them as coverage improves rather than lowering them to hide regressions. The legacy Cypress, Express mock API and unused Jest globals have been removed; development uses the local real backend.

## Synthetic database

Integration tests construct temporary SQLite databases using real application migrations. To generate a reusable example database (never point at an existing database):

    cd server
    go run ./cmd/fixture -config /tmp/hammond-example

Use admin@example.test or driver@example.test, password fixture-only-password. Fictional sample records include shared vehicles, mile/km odometers, same-day fillups, partial and missed fillups, an imported entry, an expense, a synthetic maintenance attachment, and processed/unprocessed quick entries. Additional fuel economy tests cover imperial gallons and mixed units. No actual uploaded data is included. Attachments are generated in <config>/assets by default; set -assets to override it. Attachment paths are absolute.

## Native container pipeline

Backend and frontend jobs run in parallel. After they succeed, two independent BuildKit jobs run on GitHub-hosted ubuntu-24.04 (AMD64) and ubuntu-24.04-arm (ARM64) runners. Host and loaded image architectures must match. There is no QEMU setup or cross-architecture compilation. Both images retain static Go/CGO SQLite and Alpine runtime compatibility.

Each native build exports an OCI archive including BuildKit minimum provenance, uses Skopeo to load the runnable image, verifies the loaded image config digest against the archive, and runs scripts/smoke.py against the actual native production image. AMD64 additionally runs the existing Chromium browser regressions. Successful jobs upload their validated archives with two-day retention. Independent hammond-native-amd64 and hammond-native-arm64 BuildKit cache scopes are imported and exported on every corresponding build. No publication rebuilds the image.

On branches and PRs (and manual dispatches), the manifest job copies those archives to a disposable local registry, verifies the source digests and constructs the same two-platform index that release publication uses. It has no GHCR write permissions. On master pushes and published releases, the publication job instead copies both archives to GHCR without changing their manifest digests, using unique per-commit per-architecture sha-<full commit>-amd64 and sha-<full commit>-arm64 tags. Those architecture tags remain available for diagnostics and rollback. It verifies the proposed manifest includes exactly the tested runnable image digests and provenance descriptors before updating release tags, then verifies every resulting manifest. No image is executed on the manifest runner, including ARM64.

Public tags remain edge on master, sha-<full commit> for commit-specific versions, the Git release tag, and latest for non-prerelease releases. Only successful master pushes and published releases write GHCR. If a registry upload fails, per-architecture staging tags may exist but combined release tags are not updated until both sources have been verified. The former QEMU workflow took 15m42s on run 49356072241, including 482.1s of emulated ARM64 compilation. Use the per-job and BuildKit log timings to compare subsequent cold and warm native builds.

## Browser and coverage artifacts

CI uploads Go and Jest coverage reports, and failed browser tests upload traces, screenshots and console logs. For local browser testing, use an empty disposable container, run scripts/smoke.py once, install scripts/requirements-e2e.txt, run python -m playwright install chromium, then python scripts/browser_test.py http://127.0.0.1:3000. Never run smoke/browser tests against production data. Responsive chart bounds remain tracked in #4.
