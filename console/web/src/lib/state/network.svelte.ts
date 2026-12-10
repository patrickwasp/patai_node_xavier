// The node's network, read once for the whole page: the banner and System's ports both use it. A change being tried
// (a network trial) is followed when the page loses the node, which is expected when its address changes, and how it
// ended is kept to say. While a trial is on, losing the node isn't a reason to leave for the sign-in page.
import type { NetworkLast, NetworkPort, NetworkStatus, NetworkTrial } from "../types.ts"
import { api, ApiError, holdSignIn, plainError } from "./api.ts"
import { resource } from "./cache.svelte.ts"

export const NETWORK = "/api/v1/network"

class Network {
	/** The change being tried, as last heard. */
	trial = $state<NetworkTrial | null>(null)
	/** When it goes back by itself, by this browser's clock. */
	deadline = $state(0)
	/** The page lost the node while a change was tried. */
	lost = $state(false)
	/** How the last change this page followed ended, until dismissed. */
	ended = $state<NetworkLast | null>(null)
	private seen: string | null = null
	// Goes up when this page starts a trial, so an answer to a question asked before then is ignored.
	private turn = 0
	private release: (() => void) | null = null

	get status(): NetworkStatus | undefined {
		return resource<NetworkStatus>(NETWORK).data
	}

	/** Takes in an answer, from the page's first data or a look. */
	take(next: NetworkStatus) {
		this.lost = false
		this.trial = next.trial
		if (next.trial) {
			this.seen = next.trial.id
			this.deadline = Date.now() + next.trial.left_s * 1000
			this.release ??= holdSignIn()
		} else {
			if (this.seen && next.last?.id === this.seen) this.ended = next.last
			this.seen = null
			this.release?.()
			this.release = null
		}
	}

	/** Looks again: quickly, so a node that has gone isn't waited on for long. */
	async look() {
		const asked = this.turn
		const r = resource<NetworkStatus>(NETWORK)
		try {
			const next = await api<NetworkStatus>(NETWORK, { timeoutMs: 8_000 })
			if (asked !== this.turn) return
			r.set(next)
			this.take(next)
		} catch (failure) {
			if (asked !== this.turn) return
			r.error = plainError(failure)
			if (this.seen && failure instanceof ApiError && (failure.status === 0 || failure.code === "login")) this.lost = true
		}
	}

	/** This page started a change: the banner follows it at once. The trial comes with the answer, as a look could
	 * lose the race with the switch, and leave this page without the new address to send its owner to. */
	started(next: NetworkTrial) {
		this.turn += 1
		this.seen = next.id
		this.trial = next
		this.deadline = Date.now() + next.left_s * 1000
		this.release ??= holdSignIn()
		void this.look()
	}

	dismiss() {
		this.ended = null
	}
}

export const network = new Network()

export function portLabel(status: NetworkStatus | undefined, id: string): string {
	return status?.ports.find((port) => port.id === id)?.label ?? id
}

/** Whether the request came in on this port, as far as the node can say. */
export function reachedThrough(port: NetworkPort, via: string): boolean {
	return port.addresses.some((address) => address.split("/")[0] === via) || port.link_local === via
}

/** m:ss */
export function clock(seconds: number): string {
	const left = Math.max(0, Math.ceil(seconds))
	return `${Math.floor(left / 60)}:${String(left % 60).padStart(2, "0")}`
}
