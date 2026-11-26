/**
 * decode reads JSON the server wrote from its typed contract. make types generates contract.ts from the Go types,
 * so both sides agree on the shape; this is the one place that trusts it, so callers need no assertions.
 */
// oxlint-disable-next-line typescript/no-unnecessary-type-parameters -- T names the contract type the caller expects.
export function decode<T>(text: string): T {
  // oxlint-disable-next-line typescript/no-unsafe-type-assertion -- the contract types the body, see above.
  return JSON.parse(text) as T
}
