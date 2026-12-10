<!-- A list for a form, in the order given, with a search box at its top. The form gets the chosen value under name. -->
<script lang="ts" module>
	/** One option: what it's called, and a line of what it is. Search matches both. */
	export type PickerItem = { value: string; label: string; detail: string }
</script>

<script lang="ts">
	import Check from "@lucide/svelte/icons/check"
	import ChevronsUpDown from "@lucide/svelte/icons/chevrons-up-down"
	import { Command, Popover } from "bits-ui"

	let {
		name,
		label,
		items,
		value = $bindable(""),
		onchange,
	}: { name: string; label: string; items: PickerItem[]; value?: string; onchange?: (value: string) => void } = $props()

	const id = $props.id()
	let open = $state(false)
	let query = $state("")
	// The item the keyboard is on.
	let highlighted = $state("")
	const chosen = $derived(items.find((item) => item.value === value))
	const shown = $derived.by(() => {
		const wanted = query.trim().toLowerCase()
		return wanted ? items.filter((item) => `${item.label} ${item.detail}`.toLowerCase().includes(wanted)) : items
	})

	function choose(next: string) {
		value = next
		onchange?.(next)
		open = false
	}
</script>

<div class="grid gap-1.5">
	<label for="{id}-trigger" class="text-sm font-medium">{label}</label>
	<Popover.Root
		bind:open
		onOpenChange={(next) => {
			// Each time it opens: no search, on the one chosen.
			if (!next) return
			query = ""
			highlighted = value
		}}
	>
		<Popover.Trigger
			id="{id}-trigger"
			type="button"
			class="flex min-h-11 w-full items-center justify-between gap-3 rounded-lg border border-input px-3 py-2 text-left outline-none focus-visible:border-ring focus-visible:ring-3 focus-visible:ring-ring/50"
		>
			<span class="grid min-w-0 gap-0.5">
				<span class="text-sm font-medium">{chosen?.label ?? "Choose one"}</span>
				{#if chosen}<span class="text-xs text-muted-foreground">{chosen.detail}</span>{/if}
			</span>
			<ChevronsUpDown aria-hidden="true" class="size-4 shrink-0 text-muted-foreground" />
		</Popover.Trigger>
		<Popover.Portal>
			<Popover.Content
				align="start"
				sideOffset={4}
				aria-label={label}
				class="isolate z-50 w-(--bits-popover-anchor-width) max-w-(--bits-popover-content-available-width) rounded-lg bg-popover p-1 text-popover-foreground shadow-md ring-1 ring-foreground/10 outline-none"
			>
				<Command.Root shouldFilter={false} {label} bind:value={highlighted}>
					<Command.Input
						placeholder="Search"
						bind:value={
							() => query,
							(next) => {
								query = next
								// The first that matches, as the search narrows.
								highlighted = shown[0]?.value ?? ""
							}
						}
						class="mb-1 h-9 w-full rounded-md border border-input bg-transparent px-2 text-base outline-none placeholder:text-muted-foreground focus-visible:border-ring md:text-sm"
					/>
					{#if shown.length === 0}<p class="p-2 text-sm text-muted-foreground">Nothing matches.</p>{/if}
					<Command.List
						class="max-h-[min(20rem,calc(var(--bits-popover-content-available-height)-3rem))] overflow-y-auto overscroll-contain outline-none"
					>
						{#each shown as item (item.value)}
							<Command.Item
								value={item.value}
								onSelect={() => choose(item.value)}
								class="grid cursor-default grid-cols-[1rem_1fr] items-start gap-2 rounded-md p-2 text-sm outline-none select-none data-selected:bg-accent data-selected:text-accent-foreground"
							>
								{#if item.value === value}<span class="mt-0.5"><Check aria-hidden="true" class="size-4" /></span>{/if}
								<span class="col-start-2 grid gap-0.5">
									<span class="font-medium">{item.label}</span>
									<span class="text-xs text-muted-foreground">{item.detail}</span>
								</span>
							</Command.Item>
						{/each}
					</Command.List>
				</Command.Root>
			</Popover.Content>
		</Popover.Portal>
	</Popover.Root>
	<!-- What the form sends. Required, as a choice is: a browser says so here if there's none. -->
	<input class="sr-only" tabindex="-1" aria-hidden="true" {name} {value} required />
</div>
