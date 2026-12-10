// A confirmation about one thing, such as removing a passkey: what it's about, whether it's open, and what went wrong
// the last time. Opening it for something starts clean, and closing it keeps what it's about while it fades out, so it
// never shows the last one's error or an empty name.

export type Confirm<T> = { open: boolean; about: T | null; error: string | null }

export const closed: Confirm<never> = { open: false, about: null, error: null }

/** Asks about this one, with nothing gone wrong yet. */
export const ask = <T>(about: T): Confirm<T> => ({ open: true, about, error: null })

/** Closed, keeping what it was about for the fade. */
export const dismiss = <T>(c: Confirm<T>): Confirm<T> => ({ ...c, open: false })

/** What went wrong, shown in it. */
export const failed = <T>(c: Confirm<T>, error: string): Confirm<T> => ({ ...c, error })
