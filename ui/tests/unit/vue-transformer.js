// Vue 2 SFC coverage: instrument the line-padded original JavaScript
// before vue-jest appends compiled templates and style injection.
const fs = require('fs')
const path = require('path')
const { createHash } = require('crypto')
const vueJest = require('@vue/vue2-jest')
const babelJest = require('babel-jest').default

// Resolve the Istanbul plugin from the locked babel-jest installation.
// Its normal extension filter does not include .vue files.
const istanbul = require.resolve('babel-plugin-istanbul', {
  paths: [path.dirname(require.resolve('babel-jest'))],
})

module.exports = {
  // Jest must not instrument the generated SFC a second time.
  canInstrument: true,
  getCacheKey(source, filename, options) {
    return createHash('sha256')
      .update(vueJest.getCacheKey(source, filename, options))
      .update(fs.readFileSync(__filename))
      .digest('hex')
  },
  process(source, filename, options) {
    const originalConfig = options.config
    const vueConfig = originalConfig.globals['vue-jest'] || {}
    const scriptTransformer = {
      process(script, scriptFilename, scriptOptions) {
        if (!options.instrument) {
          return babelJest.process(script, scriptFilename, { ...scriptOptions, instrument: false })
        }
        const instrumenter = babelJest.createTransformer({
          auxiliaryCommentBefore: ' istanbul ignore next ',
          plugins: [[istanbul, {
            cwd: originalConfig.rootDir,
            extension: ['.vue'],
            exclude: [],
            useInlineSourceMaps: false,
          }]],
        })
        // vue-jest pads scripts to their original SFC line numbers. The
        // explicit Istanbul plugin measures those lines directly; do not
        // ask babel-jest to add another coverage plugin.
        return instrumenter.process(script, scriptFilename, { ...scriptOptions, instrument: false })
      },
    }
    return vueJest.process(source, filename, {
      ...options,
      config: {
        ...originalConfig,
        globals: {
          ...originalConfig.globals,
          'vue-jest': {
            ...vueConfig,
            transform: { ...vueConfig.transform, '^js$': scriptTransformer },
          },
        },
      },
    })
  },
}
