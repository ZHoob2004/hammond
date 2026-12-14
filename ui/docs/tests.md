# Automated tests

The current test infrastructure is described in [CI and development](../../docs/ci.md).

## Frontend unit and component tests

From the ui directory:

    npm ci
    npm run test:unit
    npm run test:unit -- --watch
    npm run test:ci

Tests live beside their source files as *.unit.js. Import mount, shallowMount and createLocalVue from @vue/test-utils explicitly; tests/unit/helpers.js provides mountView and flush for current Vuex and Buefy component tests. Mock Axios at the module boundary with jest.mock('axios') rather than sending real HTTP requests in unit tests.

Jest writes HTML, LCOV, detailed JSON and summary reports to tests/unit/coverage. Coverage measures JavaScript statements and branches, including script blocks in Vue components and unimported application files. Generated template/render code is not counted. The CI command verifies source coverage integrity. Test actual application behavior rather than implementation details.

## Browser regression

The Python Playwright suite in ../../scripts/browser_test.py runs against the production container seeded by ../../scripts/smoke.py. It exercises authentication, protected routes, settings reload, vehicle history, mileage reports and mobile navigation without intercepting API requests. Follow the root CI guide to run it against a disposable database.

The obsolete Cypress and mock API suites were removed. For interactive development, run the actual Go server against synthetic data and start npm run dev; set API_BASE_URL to override the default http://localhost:3000 backend.
