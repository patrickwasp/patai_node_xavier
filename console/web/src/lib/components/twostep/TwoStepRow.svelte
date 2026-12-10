<!-- Account's row: Two-step sign-in, On or Off, and its passkeys. Account's first GETs carry /_patai/api/two-step. -->
<script lang="ts">
	import ChevronRight from "@lucide/svelte/icons/chevron-right"
	import CircleAlert from "@lucide/svelte/icons/circle-exclamation-point"
	import ShieldCheck from "@lucide/svelte/icons/shield-check"
	import ErrorNote from "#lib/components/ErrorNote.svelte"
	import { resource } from "#lib/state/cache.svelte.ts"
	import { plural } from "#lib/twostep.ts"
	import type { TwoStep } from "#lib/types.ts"

	const status = resource<TwoStep>("/_patai/api/two-step")
	const word = $derived.by(() => {
		const s = status.data
		if (!s) return ""
		return [s.authenticator ? "On" : "Off", ...(s.passkeys.length ? [plural(s.passkeys.length, "passkey", "passkeys")] : [])].join(
			" · ",
		)
	})
</script>

{#if status.error}
	<ErrorNote error={status.error} />
{:else if status.data}
	<a href="/account/two-step/" class="flex min-h-12 items-center gap-3 rounded-xl border bg-card px-4 py-2 hover:bg-muted">
		<ShieldCheck aria-hidden="true" class="size-5 shrink-0 text-muted-foreground" />
		<span class="font-medium">Two-step sign-in</span>
		<span class="ml-auto text-muted-foreground tabular-nums">{word}</span>
		{#if status.data.authenticator?.set_up_again}
			<CircleAlert aria-label="Set it up again" class="size-4 shrink-0 text-warn-text" />
		{/if}
		<ChevronRight aria-hidden="true" class="size-4 shrink-0 text-muted-foreground/60" />
	</a>
{/if}
