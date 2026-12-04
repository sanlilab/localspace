const names = new Intl.Collator("en", { numeric: true, sensitivity: "base" })

/** compareNames orders names the way people read them: case does not matter and digits count as numbers, so shop-2 comes before shop-10. */
export function compareNames(a: string, b: string) {
  return names.compare(a, b)
}

/**
 * severity lists the statuses of workspaces, services and resources from the worst to the best: what failed, then
 * what exited, what is on its way, what runs only in part, what rests, and what runs.
 */
const severity = [
  "failed",
  "broken",
  "missing",
  "exited",
  "starting",
  "restarting",
  "stopping",
  "partial",
  "stopped",
  "down",
  "created",
  "running",
  "ready",
  "up",
]

/** statusRank is how far down severity a status is; a status it does not list comes after them all. */
function statusRank(status: string) {
  const rank = severity.indexOf(status)

  return rank === -1 ? severity.length : rank
}

/** compareStatus puts the worst status first. */
export function compareStatus(a: string, b: string) {
  return statusRank(a) - statusRank(b) || compareNames(a, b)
}

/** statusesBySeverity lists the distinct statuses of some units, the worst first. */
export function statusesBySeverity(statuses: string[]) {
  return [...new Set(statuses)].toSorted(compareStatus)
}
