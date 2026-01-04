import * as path from 'path'
import vuePlugin from '@vitejs/plugin-vue'

// @see https://cn.vitejs.dev/config/
export default ({ command, mode }) => {
  const NODE_ENV = mode || 'development'

  const alias = {
    '@': path.resolve(__dirname, './src')
  }

  const isProdBuild = command === 'build' && NODE_ENV === 'production'
  const esbuild = isProdBuild
    ? { drop: ['console', 'debugger'] }
    : {}

  const config = {
    // Use relative base in production so built files can be opened from file system
    // or served from a subpath without requiring absolute '/' paths.
    base: isProdBuild ? './' : '/',
    root: './',
    publicDir: 'public',
    resolve: {
      alias
    },
    define: {
      'process.env': {}
    },
    server: {
      open: true,
      port: 5173
    },
    build: {
      minify: 'esbuild',
      manifest: false,
      sourcemap: false,
      outDir: 'dist'
    },
    esbuild,
    plugins: [
      vuePlugin()
    ]
  }
  return config
}
