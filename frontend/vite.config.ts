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
      // Ship .br/.gz/.zst next to each static file (hashed JS and CSS),
      // compressed once at build at the highest level.
      compressPublicAssets: true,
    }),
    viteReact(),
    babel({ presets: [reactCompilerPreset()] }),
  ],
})
