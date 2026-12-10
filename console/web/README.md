# The node's console (console/web)

The node's own pages at `https://<name>.local/`: the grid, the one sign-in page, Account and the console. A SvelteKit
app (Svelte 5, runes) built to static files with adapter-static, which `patai-api` embeds and serves (`internal/web`,
`internal/api/ui.go`). Nothing JavaScript runs on a node. Its look is patai's (patai_docs `design/`), its layouts the ones
Patrick agreed (patai_docs `design/node-ui/plan.md`).

## How a page gets its data

- **One paint.** A page appears finished, with no pop-in or layout shift. Its first data comes with it.
- Each page's `+page.ts` names the GETs it shows first, and its load waits for them:

  ```ts
  import { loadGets } from "#lib/routes.ts"

  export const _gets = ["/api/v1/status", "/api/v1/usage?app={name}"]
  export const load = loadGets(_gets)
  ```

  `_gets` is a list of plain string literals. `{name}` is the page's `?name=` (the GET is left out if it's missing),
  `{name?}` may be empty. `scripts/routes.mjs` reads every `_gets` into the build's `routes.json`, and `patai-api` puts
  their answers into the page itself, so a hard load paints whole with no request first.
- On a page change the page shown stays until the next one's GETs are in, from memory when they are (`need`), so
  navigation never blanks. The bar, the side list and everything around the page never re-render.
- In the component, `resource<T>(path)` is that GET's answer (`lib/state/cache.svelte.ts`): `.data`, `.error` (a
  person's words), `.failure` (the `ApiError`), `.refresh()`, `.set(answer)`. Its data is there at the first render: no
  spinner for a page's first data. Revisits show what's kept at once and ask again in the background.
- **Live:** `/api/events` says what changed (`lib/state/events.svelte.ts`): updates, apps, network, power, clock, disk,
  status, backup-disks, ssh-keys, logs and jobs refresh themselves. Don't poll those. Something that changes by the
  second and has no event (the load on Status) uses `every(fn, ms)` from `lib/state/work.svelte.ts` in an `$effect`.
- **Changes:** `api(path, { method, body })` (`lib/state/api.ts`), then `resource(path).set(answer)` or `.refresh()`.
  A slow change is a job: `new JobRun(onFinished)` with `run.start(path, body)`, which follows it by its events, and
  `$effect(() => () => run.dispose())`. A form is `new Submit(async (form) => ...)` with `onsubmit={submit.onsubmit}`,
  or a `FormDialog` whose `action` throws to show its error in the dialog. `field(form, name)` reads a field.
- Something only a dialog or a later step needs is asked when it opens: `api()` or `resource(path).refresh()`.

## Parts

- `lib/components/ui/`: shadcn-svelte (nova) on bits-ui, owned here. patai's sizes (button 40 px, input 44 px), menus
  and dialogs only fade, no press drop. A trigger that's one of ours takes `{#snippet child({ props })}<Button {...props}>`.
  A menu item acts with `onSelect`.
- `lib/components/`: `Panel`, `Row`, `Notice`, `ErrorNote`, `Field`, `CopyButton`, `ProgressBar`, `PageTitle`, `Muted`,
  `SoloPage`, `Spinner`, `FormDialog`, `CurrentPassword`, `Choice`, `CodeList`, `SavedThem`, `BackLink`,
  `table/DataTable` with `table/RowActions` (columns: `table/table.ts`).
- `lib/*.ts`: framework-free and tested with `node --test` (`pnpm test`): labels, format, health, needs, report, types,
  console, sign-in-steps, webauthn, browser, pond.
- Icons: one file each, `@lucide/svelte/icons/<name>`. Some were renamed: `circle-exclamation-point` (CircleAlert),
  `circle-question-mark` (CircleHelp), `triangle-exclamation-point` (TriangleAlert), `ellipsis` (MoreHorizontal).
- A tab's title: `<svelte:head><title>{title("Status")}</title></svelte:head>` at the top level of the page.

## Rules

- Words are the console's own: concise and clinical. A failure says what isn't possible and offers the fix.
- Motion stays flat: a page change is a short crossfade under the bar, nothing slides or scales, and reduced motion
  turns everything off.
- No new dependency without a reason that outweighs it. Svelte's own state, `fetch`, `EventSource`, `XMLHttpRequest`
  for upload progress, `navigator.credentials` and `Intl` come first. QR codes come from `uqr`, imported when shown.
- Every exact version is pinned (`pnpm-workspace.yaml`, `saveExact`).

## Working on it

```sh
pnpm install
pnpm check    # svelte-check: no errors, no warnings
pnpm test     # lib/*.test.ts
pnpm build    # build/, with .br and .gz beside each file, and routes.json
```

`pnpm dev` serves the pages with Vite and sends `/api` and `/_patai/api` to a `patai-api` on the PC (`PATAI_API`,
default `https://localhost`). The node's own build is `docker/console.Dockerfile`.
