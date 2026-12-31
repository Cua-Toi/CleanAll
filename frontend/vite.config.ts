import { defineConfig } from 'vite'
import { svelte } from '@sveltejs/vite-plugin-svelte'

export default defineConfig({
  plugins: [svelte({ onwarn: (w, log) => { if (!/_deprecated$|state_referenced_locally/.test(w.code)) log?.(w) } })],
  base: './',
  server: { port: 5199, strictPort: true },
  build: { target: 'chrome120', assetsInlineLimit: 0 },
})
