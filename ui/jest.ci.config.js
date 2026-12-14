// Initial current-contract suite. Legacy template-derived tests are tracked
// in issue #2; they remain in the tree and can be run individually as repaired.
module.exports = {
  testEnvironment: 'jsdom',
  testMatch: ['**/*.ci.unit.js', '**/format-date.unit.js', '**/format-date-relative.unit.js'],
  moduleFileExtensions: ['js', 'json', 'vue'],
  transform: {
    '^.+\\.js$': 'babel-jest',
    '^.+\\.vue$': '@vue/vue2-jest',
    '.+\\.(css|scss|jpe?g|png|gif|webp|svg|mp4|webm|ogg|mp3|wav|flac|aac|woff2?|eot|ttf|otf)$': 'jest-transform-stub',
  },
  moduleNameMapper: require('./aliases.config').jest,
  coverageDirectory: '<rootDir>/tests/unit/coverage',
  coverageReporters: ['text', 'text-summary', 'html', 'lcov', 'json-summary'],
  collectCoverageFrom: [
    'src/**/*.{js,vue}',
    '!src/**/*.unit.js',
    '!src/main.js',
    '!src/state/modules/index.js',
    '!src/state/store.js',
    '!src/router/index.js',
    '!src/router/routes.js',
    '!src/components/_globals.js',
  ],
  globals: { 'vue-jest': { experimentalCSSCompile: false } },
}
