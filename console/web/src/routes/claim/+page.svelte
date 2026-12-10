<!-- Claiming the node: its first owner, their recovery codes, the data disk if there's one from before, then a backup
     to start from or a fresh start. The node sends every page here while it's unclaimed; once it's claimed, only the
     person who has just claimed it stays, to save their codes. -->
<script lang="ts">
	import { goto } from "$app/navigation"
	import CodeList from "#lib/components/CodeList.svelte"
	import DiskQuestion from "#lib/components/DiskQuestion.svelte"
	import ErrorNote from "#lib/components/ErrorNote.svelte"
	import Field from "#lib/components/Field.svelte"
	import Muted from "#lib/components/Muted.svelte"
	import Notice from "#lib/components/Notice.svelte"
	import SavedThem from "#lib/components/SavedThem.svelte"
	import SoloPage from "#lib/components/SoloPage.svelte"
	import Spinner from "#lib/components/Spinner.svelte"
	import { Button } from "#lib/components/ui/button/index.ts"
	import * as Card from "#lib/components/ui/card/index.ts"
	import { takeClaimCode } from "#lib/browser.ts"
	import { diskTitle, needsAnswer } from "#lib/disk.ts"
	import { api, ApiError, FormError } from "#lib/state/api.ts"
	import { identity, title } from "#lib/state/node.svelte.ts"
	import { field, Submit } from "#lib/state/work.svelte.ts"
	import type { DiskStatus } from "#lib/types.ts"

	const node = identity()
	const name = $derived(node.data?.name)
	let codes = $state<string[] | null>(null)
	let disk = $state<DiskStatus | null>(null)
	let settled = $state(false)
	const prefilled = takeClaimCode()
	// Held for one more step, so the disk question doesn't ask for what was typed a moment ago.
	let chosenPassword = $state("")

	// Only the person who has just claimed it stays here, to save their codes.
	const claimed = $derived(node.data?.state === "claimed" && codes === null)
	$effect(() => {
		if (claimed) void goto("/status/", { replace: true })
	})

	/** Eight pairs to a line, so two copies can be compared line by line. */
	function fingerprintLines(fingerprint: string): string[] {
		const pairs = fingerprint.split(":")
		const lines: string[] = []
		for (let i = 0; i < pairs.length; i += 8) lines.push(pairs.slice(i, i + 8).join(":"))
		return lines
	}

	/** The browser's time zone, if it says. */
	function browserZone(): string {
		try {
			return Intl.DateTimeFormat().resolvedOptions().timeZone ?? ""
		} catch {
			return ""
		}
	}

	const submit = new Submit(async (form) => {
		const password = field(form, "password")
		if (password !== field(form, "confirm")) throw new FormError("The two passwords don't match.")
		try {
			const result = await api<{ recovery_codes: string[] }>("/api/v1/claim", {
				method: "POST",
				anonymous: true,
				// The node's days turn at midnight here until an owner changes its time zone.
				body: { code: field(form, "code"), name: field(form, "name"), password, zone: browserZone() },
			})
			chosenPassword = password
			codes = result.recovery_codes
		} catch (failure) {
			if (failure instanceof ApiError && failure.code === "not-claimable") await node.refresh()
			throw failure
		}
	})

	async function finish() {
		chosenPassword = ""
		await node.refresh()
		disk = null
		settled = true
	}

	async function saved() {
		const found = await api<DiskStatus>("/api/v1/disk").catch(() => null)
		if (found !== null && needsAnswer(found)) disk = found
		else await finish()
	}
</script>

<svelte:head><title>{title("Claim")}</title></svelte:head>

{#if settled}
	<SoloPage {name} title="Start from a backup?">
		<Muted>A backup of a node brings back its people, settings, apps and their data.</Muted>
		<Button size="lg" onclick={() => goto("/backups/#restore", { replace: true })}>Restore a backup</Button>
		<Button size="lg" variant="outline" onclick={() => goto("/status/", { replace: true })}>Start fresh</Button>
	</SoloPage>
{:else if disk !== null}
	<SoloPage {name} title={diskTitle(disk)}>
		<Card.Root>
			<Card.Content>
				<DiskQuestion {disk} password={chosenPassword} ondone={finish} />
			</Card.Content>
		</Card.Root>
		<Button variant="ghost" onclick={finish}>Decide later</Button>
	</SoloPage>
{:else if codes !== null}
	<SoloPage {name} title="Save your recovery codes">
		<Notice level="warn" title="You will never see these again">
			If you forget your password, one of these codes is how you get back in. Each one works once. Without them, a
			forgotten password can mean reflashing the node.
		</Notice>
		<Card.Root>
			<Card.Content>
				<CodeList {codes} name={name ?? ""} />
			</Card.Content>
		</Card.Root>
		<SavedThem ondone={saved} />
	</SoloPage>
{:else if claimed}
	<div class="grid min-h-svh place-items-center">
		<Spinner />
	</div>
{:else}
	<SoloPage {name} title="Claim this node">
		<Muted>You'll become its owner, and only you will be able to manage it.</Muted>

		{#if node.data?.fingerprint}
			<Notice level="warn" title="First, check this fingerprint">
				<p>
					It must match the one on the node's screen or card. If it doesn't, stop here: this may not be your node.
				</p>
				<code class="mt-2 block font-mono text-sm select-all">
					{#each fingerprintLines(node.data.fingerprint) as line, i (i)}
						<span class="block">{line}</span>
					{/each}
				</code>
			</Notice>
		{/if}

		<Card.Root>
			<Card.Content>
				<form onsubmit={submit.onsubmit} class="grid gap-4">
					<Field
						label="Claim code"
						name="code"
						value={prefilled}
						hint={prefilled ? "Filled in from the QR code." : "It's on the node's screen or card."}
						autocomplete="off"
						autocapitalize="characters"
						spellcheck={false}
						class="font-mono"
						required
					/>
					<Field
						label="Your name"
						name="name"
						hint="Lower case letters, numbers and . _ - only. You'll sign in with this."
						autocomplete="username"
						autocapitalize="none"
						spellcheck={false}
						pattern={"[a-z0-9][a-z0-9._\\-]{0,63}"}
						maxlength={64}
						required
					/>
					<Field
						label="Password"
						name="password"
						type="password"
						autocomplete="new-password"
						hint="At least 10 characters."
						minlength={10}
						required
					/>
					<Field label="Password again" name="confirm" type="password" autocomplete="new-password" required />
					<ErrorNote error={submit.error} />
					<Button type="submit" size="lg" disabled={submit.busy}>
						{submit.busy ? "Claiming…" : "Claim this node"}
					</Button>
				</form>
			</Card.Content>
		</Card.Root>
	</SoloPage>
{/if}
