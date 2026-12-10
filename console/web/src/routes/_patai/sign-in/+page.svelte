<!-- The node's one sign-in page (patai_docs notes/app-sign-in.md, decision 13), at /_patai/sign-in/ on the node's own
     address, the same for every app, as "Sign in with Google" is: an app sends a signed-out browser here with ?app= and
     ?next=, and it goes back there once the person has signed in. It says which app asked, by its manifest's title, and
     nothing else of the app's. It talks only to /_patai/api/, and the node says where it may go afterwards (continue).
     Its look is patai's, as Patrick approved it on Chat's page: the form over Breathe's rings.

     Two-step sign-in (patai_docs notes/two-step.md, layout 1 of the mocks): after the password, the authenticator's code
     or a recovery code in its place; where owners require it, setting it up before anything else; and at a name passkeys
     work at (never .local), "Sign in with a passkey" under the password. A forgotten password: a recovery code and a new
     one, then, where the authenticator is on, its code or a second recovery code. -->
<script lang="ts">
	import FingerprintPattern from "@lucide/svelte/icons/fingerprint-pattern"
	import { untrack } from "svelte"
	import CodeList from "#lib/components/CodeList.svelte"
	import ErrorNote from "#lib/components/ErrorNote.svelte"
	import Field from "#lib/components/Field.svelte"
	import Muted from "#lib/components/Muted.svelte"
	import Notice from "#lib/components/Notice.svelte"
	import SavedThem from "#lib/components/SavedThem.svelte"
	import SignInBackdrop from "#lib/components/signin/SignInBackdrop.svelte"
	import Spinner from "#lib/components/Spinner.svelte"
	import AuthenticatorSteps from "#lib/components/twostep/AuthenticatorSteps.svelte"
	import CodeField from "#lib/components/twostep/CodeField.svelte"
	import { Button } from "#lib/components/ui/button/index.ts"
	import Wordmark from "#lib/components/Wordmark.svelte"
	import { afterCodes, afterSignIn, asksForCode, type SecondStep, type SignedIn } from "#lib/sign-in-steps.ts"
	import type { Started } from "#lib/twostep.ts"
	import { passkeysHere, signWithPasskey } from "#lib/webauthn.ts"
	import type { PageProps } from "./$types"
	import { call, Refused, startSetup, type Step, words } from "./call.ts"

	/** What a recovery is waiting on a second code for. */
	type Recovering = { username: string; code: string; password: string }

	let { data }: PageProps = $props()
	// The page's start (+page.ts): it doesn't navigate within itself, so its first data is read once.
	const start = untrack(() => data)
	const node = start.node
	const app = start.app
	const next = start.next
	const passkeys = passkeysHere()
	// Come to by a page change in the app: a page load of its own instead, with the node's first data in it.
	$effect(() => {
		if (start.reload) window.location.reload()
	})

	let step = $state<Step>(start.step)
	let busy = $state(false)
	let error = $state<string | null>(null)
	let typed = $state("")
	let codes = $state<string[]>([])
	let then = $state<"choose" | "setup" | "leave">("leave")
	let sent = $state(0)
	// The second step: its ticket, whether the node wants the next code while it finds the time, wrong codes since the
	// last sign-in, and until when a wait lasts.
	let ticket = $state("")
	let nextCode = $state(false)
	let wrong = $state(0)
	let waitUntil = $state(0)
	let started = $state<Started | null>(start.started)
	let recovering = $state<Recovering | null>(null)

	// A wait for wrong codes ends by itself.
	$effect(() => {
		if (!waitUntil) return
		const timer = setTimeout(
			() => {
				waitUntil = 0
				error = null
			},
			Math.max(0, waitUntil - Date.now()),
		)
		return () => clearTimeout(timer)
	})

	const leave = () => window.location.replace(next)

	/** An authenticator to set up, as owners require, or signed out to sign in again where the node wants a password. */
	async function setUp(password: string) {
		const begun = await startSetup(password)
		if (begun) {
			started = begun
			step = "setup"
		} else step = "sign-in"
	}

	async function go(where: "choose" | "setup" | "leave", password: string) {
		if (where === "choose") step = "choose"
		else if (where === "setup") await setUp(password)
		else leave()
	}

	// An owner's codes come before choosing a password (lib/sign-in-steps.ts): the node gives them only now.
	async function after(result: SignedIn, password: string) {
		if (password) typed = password
		const where = afterSignIn(result)
		if (where === "codes") {
			codes = result.recovery_codes ?? []
			then = afterCodes(result)
			step = "codes"
			return
		}
		await go(where, password)
	}

	/** A recovery: a new password and a session, or the authenticator's code (or a second recovery code) first. */
	async function recover(asked: Recovering, second?: { authenticator_code: string } | { second_code: string }) {
		try {
			const result = await call<SignedIn>("recover", "POST", { ...asked, ...second })
			recovering = null
			wrong = 0
			await after(result, asked.password)
		} catch (failure) {
			if (!(failure instanceof Refused && failure.code === "second-step")) throw failure
			recovering = asked
			step = "recover-code"
		}
	}

	/** A password's answer: a session, or the code's step. */
	async function answered(result: SignedIn | SecondStep, password: string) {
		if (asksForCode(result)) {
			typed = password
			ticket = result.ticket
			wrong = result.wrong_codes ?? 0
			nextCode = false
			step = "code"
			return
		}
		await after(result, password)
	}

	const submit = (action: (form: FormData) => Promise<void>) => async (event: SubmitEvent) => {
		event.preventDefault()
		const form = event.currentTarget as HTMLFormElement
		const at = step
		busy = true
		error = null
		try {
			await action(new FormData(form))
		} catch (failure) {
			if (failure instanceof Refused && failure.code === "expired") step = "sign-in"
			if (failure instanceof Refused && failure.retryAfter && (failure.code === "throttled" || failure.code === "bad-code")) {
				waitUntil = Date.now() + failure.retryAfter * 1000
			}
			if (failure instanceof Refused && failure.code === "bad-code") form.reset()
			error = words(failure, at) || null
		} finally {
			busy = false
		}
	}

	const value = (form: FormData, name: string) => String(form.get(name) ?? "")

	async function withPasskey() {
		busy = true
		error = null
		try {
			const begun = await call<{ ticket: string; options: { publicKey: unknown } }>("passkey/options", "POST", {})
			const credential = await signWithPasskey(begun.options)
			const result = await call<SignedIn>("passkey", "POST", { ticket: begun.ticket, credential })
			await after(result, "")
		} catch (failure) {
			error = words(failure, step) || null
		} finally {
			busy = false
		}
	}

	const titles = $derived<Record<Step, string>>({
		loading: `Sign in to ${node || "this node"}`,
		"sign-in": `Sign in to ${node || "this node"}`,
		recover: "Use a recovery code",
		"recover-code": "Enter your code",
		"recover-second": "Use another recovery code",
		choose: "Choose a password",
		codes: "Save your recovery codes",
		code: nextCode ? "Type the next code" : "Enter your code",
		"code-recovery": "Use a recovery code",
		setup: "Set up two-step sign-in",
		"setup-codes": "Save your recovery codes",
	})
	const subs = $derived<Partial<Record<Step, string>>>({
		code: nextCode ? "The node is setting its clock. Type the code your app shows next." : "From your authenticator app.",
		"recover-code": "From your authenticator app.",
		"recover-second": "Without your authenticator, a second code.",
		"code-recovery": "Each code works once.",
		setup: `Owners require it on ${node || "this node"}.`,
		"setup-codes": "Shown once. Each one stands in for your password or a code, once.",
	})
	const sub = $derived(app && (step === "sign-in" || step === "loading") ? `to continue to ${app}` : subs[step])
	const link = "text-center text-sm text-muted-foreground underline underline-offset-3"
	const waiting = $derived(waitUntil > 0)
	const switchTo = (to: Step) => () => {
		error = null
		step = to
	}
