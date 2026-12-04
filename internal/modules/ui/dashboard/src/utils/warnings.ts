/** withWarnings adds the warnings of an up or restart result, such as a service that runs an older command than its template, to the message of its toast. */
export function withWarnings(message: string, warnings?: string[]) {
  return warnings && warnings.length > 0 ? `${message}. ${warnings.join(". ")}` : message
}
