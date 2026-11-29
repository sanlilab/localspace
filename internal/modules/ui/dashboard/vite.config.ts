import { resolve } from "node:path"
import tailwindcss from "@tailwindcss/vite"
import { tanstackRouter } from "@tanstack/router-plugin/vite"
import react from "@vitejs/plugin-react"
import { defineConfig } from "vite"

// `pnpm dev` serves the dashboard with hot reload and sends /api to `lo ui serve`, which must be running. The server
// refuses other pages' requests, so the proxy presents them as its own: same Host, same Origin.
const server = "http://127.0.0.1:7090"

export default defineConfig({
  plugins: [
    // File-based routes: every file under src/app/routes is a page; the plugin writes the typed route tree, and must
    // run before react().
    tanstackRouter({
      target: "react",
      routesDirectory: "./src/app/routes",
      generatedRouteTree: "./src/app/route-tree.gen.ts",
      // One bundle (build below): the binary embeds it and serves it from loopback, so lazy route chunks gain nothing.
      autoCodeSplitting: false,
    }),
    react(),
    tailwindcss(),
  ],
  resolve: {
    alias: {
      "@": resolve(import.meta.dirname, "./src"),
    },
  },
  // One bundle, embedded in the binary and served from loopback: its size costs no network time.
  build: { chunkSizeWarningLimit: 2000 },
  server: {
    proxy: {
      "/api": {
        target: server,
        changeOrigin: true,
        headers: { origin: server },
      },
    },
  },
})
