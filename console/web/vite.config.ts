// The node's console (docs/console.md): a SvelteKit app built to static files, which patai-api embeds and serves with
// each page's first data in it (console/internal/api/ui.go). Nothing here runs on a node.
import adapter from "@sveltejs/adapter-static"
import { sveltekit } from "@sveltejs/kit/vite"
import tailwindcss from "@tailwindcss/vite"
import { defineConfig } from "vite"

// A patai-api on the PC, for `pnpm dev` (README.md).
const API = process.env.PATAI_API ?? "https://localhost"

export default defineConfig({
	plugins: [
		tailwindcss(),
		sveltekit({
			compilerOptions: { runes: true },
			adapter: adapter({ pages: "build", assets: "build", fallback: "index.html", precompress: true, strict: true }),
			// Under /_patai/ with the rest of the node's own, clear of anything an app serves.
			appDir: "_patai/app",
			// A new release is a new page anyway: nothing asks for the version.
			version: { pollInterval: 0 },
		}),
	],
	server: {
		proxy: {
			"/api": { target: API, secure: false, changeOrigin: false },
			"/_patai/api": { target: API, secure: false, changeOrigin: false },
		},
	},
	build: { target: "es2022", reportCompressedSize: false },
})
