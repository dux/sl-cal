// bun x rollup -c    one shot production build (minified)
// bun x rollup -cw   dev watch with livereload
//
// app/assets/app.js -> public/assets/app.js (fez runtime, PostWind, app code, components)

import { nodeResolve } from '@rollup/plugin-node-resolve'
import terser from '@rollup/plugin-terser'
import livereload from 'rollup-plugin-livereload'
import fezPlugin from '@dinoreic/fez/plugin'

const production = !process.env.ROLLUP_WATCH

// one livereload port per app, so two apps in dev do not reload each other's pages
const livereloadPort = Number(process.env.LIVERELOAD_PORT) || 35729 + (Number(process.env.PORT) || 3000) - 3000

export default {
  context: 'window',
  input: 'app/assets/app.js',
  output: {
    file: 'public/assets/app.js',
    format: 'iife',
    sourcemap: !production,
    inlineDynamicImports: true,
  },
  // URL imports (input-html's editor) stay native dynamic imports
  external: (id) => /^https?:\/\//.test(id),
  plugins: [
    nodeResolve({ browser: true }),
    fezPlugin(),
    production && terser(),
    !production && livereload({ watch: './public/assets', port: livereloadPort }),
  ],
}
