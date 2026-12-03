import { defineConfig } from "vite"
import { devtools } from "@tanstack/devtools-vite"
import { tanstackStart } from "@tanstack/react-start/plugin/vite"
import { nitro } from "nitro/vite"
import viteReact, { reactCompilerPreset } from "@vitejs/plugin-react"
import babel from "@rolldown/plugin-babel"
import tailwindcss from "@tailwindcss/vite"

export default defineConfig({
  resolve: { tsconfigPaths: true },
  plugins: [
    devtools(),
    tailwindcss(),
    tanstackStart(),
    // Builds a standalone Node server: `node .output/server/index.mjs`.
    nitro({
      // Nitro serves dev requests itself, so Vite's server.proxy never sees them.
      // In production Traefik routes /api to the backend instead.
      devProxy: { "/api/**": "http://localhost:8000" },
      // Routes listed here render to HTML at build time and are served as
      // static files; every other route still renders per request. Only list
      // pages that are the same for every visitor (no user data, no /api calls).
      // This is Nitro's prerender, not tanstackStart({ prerender }): Start's
      // runs after Nitro has sealed its static asset list, so the page would
      // still be server-rendered (TanStack/router#7473).
      prerender: { routes: ["/"], crawlLinks: false, failOnError: true },
      // Ship .br/.gz next to each static file. Cloudflare passes an already
      // compressed response through untouched, so the ETag survives and
      // revalidation gets a 304; when it compresses on its own it drops ETags.
      compressPublicAssets: true,
      // Prerendered HTML names the hashed assets of its own build, which are
      // gone after the next deploy: browsers must revalidate it (cheap, via
      // ETag and 304) rather than guess a cache lifetime from Last-Modified.
      routeRules: {
        "/": {
          headers: { "cache-control": "public, max-age=0, must-revalidate" },
        },
      },
    }),
    viteReact(),
    babel({ presets: [reactCompilerPreset()] }),
  ],
})
