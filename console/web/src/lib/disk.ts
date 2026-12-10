// The data disk's question (docs/console.md, The data disk): an NVMe the node hasn't accepted isn't mounted until
// someone keeps or erases what's on it (components/DiskQuestion.svelte), at claim and on System.
import { bytes } from "./format.ts"
import type { DiskStatus } from "./types.ts"

export const needsAnswer = (disk: DiskStatus) => disk.state === "undecided" || disk.state === "foreign"

export const diskTitle = (disk: DiskStatus) =>
	disk.state === "foreign" ? "This node's disk isn't set up" : "This node has a disk from before"

/** What's on a disk from before, in a sentence. */
export function describeDisk(disk: DiskStatus): string {
	const used = disk.used > 0 ? `about ${bytes(disk.used)}` : "data"
	return `The NVMe has ${used} on it from before this node was flashed or reset.`
}
