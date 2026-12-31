<!-- Account's row: Two-step sign-in, On or Off, and its passkeys. Account's first GETs carry /_patai/api/two-step. -->
<script lang="ts">
	import ListRow from "#lib/components/list/ListRow.svelte"
	import StateText from "#lib/components/list/StateText.svelte"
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

<ListRow href="/account/two-step/" name="Two-step sign-in" value={word}>
	{#snippet sub()}
		{#if status.error}{status.error}
		{:else if status.data?.authenticator?.set_up_again}<StateText level="warn" text="Set it up again" />{/if}
	{/snippet}
</ListRow>
