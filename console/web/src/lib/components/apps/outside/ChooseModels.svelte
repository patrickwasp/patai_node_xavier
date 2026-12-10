<!-- A service's models, described, to offer some of: those that fit patai first. Its list is asked for when it opens. -->
<script lang="ts">
	import ErrorNote from "#lib/components/ErrorNote.svelte"
	import Muted from "#lib/components/Muted.svelte"
	import DataTable from "#lib/components/table/DataTable.svelte"
	import type { Column } from "#lib/components/table/table.ts"
	import { Button } from "#lib/components/ui/button/index.ts"
	import { Checkbox } from "#lib/components/ui/checkbox/index.ts"
	import * as Dialog from "#lib/components/ui/dialog/index.ts"
	import * as Tooltip from "#lib/components/ui/tooltip/index.ts"
	import { api, plainError } from "#lib/state/api.ts"
	import { tones } from "#lib/tones.ts"
	import { dollars, FIT, FITS, INPUTS, tokens, type Model, type Outside, type Service } from "./outside.ts"

	let {
		service,
		onclose,
		onsaved,
	}: { service: Service; onclose: () => void; onsaved: (outside: Outside) => void } = $props()

	let catalogue = $state<Model[] | null>(null)
	// What it offers now, to begin with.
	// svelte-ignore state_referenced_locally
	let chosen = $state<string[]>(service.models.map((m) => m.id).filter(Boolean))
	let error = $state<string | null>(null)
	let busy = $state(false)

	$effect(() => {
		api<{ models: Model[] }>(`/api/v1/outside/services/${service.id}/catalogue`)
			.then((listed) => (catalogue = listed.models))
			.catch((failure) => (error = plainError(failure)))
	})

	async function save() {
		busy = true
		error = null
		try {
			onsaved(
				await api<Outside>(`/api/v1/outside/services/${service.id}/models`, {
					method: "PUT",
					body: { models: chosen },
				}),
			)
		} catch (failure) {
			error = plainError(failure)
		} finally {
			busy = false
		}
	}

	// Fit sorts in FITS' order, those that fit first: by its place there, named in its menu.
	const fitLabel = (value: string) => FIT[FITS[Number(value)]] ?? value
	const columns: Column<Model>[] = $derived([
		// Filtered by its name and its id.
		{ id: "name", header: "Model", value: (m) => `${m.name} ${m.id}`, cell: nameCell, class: "whitespace-normal" },
		{ id: "fit", header: "Fit", value: (m) => FITS.indexOf(m.fit), facet: { label: fitLabel }, cell: fitCell },
		{
			id: "intelligence",
			header: "Intelligence",
			// Credited where it's read, in the header's tooltip.
			headerCell: intelligenceHeader,
			value: (m) => m.intelligence ?? -1,
			searchable: false,
			numeric: true,
			cell: intelligenceCell,
		},
		{ id: "maker", header: "Maker", value: (m) => m.maker ?? "", facet: {}, hidden: service.kind !== "openrouter" },
		{
			id: "input",
			header: "Takes",
			value: (m) =>
				m.input
					.filter((kind) => INPUTS[kind])
					.map((kind) => INPUTS[kind])
					.join(", "),
			class: "whitespace-normal text-xs",
		},
		{
			id: "reasoning",
			header: "Effort",
			value: (m) =>
				m.efforts?.length
					? m.efforts.map((level) => (level === m.default_effort ? `${level} (default)` : level)).join(", ")
					: m.reasoning
						? "Yes"
						: "",
			class: "whitespace-normal text-xs",
		},
		{ id: "context", header: "Context", value: (m) => m.context ?? 0, searchable: false, numeric: true, cell: contextCell },
		{
			id: "price_in",
			header: "In, $/M",
			value: (m) => m.price_in ?? -1,
			searchable: false,
			numeric: true,
			cell: priceInCell,
		},
		{
			id: "price_out",
			header: "Out, $/M",
			value: (m) => m.price_out ?? -1,
			searchable: false,
			numeric: true,
			cell: priceOutCell,
		},
		{
			id: "created",
			header: "Released",
			value: (m) => m.created ?? 0,
			searchable: false,
			cell: createdCell,
			hidden: true,
		},
	])
</script>

{#snippet nameCell(m: Model)}
	<label class="flex items-start gap-2">
		<Checkbox
			class="mt-0.5"
			bind:checked={
				() => chosen.includes(m.id),
				(checked) => (chosen = checked ? [...chosen, m.id] : chosen.filter((id) => id !== m.id))
			}
		/>
		<span class="grid min-w-0 gap-0.5">
			<span class="font-medium"
				>{m.name}{#if m.deprecated}<span class="font-normal text-muted-foreground">{" · Ending"}</span>{/if}</span
			>
			<code class="font-mono text-xs break-all text-muted-foreground">{m.id}</code>
		</span>
	</label>
{/snippet}
{#snippet fitCell(m: Model)}<span class={m.fit === "good" ? tones.good.text : "text-muted-foreground"}>{FIT[m.fit]}</span
	>{/snippet}
{#snippet intelligenceHeader()}
	<Tooltip.Provider>
		<Tooltip.Root>
			<Tooltip.Trigger>
				{#snippet child({ props })}<span {...props}>Intelligence</span>{/snippet}
			</Tooltip.Trigger>
			<Tooltip.Content>Artificial Analysis Intelligence Index, from OpenRouter</Tooltip.Content>
		</Tooltip.Root>
	</Tooltip.Provider>
{/snippet}
{#snippet intelligenceCell(m: Model)}{m.intelligence?.toFixed(1) ?? ""}{/snippet}
{#snippet contextCell(m: Model)}{m.context ? tokens(m.context) : ""}{/snippet}
{#snippet priceInCell(m: Model)}{dollars(m.price_in)}{/snippet}
{#snippet priceOutCell(m: Model)}{dollars(m.price_out)}{/snippet}
{#snippet createdCell(m: Model)}{m.created ? new Date(m.created * 1000).toLocaleDateString() : ""}{/snippet}

<Dialog.Root bind:open={() => true, (open) => !open && onclose()}>
	<Dialog.Content class="sm:max-w-5xl">
		<Dialog.Header>
			<Dialog.Title>{service.title} models</Dialog.Title>
			<Dialog.Description>
				The apps offer those chosen. patai needs tool calling for search, memory and documents.
			</Dialog.Description>
		</Dialog.Header>
		<ErrorNote {error} />
		{#if catalogue === null && !error}<Muted>Loading…</Muted>{/if}
		{#if catalogue}
			<DataTable
				id="models-{service.kind}"
				label="{service.title} models"
				data={catalogue}
				{columns}
				rowId={(m) => m.id}
				empty="The service lists no models."
				filters={catalogue.some((m) => m.fit === "good") ? { fit: [String(FITS.indexOf("good"))] } : {}}
				sort={{ id: "fit", desc: false }}
				pageSize={20}
			/>
		{/if}
		<Dialog.Footer>
			<span class="mr-auto self-center text-sm text-muted-foreground"
				>{chosen.length === 1 ? "1 chosen" : `${chosen.length} chosen`}</span
			>
			<Dialog.Close>
				{#snippet child({ props })}<Button {...props} type="button" variant="outline">Cancel</Button>{/snippet}
			</Dialog.Close>
			<Button disabled={busy} onclick={save}>{busy ? "Saving…" : "Save"}</Button>
		</Dialog.Footer>
	</Dialog.Content>
</Dialog.Root>
