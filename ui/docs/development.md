# Setup and development

Use the Go and Node.js versions in [CI and development](../../docs/ci.md). Install dependencies with npm ci in the ui directory.

## Dev server

Start the Go backend (server directory) against a disposable synthetic database and asset directory. The frontend development server proxies /api to http://localhost:3000 by default.

    npm run dev

Override the backend when needed:

    API_BASE_URL=http://127.0.0.1:3001 npm run dev

The old mock API no longer exists. Use the synthetic fixture generator in the root CI guide for reproducible local development. Unit tests mock network calls; browser tests target the actual disposable application. See [tests](tests.md).

## Generators

    npm run new -- component
    npm run new -- view
    npm run new -- layout
    npm run new -- module
    npm run new -- util

Hygen creates adjacent unit test skeletons. Add behavior assertions for new components and modules. New browser tests belong in the root Python Playwright suite.

## Aliases and global components

The shared import aliases are defined in aliases.config.js. Components in src/components beginning with _base- are automatically registered by the application. Use explicit imports or stubs in unit tests.

For production builds and containers see the root [CI guide](../../docs/ci.md).
