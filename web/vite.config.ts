import { defineConfig, type Plugin } from 'vite'
import vue from '@vitejs/plugin-vue'
import tailwindcss from '@tailwindcss/vite'

function stripUnusedMoeIllustrations(): Plugin {
  const virtualEmpty = '\0empty-moe-illustration'
  return {
    name: 'strip-unused-moe-illustrations',
    enforce: 'pre',
    resolveId(source, importer) {
      if (
        importer &&
        importer.replace(/\\/g, '/').includes('/@moetopia/ui/') &&
        source.endsWith('.webp')
      ) {
        return virtualEmpty
      }
      return null
    },
    load(id) {
      if (id === virtualEmpty) {
        return 'export default ""'
      }
      if (id.replace(/\\/g, '/').endsWith('/@moetopia/ui/src/illustrations.ts')) {
        return 'export const illustrations = {}'
      }
      return null
    },
  }
}

export default defineConfig({
  plugins: [stripUnusedMoeIllustrations(), vue(), tailwindcss()],
  optimizeDeps: {
    exclude: ['@moetopia/ui'],
  },
  build: {
    outDir: 'dist',
    emptyOutDir: true,
  },
  server: {
    proxy: {
      '/api': {
        target: 'http://127.0.0.1:8080',
        changeOrigin: true,
      },
    },
  },
})
