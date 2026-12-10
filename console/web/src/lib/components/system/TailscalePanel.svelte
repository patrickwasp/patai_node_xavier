<!-- Remote access with Tailscale (docs/console.md): the owner's own tailnet, off until they turn it on. A wizard: each
     step shows only while it's missing, and the certificate is used as soon as the tailnet can give one. Your own
     domain is under More. -->
<script lang="ts">
	import CurrentPassword from "#lib/components/CurrentPassword.svelte"
	import ErrorNote from "#lib/components/ErrorNote.svelte"
	import Field from "#lib/components/Field.svelte"
	import FormDialog from "#lib/components/FormDialog.svelte"
	import Muted from "#lib/components/Muted.svelte"
	import Notice from "#lib/components/Notice.svelte"
	import Panel from "#lib/components/Panel.svelte"
	import Spinner from "#lib/components/Spinner.svelte"
	import { Button } from "#lib/components/ui/button/index.ts"
	import { api } from "#lib/state/api.ts"
	import { resource } from "#lib/state/cache.svelte.ts"
	import { every, field } from "#lib/state/work.svelte.ts"
	import type { TailscaleStatus } from "#lib/types.ts"
	import DomainSection from "./DomainSection.svelte"
	import TailscaleLoginLink from "./TailscaleLoginLink.svelte"
	import TailscaleRunning from "./TailscaleRunning.svelte"
	import TailscaleSettings from "./TailscaleSettings.svelte"

	type Dialog = "on" | "login" | "settings" | "logout" | "off" | null

	const ADMIN_MACHINES = "https://login.tailscale.com/admin/machines"

	const r = resource<TailscaleStatus>("/api/v1/tailscale")
	const status = $derived(r.data)
	let dialog = $state<Dialog>(null)

	// Tailscale has no event: while it waits on something, the card looks again by itself. Waiting for HTTPS on the
	// tailnet is the owner's step in Tailscale's admin console, so the card looks every 5 s and goes on by itself.
	const waiting = $derived(
		!!status && ["starting", "NeedsLogin", "NeedsMachineAuth", "Starting", "NoState"].includes(status.state),
	)
	const waitingForCertificate = $derived(
		!!status && status.state === "Running" && status.certificate.on && !status.certificate.in_use,
	)
	$effect(() => {
		if (waiting) return every(() => r.refresh(), 3_000)
		if (waitingForCertificate) return every(() => r.refresh(), 5_000)
	})

	async function send(path: string, form: FormData, extra: Record<string, unknown> = {}) {
		r.set(
			await api<TailscaleStatus>(path, {
				method: path.endsWith("settings") ? "PUT" : "POST",
				body: { ...(form.has("current_password") ? { current_password: field(form, "current_password") } : {}), ...extra },
				timeoutMs: 90_000,
			}),
		)
		dialog = null
	}

	// The page itself may be on the tailnet, and would lose the node.
	const throughTailnet = $derived(
		!!status &&
			(window.location.hostname === status.name ||
				status.addresses.some((address) => window.location.hostname.replace(/^\[|\]$/g, "") === address)),
	)
	const losesPage = $derived(throughTailnet ? " You're reaching this page through Tailscale, so it will lose the node." : "")
</script>

{#if status && !status.available}
	<!-- A release without Tailscale still has the owner's own domain. -->
	<Panel id="tailscale" title="Remote access"><DomainSection /></Panel>
{:else}
	<Panel id="tailscale" title="Remote access">
		<ErrorNote error={r.error} />
		{#if !status && !r.error}<Spinner />{/if}
		{#if status && !status.on}
			<Muted>Your own tailnet. Each device needs Tailscale.</Muted>
			<div><Button variant="outline" onclick={() => (dialog = "on")}>Turn on Tailscale</Button></div>
		{/if}
		{#if status?.on}
			{#if status.state === "starting" || status.state === "Starting" || status.state === "NoState"}
				<Muted>Starting…</Muted>
			{:else if status.state === "NeedsLogin"}
				{#if status.login_url}
					<TailscaleLoginLink url={status.login_url} onagain={() => (dialog = "login")} />
				{:else}
					<Muted>Sign in with your Tailscale account, or an auth key from your tailnet.</Muted>
					<div><Button onclick={() => (dialog = "login")}>Sign in</Button></div>
				{/if}
			{:else if status.state === "NeedsMachineAuth"}
				<Notice level="warn" title="Waiting for your tailnet to approve this node">
					<a href={ADMIN_MACHINES} target="_blank" rel="noreferrer" class="underline underline-offset-4">Open admin console</a>
				</Notice>
			{:else if status.state === "Running"}
				<TailscaleRunning {status} />
			{:else}
				<Muted>Tailscale is {status.state.toLowerCase()}.</Muted>
				<div><Button variant="outline" onclick={() => (dialog = "login")}>Sign in</Button></div>
			{/if}
			<div class="flex flex-wrap gap-2">
				{#if status.state === "Running"}
					<Button variant="outline" onclick={() => (dialog = "settings")}>Settings</Button>
					<Button variant="outline" onclick={() => (dialog = "logout")}>Sign out</Button>
				{/if}
				<Button variant="outline" onclick={() => (dialog = "off")}>Turn off</Button>
			</div>
		{/if}

		<FormDialog
			bind:open={() => dialog === "on", (open) => (dialog = open ? "on" : null)}
			title="Turn on Tailscale?"
			description="The node joins your tailnet once you sign in. Tailscale's servers see its name and when it's online, never what's said in Chat."
			submit="Turn on"
			action={(form) => send("/api/v1/tailscale/on", form)}
		>
			<CurrentPassword />
		</FormDialog>
		{#if status}
			<FormDialog
				bind:open={() => dialog === "login", (open) => (dialog = open ? "login" : null)}
				title="Sign in to Tailscale"
				description="Without an auth key, the node shows a link to sign in with."
				submit="Sign in"
				action={(form) =>
					send("/api/v1/tailscale/login", form, {
						auth_key: field(form, "auth_key"),
						control_url: field(form, "control_url"),
					})}
			>
				<Field label="Auth key" name="auth_key" autocomplete="off" hint="Optional. From your tailnet's admin console. Used once, not kept." />
				<details class="text-sm">
					<summary class="cursor-pointer text-muted-foreground">More</summary>
					<div class="mt-3">
						<Field
							label="Control server"
							name="control_url"
							placeholder="https://headscale.example.com"
							hint="Your own, such as Headscale's. Empty for Tailscale's."
						/>
					</div>
				</details>
				<CurrentPassword />
			</FormDialog>
		{/if}
		{#if status && dialog === "settings"}
			<TailscaleSettings
				{status}
				onclose={() => (dialog = null)}
				save={(form, extra) => send("/api/v1/tailscale/settings", form, extra)}
			/>
		{/if}
		<FormDialog
			bind:open={() => dialog === "logout", (open) => (dialog = open ? "logout" : null)}
			title="Sign out of Tailscale?"
			description="The node leaves your tailnet, and joins again only with a new sign-in.{losesPage}"
			submit="Sign out"
			destructive
			action={(form) => send("/api/v1/tailscale/logout", form)}
		/>
		<FormDialog
			bind:open={() => dialog === "off", (open) => (dialog = open ? "off" : null)}
			title="Turn off Tailscale?"
			description="The sign-in is kept for when it's turned on again.{losesPage}"
			submit="Turn off"
			destructive
			action={(form) => send("/api/v1/tailscale/off", form)}
		/>
		<DomainSection />
	</Panel>
{/if}
