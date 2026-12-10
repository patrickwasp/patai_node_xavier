<!-- Follows a restore: the backup arriving, then the node going away and coming back, then its sign-in. It asks on its
     own, without a session to lean on: the backup brings its own people. -->
<script lang="ts">
	import ErrorNote from "#lib/components/ErrorNote.svelte"
	import Muted from "#lib/components/Muted.svelte"
	import Notice from "#lib/components/Notice.svelte"
	import ProgressBar from "#lib/components/ProgressBar.svelte"
	import Spinner from "#lib/components/Spinner.svelte"
	import { Button } from "#lib/components/ui/button/index.ts"
	import { type Backups, PHASES, type Running } from "#lib/backups.ts"
	import { bytes } from "#lib/format.ts"
	import { api, ApiError, holdSignIn, jobFinished, signInPage, sleep } from "#lib/state/api.ts"
	import { identity } from "#lib/state/node.svelte.ts"
	import type { Identity, Job } from "#lib/types.ts"

	let { job: first }: { job: Job } = $props()
	// svelte-ignore state_referenced_locally
	let job = $state(first)
	let running = $state<Running | null>(null)
	let stage = $state<"arriving" | "restarting" | "slow">("arriving")
	let error = $state<string | null>(null)
	const name = $derived(identity().data?.name)

	$effect(() => {
		let alive = true
		// The node goes away on purpose: nothing else on the page should take that for a reason to sign in again.
		const release = holdSignIn()
		void (async () => {
			let current = first
			while (alive && !jobFinished(current)) {
				await sleep(2_000)
				try {
					current = await api<Job>(`/api/v1/jobs/${current.id}`, { anonymous: true, timeoutMs: 5_000 })
					job = current
					running = (await api<Backups>("/api/v1/backups", { anonymous: true, timeoutMs: 5_000 })).running
				} catch (failure) {
					if (failure instanceof ApiError && failure.status === 0) break
				}
			}
			if (!alive) return
			if (current.state === "failed") {
				release()
				error = current.result || "The restore didn't finish."
				return
			}
			stage = "restarting"
			const since = Date.now()
			let away = false
			while (alive) {
				await sleep(2_000)
				const back = await api<Identity>("/api/identity", { anonymous: true, timeoutMs: 5_000 }).catch(() => null)
				if (!back) away = true
				else if (away && back.state === "claimed") {
					window.location.assign(signInPage())
					return
				}
				if (Date.now() - since > 5 * 60_000) stage = "slow"
			}
		})()
		return () => {
			alive = false
			release()
		}
	})
</script>

<div role="status" class="fixed inset-0 z-50 grid place-items-center overflow-y-auto bg-background p-6">
	<div class="grid w-full max-w-md gap-4">
		{#if error}
			<p class="text-lg font-semibold">Not restored</p>
			<ErrorNote {error} />
			<Muted>Nothing on the node was changed.</Muted>
			<Button onclick={() => window.location.reload()}>Back to backups</Button>
		{:else}
			<div class="flex items-center gap-3">
				<Spinner />
				<p class="text-lg font-semibold">{stage === "arriving" ? "Restoring" : "Restarting"}</p>
			</div>
			{#if stage === "arriving" && running}
				<div class="grid gap-1.5">
					<Muted>{PHASES[running.phase] ?? running.phase}{running.bytes > 0 ? ` · ${bytes(running.bytes)}` : ""}</Muted>
					{#if running.size}<ProgressBar percent={(running.bytes / running.size) * 100} label="Restore" />{/if}
				</div>
			{/if}
			{#if stage === "arriving" && !running}
				<Muted>{job.state === "queued" ? "Waiting to start." : "Working."}</Muted>
			{/if}
			{#if stage !== "arriving"}
				<Muted>
					A few minutes. Then sign in with the backup's people and passwords. If it took the name or address of the node it
					came from, this page can't follow: open https://&lt;that name&gt;.local/.
				</Muted>
			{/if}
			{#if stage === "slow"}
				<Notice level="warn" title="Taking longer than it should">It may be at another address now. Its screen shows where.</Notice>
			{/if}
			<p class="font-mono text-xs text-muted-foreground">{name}</p>
		{/if}
	</div>
</div>
