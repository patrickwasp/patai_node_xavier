// Writes routes.json into the build (build/_patai/app/routes.json): the fonts to ask for with every page, each page
// (a +page.svelte) with its first GETs, from the `_gets` its +page.ts exports if it needs any of its own, and the signed-in pages' own from (app)/+layout.ts (`_gets`, and `_ownerGets` for owners). Pages
// outside (app) are public: anyone may open them. patai-api reads it (internal/api/ui.go). Usage: node scripts/routes.mjs
import { existsSync, readdirSync, readFileSync, statSync, writeFileSync } from "node:fs"
import { join, relative, sep } from "node:path"

const root = new URL("../src/routes", import.meta.url).pathname
const out = new URL("../build/_patai/app/routes.json", import.meta.url).pathname

/** The string array exported as name from a file, or null. Only plain string literals are allowed. */
function list(file, name) {
	const source = readFileSync(file, "utf8")
	const match = source.match(new RegExp(`export const ${name}(?:\\s*:\\s*string\\[\\])?\\s*=\\s*\\[([^\\]]*)\\]`))
	if (!match) return null
	const items = [...match[1].matchAll(/"([^"]*)"/g)].map((m) => m[1])
	const rest = match[1].replace(/"[^"]*"/g, "").replace(/[\s,]/g, "")
	if (rest) throw new Error(`${file}: ${name} must be a list of plain strings`)
	return items
}

function walk(dir, found = []) {
	for (const name of readdirSync(dir)) {
		const path = join(dir, name)
		if (statSync(path).isDirectory()) walk(path, found)
		else if (name === "+page.svelte") found.push(path)
	}
	return found
}

const routes = { all: [], owner: [], pages: {}, public: {}, fonts: [] }
const layout = join(root, "(app)", "+layout.ts")
routes.all = list(layout, "_gets") ?? []
routes.owner = list(layout, "_ownerGets") ?? []
for (const file of walk(root)) {
	const dirs = relative(root, file).split(sep).slice(0, -1)
	const signedIn = dirs[0] === "(app)"
	const path = "/" + dirs.filter((d) => !/^\(.*\)$/.test(d)).map((d) => `${d}/`).join("")
	const loads = file.replace(/\.svelte$/, ".ts")
	const gets = (existsSync(loads) && list(loads, "_gets")) || []
	if (signedIn) routes.pages[path] = gets
	else routes.public[path] = gets
}
// The fonts every page uses at once, Latin, which patai-api asks for with the page; the other scripts' come when used.
const assets = new URL("../build/_patai/app/immutable/assets", import.meta.url).pathname
routes.fonts = readdirSync(assets)
	.filter((name) => /^geist(-mono)?-latin-wght-normal\.[^.]+\.woff2$/.test(name))
	.map((name) => `/_patai/app/immutable/assets/${name}`)
if (routes.fonts.length !== 2) throw new Error(`routes.json: expected the two Latin fonts, found ${routes.fonts.length}`)
writeFileSync(out, JSON.stringify(routes, null, "\t") + "\n")
console.log(`routes.json: ${Object.keys(routes.pages).length} pages, ${Object.keys(routes.public).length} public`)
