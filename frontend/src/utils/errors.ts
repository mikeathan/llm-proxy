// Shared error-to-message coercion. Components/services must never read
// `error.message` off an untyped `any`; normalize with errorMessage() instead
// so UI copy ("cause + next action") can rely on a string.
export const UNKNOWN_ERROR_MESSAGE = 'Unexpected error'

/** The sentence for a change that needed the passphrase and did not get it, so the raw `reauth_required` is never shown. */
export const PASSPHRASE_NOT_ENTERED = 'Nothing was changed: the passphrase was not entered.'

export function errorMessage(error: unknown, fallback: string = UNKNOWN_ERROR_MESSAGE): string {
  if (error instanceof Error && error.message) return error.message
  if (typeof error === 'string' && error) return error
  return fallback
}
