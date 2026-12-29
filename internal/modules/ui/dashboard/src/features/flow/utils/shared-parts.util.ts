/** sharedParts splits the name of a shared instance, identity@main, into its service and its ref. */
export function sharedParts(name: string): { service: string; ref: string } {
  const at = name.indexOf("@")

  return at === -1 ? { service: name, ref: "" } : { service: name.slice(0, at), ref: name.slice(at + 1) }
}
