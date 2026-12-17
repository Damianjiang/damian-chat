import { existsSync, renameSync, unlinkSync } from 'node:fs'
import path from 'node:path'
import { fileURLToPath, URL } from 'node:url'
import Vue from '@vitejs/plugin-vue'
import Fonts from 'unplugin-fonts/vite'
import Components from 'unplugin-vue-components/vite'

import { defineConfig, type Plugin } from 'vite'
import Vuetify, { transformAssetUrls } from 'vite-plugin-vuetify'

const outDirAbs = fileURLToPath(new URL('../server/adminweb', import.meta.url))

function adminIndexPlugin (): Plugin {
  return {
    name: 'admin-index-rename',
    closeBundle () {
      const src = path.join(outDirAbs, 'admin.html')
      const dst = path.join(outDirAbs, 'index.html')
      if (!existsSync(src)) return
      if (existsSync(dst)) unlinkSync(dst)
      renameSync(src, dst)
    },
  }
}

export default defineConfig({
  plugins: [
    Vue({
      template: { transformAssetUrls },
    }),
    Vuetify(),
    Components(),
    adminIndexPlugin(),
    Fonts({
      fontsource: {
        families: [
          {
            name: 'Roboto',
            subset: 'latin',
            weights: [300, 400, 500, 700],
            styles: ['normal'],
          },
        ],
      },
    }),
  ],
  optimizeDeps: {
    exclude: ['vuetify'],
  },

  publicDir: false,
  build: {
    outDir: fileURLToPath(new URL('../server/adminweb', import.meta.url)),
    emptyOutDir: true,
    target: 'es2022',
    rollupOptions: {
      input: path.resolve(fileURLToPath(new URL('.', import.meta.url)), 'admin.html'),
      output: {
        manualChunks (id: string) {
          if (!id.includes('node_modules')) return
          if (id.includes('vuetify') || id.includes('web-vue-notification')) return 'vuetify'
          if (id.includes('vue') || id.includes('@vue')) return 'vendor'
          if (id.includes('@mdi')) return 'mdi'
          return 'libs'
        },
      },
    },
  },
  resolve: {
    alias: {
      '@': fileURLToPath(new URL('src', import.meta.url)),
    },
    extensions: [
      '.js',
      '.json',
      '.jsx',
      '.mjs',
      '.ts',
      '.tsx',
      '.vue',
    ],
  },
})
