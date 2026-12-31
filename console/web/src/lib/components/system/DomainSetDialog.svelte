<!-- Your own domain's name, DNS provider and its credentials. What's kept isn't shown: empty keeps it. -->
<script lang="ts">
	import Field from "#lib/components/Field.svelte"
	import FormDialog from "#lib/components/FormDialog.svelte"
	import Muted from "#lib/components/Muted.svelte"
	import { Checkbox } from "#lib/components/ui/checkbox/index.ts"
	import { Label } from "#lib/components/ui/label/index.ts"
	import Select from "#lib/components/ui/Select.svelte"
	import { Textarea } from "#lib/components/ui/textarea/index.ts"
	import { api } from "#lib/state/api.ts"
	import { field } from "#lib/state/work.svelte.ts"
	import type { DomainStatus } from "#lib/types.ts"

	const SUBSCRIBER_AGREEMENT = "https://letsencrypt.org/repository/"

	let {
		status,
		onclose,
		ondone,
	}: { status: DomainStatus; onclose: () => void; ondone: (next: DomainStatus) => void } = $props()
	const id = $props.id()
	// svelte-ignore state_referenced_locally
	let providerId = $state(status.provider ?? status.providers[0]?.id ?? "")
	let agree = $state(false)
	const provider = $derived(status.providers.find((p) => p.id === providerId))
	const kept = $derived(status.provider === providerId ? status.credentials : [])
	const hintOf = (f: { name: string; hint?: string; optional?: boolean }) => {
		const isKept = kept.some((c) => c.name === f.name && c.set)
		return [f.hint, isKept ? "Kept. Empty keeps it." : f.optional ? "Optional." : ""].filter(Boolean).join(" ")
	}
</script>

<FormDialog
	bind:open={() => true, (open) => !open && onclose()}
	title="Get a certificate"
	description="From Let's Encrypt, for a name you own. The node renews it."
	submit="Save"
	action={async (form) => {
		const credentials: Record<string, string> = {}
		for (const f of provider?.fields ?? []) credentials[f.name] = field(form, `cred_${f.name}`)
		ondone(
			await api<DomainStatus>("/api/v1/domain", {
				method: "PUT",
				body: { name: field(form, "name"), provider: providerId, credentials, agree },
				timeoutMs: 90_000,
			}),
		)
	}}
>
	<Field label="Name" name="name" value={status.name ?? ""} placeholder="patai.example.com" autocomplete="off" />
	<div class="grid gap-1.5">
		<Label for="{id}-provider">DNS provider</Label>
		<Select id="{id}-provider" bind:value={providerId}>
			{#each status.providers as p (p.id)}<option value={p.id}>{p.title}</option>{/each}
		</Select>
	</div>
	{#each provider?.fields ?? [] as f (f.name)}
		{@const hint = hintOf(f)}
		{#if f.multiline}
			<div class="grid gap-1.5">
				<Label for="{id}-{f.name}">{f.label}</Label>
				<Textarea
					id="{id}-{f.name}"
					name="cred_{f.name}"
					rows={4}
					autocomplete="off"
					spellcheck={false}
					class="min-h-20 font-mono"
				/>
				{#if hint}<p class="text-xs text-muted-foreground">{hint}</p>{/if}
			</div>
		{:else}
			<Field
				label={f.label}
				name="cred_{f.name}"
				type={f.secret ? "password" : "text"}
				autocomplete="off"
				hint={hint || undefined}
			/>
		{/if}
	{/each}
	{#if provider?.narrow}<Muted>{provider.narrow} A stolen node gives up what's kept here.</Muted>{/if}
	<label class="flex items-start gap-2 text-sm">
		<!-- Named, so the browser holds the form until it's ticked. -->
		<Checkbox name="agree" bind:checked={agree} required />
		<span>
			I accept Let's Encrypt's{" "}<a href={SUBSCRIBER_AGREEMENT} target="_blank" rel="noreferrer" class="underline underline-offset-4"
				>Subscriber Agreement</a
			>.
		</span>
	</label>
</FormDialog>
