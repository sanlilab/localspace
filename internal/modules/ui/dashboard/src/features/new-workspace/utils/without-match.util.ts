import type * as c from "@/types/api"
import { andList } from "@/utils/names.util"

/** named is how many repositories the text names before it counts them. */
const named = 3

/**
 * withoutMatch says in which of the repositories the match word found no branch, so that they take the branch that the
 * template says; null when there is none. A repository with a problem has a text of its own.
 */
export function withoutMatch(match: string, repos: c.RepoBranches[]) {
  const missed = repos.filter((b) => !b.matched && b.default !== "")

  if (match === "" || missed.length === 0) {
    return null
  }

  if (missed.length === 1) {
    return `No branch with ${match} in ${missed[0].repo}: it takes ${missed[0].default}, as the template says.`
  }

  const where =
    missed.length === repos.length
      ? "any repo"
      : missed.length > named
        ? `${String(missed.length)} of ${String(repos.length)} repos`
        : andList(missed.map((b) => b.repo))

  return `No branch with ${match} in ${where}: they take the branch that the template says.`
}
