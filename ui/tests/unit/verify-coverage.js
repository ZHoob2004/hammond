// Fail closed if coverage instrumentation drops any production script or
// attributes generated template code to the original SFC.
const fs = require('fs')
const path = require('path')
const { parseComponent } = require('vue-template-compiler')
const { parseSync } = require('@babel/core')

const root = path.resolve(__dirname, '../..')
const report = JSON.parse(fs.readFileSync(path.join(__dirname, 'coverage/coverage-final.json'), 'utf8'))
const files = new Map(Object.entries(report).map(([file, data]) => [path.resolve(file), data]))
const errors = []
let jsCount = 0
let vueCount = 0
let templateOnly = 0
let declarativeOnly = 0

// Istanbul emits no executable counters for imports and static export
// objects. Confirm that a zero-counter script is genuinely declarative;
// do not exempt a component merely because coverage was lost.
function staticValue(node) {
  if (!node) return false
  switch (node.type) {
    case 'StringLiteral':
    case 'NumericLiteral':
    case 'BooleanLiteral':
    case 'NullLiteral':
    case 'Identifier':
      return true
    case 'MemberExpression':
      return !node.computed && staticValue(node.object) && node.property.type === 'Identifier'
    case 'ArrayExpression':
      return node.elements.every(staticValue)
    case 'ObjectExpression':
      return node.properties.every(prop =>
        prop.type === 'ObjectProperty' && !prop.computed && staticValue(prop.value)
      )
    case 'TemplateLiteral':
      return node.expressions.length === 0
    default:
      return false
  }
}

function isDeclarative(source, filename) {
  const ast = parseSync(source, {
    filename, babelrc: false, configFile: false, sourceType: 'module',
    parserOpts: { plugins: ['jsx'] },
  })
  return ast.program.body.every(node =>
    node.type === 'ImportDeclaration' ||
    (node.type === 'ExportDefaultDeclaration' && staticValue(node.declaration))
  )
}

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
    let scriptSource = null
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
      scriptSource = script.content
      scriptBounds = [
        source.slice(0, script.start).split(/\r?\n/).length,
        source.slice(0, script.end).split(/\r?\n/).length,
      ]
      vueCount++
    } else {
      jsCount++
    }
    const data = files.get(file)
    if (!data) {
      errors.push(name + ': missing coverage record')
      continue
    }
    const counters = Object.keys(data.statementMap).length +
      Object.keys(data.fnMap).length + Object.keys(data.branchMap).length
    if (!counters) {
      if (isDeclarative(scriptSource ?? fs.readFileSync(file, 'utf8'), file)) {
        declarativeOnly++
        continue
      }
      errors.push(name + ': non-declarative source has no executable coverage counters')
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
console.log(`Coverage integrity verified: ${jsCount} JavaScript files, ${vueCount} Vue scripts; ${templateOnly} template-only component(s) excluded, ${declarativeOnly} static configuration script(s) with zero executable counters.`)
