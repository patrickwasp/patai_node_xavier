/** What a sign-in answers the node's sign-in page (internal/api/accounts.go, signedIn). */
export type SignedIn = {
  person: { name: string; role: string }
  must_change_password: boolean
  recovery_codes?: string[]
}

/**
 * Where the sign-in page goes after a sign-in. An owner's recovery codes come first, before a new password: the node
 * gives them once and counts them as given, while a password still to choose waits for the next visit, so a tab closed
 * between the two loses nothing.
 */
export function afterSignIn(result: SignedIn): "codes" | "choose" | "leave" {
  if (result.recovery_codes?.length) return "codes"
  return afterCodes(result)
}

/** Where it goes once the owner has saved their codes, or when there were none. */
export function afterCodes(result: SignedIn): "choose" | "leave" {
  return result.must_change_password ? "choose" : "leave"
}
