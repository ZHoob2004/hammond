// Unit and component tests. Instrument original Vue scripts, not compiled render functions.
module.exports = {
  testEnvironment: 'jsdom',
  testMatch: ['**/*.unit.js'],
  moduleFileExtensions: ['js', 'json', 'vue'],
  transform: {
    '^.+\\.js$': 'babel-jest',
    '^.+\\.vue$': '<rootDir>/tests/unit/vue-transformer.js',
    '.+\\.(css|scss|jpe?g|png|gif|webp|svg|mp4|webm|ogg|mp3|wav|flac|aac|woff2?|eot|ttf|otf)$': 'jest-transform-stub',
  },
  moduleNameMapper: require('./aliases.config').jest,
  coverageProvider: 'babel',
  coverageDirectory: '<rootDir>/tests/unit/coverage',
  coverageReporters: ['text', 'text-summary', 'html', 'lcov', 'json', 'json-summary'],
  collectCoverageFrom: ['src/**/*.{js,vue}', '!src/**/*.unit.js'],
  // Floors rounded down from the verified original-script baseline.
  coverageThreshold: { global: { statements: 22.9, branches: 23.4, functions: 20.1, lines: 22.5 } },
  globals: { 'vue-jest': { experimentalCSSCompile: false } },
}
