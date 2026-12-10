<!-- The bar (patai_docs design/node-ui/plan.md, step 4, layout 2): the node's name, which goes to the grid, and the
     person menu. Nothing else while all is well; when something needs an owner, a count on the person button and on
     Console. The bar and everything around the page stay put on a page change: only the page changes. -->
<script lang="ts">
	import { navigating } from "$app/state"
	import type { Snippet } from "svelte"
	import ErrorNote from "#lib/components/ErrorNote.svelte"
	import AccountMenu from "#lib/components/shell/AccountMenu.svelte"
	import NetworkTrialBanner from "#lib/components/system/NetworkTrialBanner.svelte"
	import { Button } from "#lib/components/ui/button/index.ts"
	import { leaveForSignIn, signInPage } from "#lib/state/api.ts"
	import { events } from "#lib/state/events.svelte.ts"
	import { identity, isOwner, session } from "#lib/state/node.svelte.ts"

	let { children }: { children: Snippet } = $props()
	const me = session()
	const owner = $derived(isOwner(me.data))

	$effect(() => {
		if (me.failure?.code === "login") void leaveForSignIn()
		// Someone who must choose a password, or set up two-step sign-in, does that on the sign-in page first.
		else if (me.data?.must_change_password || me.data?.two_step_setup) window.location.assign(signInPage())
	})
	$effect(() => events.start())

	// A page change that takes over a second says so in the bar's free space, taking none of it, as does losing the
	// node's events for more than a few seconds: what's shown may be out of date until they're back.
	let slow = $state(false)
	$effect(() => {
		if (!navigating.to) {
			slow = false
			return
		}
		const timer = setTimeout(() => (slow = true), 1000)
		return () => clearTimeout(timer)
	})
	let lost = $state(false)
	$effect(() => {
		if (events.state !== "reconnecting") {
			lost = false
			return
		}
		const timer = setTimeout(() => (lost = true), 5000)
		return () => clearTimeout(timer)
	})
</script>

{#if me.data}
	<div class="min-h-svh pb-[calc(2rem+env(safe-area-inset-bottom))]">
		<header class="sticky top-0 z-30 border-b bg-background pt-[env(safe-area-inset-top)]">
			<div class="mx-auto flex h-14 max-w-6xl items-center gap-6 px-4">
				<a href="/" class="min-w-0 truncate font-mono text-sm font-medium">{identity().data?.name}</a>
				<span class="relative ml-auto h-full w-0">
					<span
						aria-live="polite"
						class="pointer-events-none absolute top-1/2 right-2 -translate-y-1/2 text-sm whitespace-nowrap text-muted-foreground"
					>
						{slow ? "Loading" : lost ? "Reconnecting" : ""}
					</span>
				</span>
				<AccountMenu session={me.data} />
			</div>
		</header>
		<main class="mx-auto grid max-w-6xl gap-4 px-4 py-4 md:py-6">
			{#if owner}<NetworkTrialBanner />{/if}
			{@render children()}
		</main>
	</div>
{:else if me.error && me.failure?.code !== "login"}
	<main class="mx-auto grid min-h-svh max-w-sm content-center gap-3 px-4">
		<ErrorNote error={me.error} />
		<Button variant="outline" onclick={() => me.refresh()}>Try again</Button>
	</main>
{/if}
