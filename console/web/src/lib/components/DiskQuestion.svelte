<!-- Keep or erase. Until someone answers, the disk isn't even mounted. Erasing can't be undone, so it takes the
     password: `password` is for someone who has just typed theirs; anyone else is asked. -->
<script lang="ts">
	import { untrack } from "svelte"
	import Choice from "#lib/components/Choice.svelte"
	import CurrentPassword from "#lib/components/CurrentPassword.svelte"
	import ErrorNote from "#lib/components/ErrorNote.svelte"
	import Muted from "#lib/components/Muted.svelte"
	import { Button } from "#lib/components/ui/button/index.ts"
	import { describeDisk } from "#lib/disk.ts"
	import { field, JobRun, Submit } from "#lib/state/work.svelte.ts"
	import type { DiskStatus } from "#lib/types.ts"

	let {
		disk,
		password,
		ondone,
	}: { disk: DiskStatus; password?: string; ondone: () => void | Promise<void> } = $props()

	const ANSWERS = [
		{
			value: "keep",
			label: "Keep models and outputs",
			hint: "Old containers, images and recipes are removed, and the rest stays. Only do this if you trust whoever used the disk: a model can run code.",
		},
		{
			value: "erase",
			label: "Erase the disk",
			hint: "Everything on it is gone for good. Apps download what they need again.",
		},
	]

	const setUpOnly = $derived(disk.state === "foreign")
	// What it starts on: the question asked as it was when the page came.
	let answer = $state(untrack(() => disk.state) === "foreign" ? "erase" : "keep")
	const run = new JobRun((finished) => {
		if (finished.state === "succeeded") void ondone()
	})
	$effect(() => () => run.dispose())
	const form = new Submit(async (values) => {
		await run.start(
			`/api/v1/disk/${answer}`,
			answer === "erase" ? { current_password: password ?? field(values, "current_password") } : {},
		)
	})
	const failure = $derived(run.job?.state === "failed" ? `That didn't work: ${run.job.result}` : null)
	const erasing = $derived(answer === "erase")
</script>

<form onsubmit={form.onsubmit} class="grid gap-4">
	{#if setUpOnly}
		<Muted>It may be new, from another machine, or damaged. Setting it up erases anything on it.</Muted>
	{:else}
		<Muted>{describeDisk(disk)} Nothing on it can run or be read until you choose.</Muted>
		<Choice name="answer" label="What should happen to it?" options={ANSWERS} bind:value={answer} />
	{/if}
	{#if erasing && password === undefined}<CurrentPassword />{/if}
	<ErrorNote error={form.error ?? run.error ?? failure} />
	<Button type="submit" size="lg" variant={erasing ? "destructive" : "default"} disabled={run.busy || form.busy}>
		{run.busy || form.busy ? "Working…" : setUpOnly ? "Erase and set it up" : erasing ? "Erase the disk" : "Keep them"}
	</Button>
</form>
