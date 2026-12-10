<!-- An owner's secrets for a service, such as a search provider's key. Each is set or replaced, never shown. -->
<script lang="ts">
	import ErrorNote from "#lib/components/ErrorNote.svelte"
	import { Button } from "#lib/components/ui/button/index.ts"
	import { Input } from "#lib/components/ui/input/index.ts"
	import { Label } from "#lib/components/ui/label/index.ts"
	import { api, plainError } from "#lib/state/api.ts"
	import type { WorkloadStack } from "#lib/types.ts"

	let { stack, onsaved }: { stack: WorkloadStack; onsaved: () => void } = $props()

	let editing = $state<string | null>(null)
	let value = $state("")
	let busy = $state(false)
	let error = $state<string | null>(null)
	const id = $props.id()

	async function put(name: string, secret: string) {
		busy = true
		error = null
		try {
			await api(`/api/v1/workloads/${encodeURIComponent(stack.name)}/secrets/${encodeURIComponent(name)}`, {
				method: "PUT",
				body: { value: secret },
			})
			editing = null
			value = ""
			onsaved()
		} catch (failure) {
			error = plainError(failure)
		} finally {
			busy = false
		}
	}

	// One given once, such as an account's first password, is the app's own to change.
	const secrets = $derived(stack.secrets.filter((secret) => !secret.once))
</script>

{#if secrets.length > 0}
	<div class="grid gap-3">
		<ul class="grid divide-y">
			{#each secrets as secret (secret.name)}
				<li class="grid gap-2 py-2 first:pt-0 last:pb-0">
					<div class="flex items-center justify-between gap-2">
						<span class="text-sm"
							>{secret.title}:{" "}<span class="text-muted-foreground">{secret.set ? "Set" : "Not set"}</span></span
						>
						{#if editing !== secret.name}
							<div class="flex gap-1.5">
								<Button size="sm" variant="outline" disabled={busy} onclick={() => (editing = secret.name)}>
									{secret.set ? "Replace" : "Set"}
								</Button>
								{#if secret.set}
									<Button size="sm" variant="ghost" disabled={busy} onclick={() => void put(secret.name, "")}>Remove</Button>
								{/if}
							</div>
						{/if}
					</div>
					{#if editing === secret.name}
						<form
							class="flex gap-1.5"
							onsubmit={(event) => {
								event.preventDefault()
								void put(secret.name, value)
							}}
						>
							<Label for={id} class="sr-only">{secret.title}</Label>
							<Input {id} type="password" autocomplete="off" bind:value />
							<Button size="sm" type="submit" disabled={busy || value.trim() === ""}>Save</Button>
							<Button size="sm" type="button" variant="ghost" disabled={busy} onclick={() => (editing = null)}>Cancel</Button>
						</form>
					{/if}
				</li>
			{/each}
		</ul>
		<ErrorNote {error} />
	</div>
{/if}
