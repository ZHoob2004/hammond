const path = require('path')
const vm = require('vm')
const transformer = require('./vue-transformer')

const root = path.resolve(__dirname, '../..')
const filename = path.join(__dirname, 'coverage-probe.vue')
const source = [
  '<template><div>Probe</div></template>',
  '<script>',
  'export default {',
  '  methods: {',
  '    choose(flag) {',
  '      if (flag) {',
  "        return 'yes'",
  '      }',
  "      return 'no'",
  '    },',
  '  },',
  '}',
  '</script>',
].join('\n')

function run(instrument) {
  const config = { rootDir: root, cwd: root, globals: { 'vue-jest': { experimentalCSSCompile: false } } }
  const result = transformer.process(source, filename, {
    config, configString: JSON.stringify(config), instrument, rootDir: root,
    supportsStaticESM: false, supportsDynamicImport: false,
  })
  const sandbox = { exports: {}, require }
  sandbox.module = { exports: sandbox.exports }
  vm.runInNewContext(result.code, sandbox, { filename })
  expect(sandbox.exports.default.methods.choose(true)).toBe('yes')
  return sandbox
}

it('instruments original script lines, including an unexecuted branch, without counting generated template code', () => {
  const sandbox = run(true)
  const coverage = sandbox.__coverage__[filename]
  expect(coverage).toBeDefined()
  const lineHits = line => Object.entries(coverage.statementMap)
    .filter(([, loc]) => loc.start.line === line)
    .map(([id]) => coverage.s[id])
  expect(lineHits(7)).toContain(1)
  expect(lineHits(9)).toContain(0)
  expect(Object.values(coverage.b).some(hits => hits.includes(0) && hits.includes(1))).toBe(true)
  expect(Object.values(coverage.statementMap).every(loc =>
    loc.start.line >= 3 && loc.end.line <= 12
  )).toBe(true)
})

it('does not instrument when coverage is disabled', () => {
  expect(run(false).__coverage__).toBeUndefined()
})
