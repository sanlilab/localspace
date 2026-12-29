const key = "localspace.updated"

/** keepUpdated remembers, for the page that loads next in this tab, which version it was updated to. */
export function keepUpdated(version: string) {
  sessionStorage.setItem(key, version)
}

/** takeUpdated is the version that keepUpdated remembered, once. */
export function takeUpdated() {
  const version = sessionStorage.getItem(key)
  sessionStorage.removeItem(key)

  return version
}
