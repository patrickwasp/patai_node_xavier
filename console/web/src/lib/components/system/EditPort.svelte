<!-- A port's new setting, which the node tries first and goes back from unless it's kept (the banner at the top). -->
<script lang="ts">
	import Choice from "#lib/components/Choice.svelte"
	import Field from "#lib/components/Field.svelte"
	import FormDialog from "#lib/components/FormDialog.svelte"
	import { api } from "#lib/state/api.ts"
	import { network } from "#lib/state/network.svelte.ts"
	import { field } from "#lib/state/work.svelte.ts"
	import type { NetworkPort, NetworkTrial } from "#lib/types.ts"

	const MODES = [
		{ value: "dhcp", label: "DHCP", hint: "The network gives the address. This is how a new node starts." },
		{ value: "static", label: "Static", hint: "An address you choose, for a network with no DHCP or a fixed address." },
	]

	let {
		port,
		trialSeconds,
		here,
		open = $bindable(true),
	}: { port: NetworkPort; trialSeconds: number; here: boolean; open?: boolean } = $props()
	// svelte-ignore state_referenced_locally
	let mode = $state(port.saved.mode)
	const minutes = $derived(Math.round(trialSeconds / 60))
</script>

<FormDialog
	bind:open
	title="Change {port.label}"
	submit="Try it"
	action={async (form) => {
		const dns = field(form, "dns")
			.split(/[\s,]+/)
			.filter(Boolean)
		const body =
			mode === "static"
				? { mode, address: field(form, "address").trim(), gateway: field(form, "gateway").trim(), dns }
				: { mode, dns }
		const trial = await api<NetworkTrial>(`/api/v1/network/${port.id}`, { method: "PUT", body })
		open = false
		network.started(trial)
	}}
>
	{#snippet description()}
		The node tries it first, and goes back to how it is now unless you keep it within {minutes} minutes.{#if here}{" You're connected through this port, so if its address changes, this page loses the node and you keep the change from the new address."}{/if}
	{/snippet}
	<Choice
		name="mode"
		label="Address"
		options={MODES}
		value={port.saved.mode}
		onchange={(value) => (mode = value === "static" ? "static" : "dhcp")}
	/>
	{#if mode === "static"}
		<Field
			label="Address and prefix length"
			name="address"
			value={port.saved.address ?? ""}
			placeholder="192.168.1.20/24"
			hint="/24 is a mask of 255.255.255.0."
			inputmode="decimal"
			autocapitalize="none"
			autocorrect="off"
			required
		/>
		<Field
			label="Gateway"
			name="gateway"
			value={port.saved.gateway ?? ""}
			placeholder="192.168.1.1"
			hint="Leave it empty on a network that doesn't lead to the internet."
			inputmode="decimal"
			autocapitalize="none"
			autocorrect="off"
		/>
	{/if}
	{#key mode}
		<Field
			label="DNS servers"
			name="dns"
			value={mode === port.saved.mode ? port.saved.dns.join(" ") : ""}
			placeholder={mode === "static" ? "192.168.1.1" : "From DHCP"}
			hint={mode === "static" ? "Up to 3, separated by spaces." : "Leave it empty to use the ones DHCP gives. Up to 3."}
			inputmode="decimal"
			autocapitalize="none"
			autocorrect="off"
		/>
	{/key}
</FormDialog>
