// Fail closed if coverage instrumentation drops any production script or
// attributes generated template code to the original SFC.
const fs = require('fs')
const path = require('path')
const { parseComponent } = require('vue-template-compiler')

const root = path.resolve(__dirname, '../..')
const report = JSON.parse(fs.readFileSync(path.join(__dirname, 'coverage/coverage-final.json'), 'utf8'))
const files = new Map(Object.entries(report).map(([file, data]) => [path.resolve(file), data]))
const errors = []
let jsCount = 0
let vueCount = 0
let templateOnly = 0

function walk(dir) {
  for (const entry of fs.readdirSync(dir, { withFileTypes: true })) {
    const file = path.join(dir, entry.name)
    if (entry.isDirectory()) {
      walk(file)
      continue
    }
    if (!/\.(js|vue)$/.test(file) || /\.unit\.js$/.test(file)) continue
    const name = path.relative(root, file)
    let scriptBounds = null
    if (file.endsWith('.vue')) {
      const source = fs.readFileSync(file, 'utf8')
      const { script } = parseComponent(source, { pad: 'line' })
      if (!script || !script.content.trim()) {
        templateOnly++
        if (files.has(file) && Object.keys(files.get(file).statementMap).length) {
          errors.push(name + ': template-only component unexpectedly has script coverage')
        }
        continue
      }
      if (script.src || (script.lang && script.lang !== 'js')) {
        errors.push(name + ': update the SFC coverage transformer for external/non-JavaScript script')
        continue
      }
      scriptBounds = [
        source.slice(0, script.start).split(/\r?\n/).length,
        source.slice(0, script.end).split(/\r?\n/).length,
      ]
      vueCount++
    } else {
      jsCount++
    }
    const data = files.get(file)
    if (!data || !Object.keys(data.statementMap).length) {
      errors.push(name + ': missing executable statement coverage')
      continue
    }
    if (scriptBounds) {
      const [start, end] = scriptBounds
      const locations = [
        ...Object.values(data.statementMap),
        ...Object.values(data.fnMap).map(fn => fn.loc),
        ...Object.values(data.branchMap).flatMap(branch => branch.locations),
      ]
      if (locations.some(loc => !loc || loc.start.line < start || loc.end.line > end)) {
        errors.push(name + ': coverage mapped outside its original script block')
      }
    }
  }
}

walk(path.join(root, 'src'))
if (errors.length) {
  console.error(errors.join('\n'))
  process.exit(1)
}
console.log(`Coverage integrity verified: ${jsCount} JavaScript files, ${vueCount} Vue scripts; ${templateOnly} template-only component(s) excluded from script coverage.`)
