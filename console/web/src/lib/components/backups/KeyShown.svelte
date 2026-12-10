<!-- A new backup key, shown once. It's kept only once it comes back, which shows it was saved somewhere. -->
<script lang="ts">
	import Download from "@lucide/svelte/icons/download"
	import CopyButton from "#lib/components/CopyButton.svelte"
	import ErrorNote from "#lib/components/ErrorNote.svelte"
	import { Button } from "#lib/components/ui/button/index.ts"
	import * as Dialog from "#lib/components/ui/dialog/index.ts"
	import { type Backups, keyFile, type MadeKey } from "#lib/backups.ts"
	import { downloadText } from "#lib/browser.ts"
	import { api } from "#lib/state/api.ts"
	import { Submit } from "#lib/state/work.svelte.ts"
	import KeyInput from "./KeyInput.svelte"

	let {
		made,
		ondone,
		oncancel,
	}: { made: MadeKey; ondone: (next: Backups) => void; oncancel: () => void } = $props()
	let given = $state("")
	const confirm = new Submit(async () => {
		ondone(await api<Backups>("/api/v1/backups/key/confirm", { method: "POST", body: { secret: given } }))
	})
</script>

<Dialog.Root open onOpenChange={(open) => !open && oncancel()}>
	<Dialog.Content>
		<form class="grid gap-4" onsubmit={confirm.onsubmit}>
			<Dialog.Header>
				<Dialog.Title>Save your backup key</Dialog.Title>
				<Dialog.Description>Shown once. Lost, its backups can't be opened.</Dialog.Description>
			</Dialog.Header>
			<code class="block rounded-lg border bg-muted p-3 font-mono text-xs break-all select-all">{made.secret}</code>
			<div class="grid gap-2 sm:grid-cols-2">
				<CopyButton text={made.secret} label="Copy key" />
				<Button
					type="button"
					variant="outline"
					onclick={() => downloadText(`${made.unit}-backup-key-${made.id}.txt`, keyFile(made))}
				>
					<Download aria-hidden="true" />
					Download
				</Button>
			</div>
			<KeyInput label="Give it back from where you saved it" bind:value={given} />
			<ErrorNote error={confirm.error} />
			<Dialog.Footer>
				<Button type="button" variant="outline" onclick={oncancel}>Cancel</Button>
				<Button type="submit" disabled={confirm.busy || !given.trim()}>
					{confirm.busy ? "Working…" : "Use this key"}
				</Button>
			</Dialog.Footer>
		</form>
	</Dialog.Content>
</Dialog.Root>
