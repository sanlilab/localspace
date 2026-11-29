import { formatSince } from "@/utils/time"

/** Since is how long ago a time was, with the time itself in its tooltip. */
export function Since({ at }: { at: string }) {
  return <span title={new Date(at).toLocaleString()}>{formatSince(at)}</span>
}