</script>

<svelte:head>
	{#if node}<title>Sign in · {node}</title>{/if}
</svelte:head>

<!-- The form on patai's surface, over the canvas and its rings. -->
<main class="relative isolate flex min-h-svh items-center justify-center bg-(--canvas) p-4 text-foreground">
	<SignInBackdrop {sent} />
	<div class="flex w-full max-w-sm flex-col gap-4">
		<div
			class="flex flex-col gap-5 rounded-[12px] border border-(--hairline) bg-(--surface) p-6 shadow-[0_12px_32px_-16px_rgb(0_0_0/0.12)] sm:p-8 dark:shadow-none"
		>
			<header class="grid gap-3">
				<h1 class="mb-1">
					<Wordmark class="h-6 w-auto" />
				</h1>
				<div class="grid gap-0.5">
					<p class="font-medium">{titles[step]}</p>
					{#if sub}<p class="text-sm text-muted-foreground">{sub}</p>{/if}
				</div>
			</header>

			{#if step === "loading"}
				<div role="status" class="flex justify-center py-4">
					<Spinner />
					<span class="sr-only">Loading</span>
				</div>
			{/if}

			{#if step === "sign-in"}
				<form
					class="grid gap-5"
					onsubmit={submit(async (form) => {
						sent += 1
						const password = value(form, "password")
						const result = await call<SignedIn | SecondStep>("sign-in", "POST", { username: value(form, "username"), password })
						await answered(result, password)
					})}
				>
					<Field label="Username" name="username" autocomplete="username" autocapitalize="none" spellcheck={false} required />
					<Field label="Password" name="password" type="password" autocomplete="current-password" required />
					<ErrorNote {error} />
					<Button type="submit" size="lg" disabled={busy} class="rounded-full">
						{busy ? "Signing in…" : "Sign in"}
					</Button>
					{#if passkeys}
						<div
							class="-my-1 flex items-center gap-2.5 text-xs text-muted-foreground before:h-px before:flex-1 before:bg-border after:h-px after:flex-1 after:bg-border"
						>
							or
						</div>
						<Button type="button" size="lg" variant="outline" disabled={busy} class="rounded-full" onclick={withPasskey}>
							<FingerprintPattern aria-hidden="true" />
							Sign in with a passkey
						</Button>
					{/if}
					<Muted>Forgot your password? Use a recovery code, or ask an owner.</Muted>
				</form>
			{/if}

			{#if step === "code"}
				{#key nextCode}
					<form
						class="grid gap-5"
						onsubmit={submit(async (form) => {
							const code = value(form, "code")
							const result = await call<SignedIn | SecondStep>(
								"sign-in/code",
								"POST",
								nextCode ? { ticket, next_code: code } : { ticket, code },
							)
							if (asksForCode(result)) {
								nextCode = true
								return
							}
							wrong = 0
							await after(result, "")
						})}
					>
						{#if wrong > 0}
							<Notice level="warn">
								{wrong === 1 ? "1 wrong code" : `${wrong} wrong codes`} since you last signed in.
							</Notice>
						{/if}
						<CodeField invalid={error !== null} />
						<ErrorNote {error} />
						<Button type="submit" size="lg" disabled={busy || waiting} class="rounded-full">
							{busy ? "Checking…" : "Continue"}
						</Button>
					</form>
				{/key}
			{/if}

			{#if step === "code-recovery"}
				<form
					class="grid gap-5"
					onsubmit={submit(async (form) => {
						const result = await call<SignedIn>("sign-in/code", "POST", { ticket, recovery_code: value(form, "recovery_code") })
						wrong = 0
						await after(result, "")
					})}
				>
					<Field
						label="Recovery code"
						name="recovery_code"
						autocomplete="one-time-code"
						autocapitalize="characters"
						spellcheck={false}
						class="font-mono"
						required
					/>
					<ErrorNote {error} />
					<Button type="submit" size="lg" disabled={busy || waiting} class="rounded-full">
						{busy ? "Checking…" : "Continue"}
					</Button>
				</form>
			{/if}

			{#if step === "setup" && started}
				<form
					class="grid gap-5"
					onsubmit={submit(async (form) => {
						const out = await call<{ recovery_codes?: string[] }>("two-step/authenticator/confirm", "POST", {
							code: value(form, "code"),
						})
						if (out.recovery_codes?.length) {
							codes = out.recovery_codes
							step = "setup-codes"
							return
						}
						leave()
					})}
				>
					<AuthenticatorSteps {started} />
					<ErrorNote {error} />
					<Button type="submit" size="lg" disabled={busy} class="rounded-full">
						{busy ? "Checking…" : "Continue"}
					</Button>
				</form>
			{/if}

			{#if step === "recover"}
				<form
					class="grid gap-5"
					onsubmit={submit(async (form) => {
						if (value(form, "password") !== value(form, "again")) throw new Refused(400, "mismatch")
						await recover({ username: value(form, "username"), code: value(form, "code"), password: value(form, "password") })
					})}
				>
					<Field label="Username" name="username" autocomplete="username" autocapitalize="none" spellcheck={false} required />
					<Field
						label="Recovery code"
						name="code"
						autocomplete="one-time-code"
						autocapitalize="characters"
						spellcheck={false}
						required
					/>
					<Field
						label="New password"
						name="password"
						type="password"
						autocomplete="new-password"
						hint="At least 10 characters."
						minlength={10}
						required
					/>
					<Field label="New password again" name="again" type="password" autocomplete="new-password" required />
					<ErrorNote {error} />
					<Button type="submit" size="lg" disabled={busy} class="rounded-full">
						{busy ? "Working…" : "Set password and sign in"}
					</Button>
					<Muted>
						No codes left: <code class="font-mono">sudo patai-console reset-owner &lt;username&gt;</code> on the node.
					</Muted>
				</form>
			{/if}

			{#if step === "recover-code" && recovering}
				{@const asked = recovering}
				<form
					class="grid gap-5"
					onsubmit={submit(async (form) => {
						await recover(asked, { authenticator_code: value(form, "code") })
					})}
				>
					<CodeField invalid={error !== null} />
					<ErrorNote {error} />
					<Button type="submit" size="lg" disabled={busy || waiting} class="rounded-full">
						{busy ? "Checking…" : "Set password and sign in"}
					</Button>
				</form>
			{/if}

			{#if step === "recover-second" && recovering}
				{@const asked = recovering}
				<form
					class="grid gap-5"
					onsubmit={submit(async (form) => {
						await recover(asked, { second_code: value(form, "second_code") })
					})}
				>
					<Field
						label="Another recovery code"
						name="second_code"
						autocomplete="one-time-code"
						autocapitalize="characters"
						spellcheck={false}
						class="font-mono"
						required
					/>
					<ErrorNote {error} />
					<Button type="submit" size="lg" disabled={busy || waiting} class="rounded-full">
						{busy ? "Checking…" : "Set password and sign in"}
					</Button>
				</form>
			{/if}

			{#if step === "choose"}
				<form
					class="grid gap-5"
					onsubmit={submit(async (form) => {
						if (value(form, "password") !== value(form, "again")) throw new Refused(400, "mismatch")
						await call("password", "POST", { current: typed || value(form, "current"), password: value(form, "password") })
						const me = await call<SignedIn>("me")
						if (me.must_change_password) throw new Refused(400, "unknown")
						await go(me.two_step_setup ? "setup" : "leave", value(form, "password"))
					})}
				>
					{#if !typed}
						<Field label="Password you were given" name="current" type="password" autocomplete="current-password" required />
					{/if}
					<Field
						label="New password"
						name="password"
						type="password"
						autocomplete="new-password"
						hint="At least 10 characters."
						minlength={10}
						required
					/>
					<Field label="New password again" name="again" type="password" autocomplete="new-password" required />
					<ErrorNote {error} />
					<Button type="submit" size="lg" disabled={busy} class="rounded-full">
						{busy ? "Working…" : "Continue"}
					</Button>
				</form>
			{/if}

			{#if step === "codes"}
				<div class="grid gap-5">
					<Muted>Shown once. Each one stands in for your password or a code, once.</Muted>
					<CodeList {codes} name={node || "node"} />
					<SavedThem ondone={() => go(then, typed)} class="rounded-full" />
				</div>
			{/if}

			{#if step === "setup-codes"}
				<div class="grid gap-5">
					<CodeList {codes} name={node || "node"} />
					<SavedThem ondone={leave} class="rounded-full" />
				</div>
			{/if}
		</div>

		{#if step === "sign-in"}
			<button type="button" class={link} onclick={switchTo("recover")}>Use a recovery code</button>
		{/if}
		{#if step === "recover"}
			<button type="button" class={link} onclick={switchTo("sign-in")}>Back</button>
		{/if}
		{#if step === "code"}
			<button type="button" class={link} onclick={switchTo("code-recovery")}>Use a recovery code</button>
		{/if}
		{#if step === "code-recovery"}
			<button type="button" class={link} onclick={switchTo("code")}>Use your authenticator</button>
		{/if}
		{#if step === "recover-code"}
			<button type="button" class={link} onclick={switchTo("recover-second")}>Use another recovery code</button>
		{/if}
		{#if step === "recover-second"}
			<button type="button" class={link} onclick={switchTo("recover-code")}>Use your authenticator</button>
		{/if}
		{#if step === "setup"}
			<button
				type="button"
				class={link}
				onclick={async () => {
					await call("sign-out", "POST", {}).catch(() => {})
					started = null
					switchTo("sign-in")()
				}}
			>
				Sign out
			</button>
		{/if}
	</div>
</main>
