import { useState } from "react"

import type * as c from "@/api/contract"
import { cn } from "@/lib/utils"

/** Tile colors for repositories without a picture; the same name always gets the same one. */
const tiles = [
  "bg-sky-600",
  "bg-violet-600",
  "bg-emerald-600",
  "bg-amber-600",
  "bg-rose-600",
  "bg-indigo-600",
  "bg-teal-600",
]

function initials(name: string) {
  const parts = name.split(/[-_.\s]+/u).filter((p) => p !== "")

  return (parts.length > 1 ? parts[0][0] + parts[1][0] : name.slice(0, 2)).toUpperCase()
}

function tileOf(name: string) {
  let h = 0
  for (const ch of name) {
    h = (h * 31 + (ch.codePointAt(0) ?? 0)) >>> 0
  }

  return tiles[h % tiles.length]
}

interface RepoAvatarProps {
  /** remote is where the repository is hosted; name stands in when it says nothing. */
  remote?: c.Remote
  name: string
  className?: string
}

/**
 * RepoAvatar is a repository's picture: its owner's avatar when the host serves one (GitHub), else a colored tile
 * with its initials, as code hosts and Orca show repositories.
 */
export function RepoAvatar({ remote, name, className }: RepoAvatarProps) {
  const [failed, setFailed] = useState(false)
  const size = cn("size-6 shrink-0 rounded-md", className)
  const label = remote?.owner ? `${remote.owner}/${remote.name}` : name

  if (remote?.avatar && !failed) {
    return (
      <img
        src={remote.avatar}
        alt={label}
        title={label}
        className={cn(size, "bg-muted object-cover")}
        onError={() => {
          setFailed(true)
        }}
      />
    )
  }

  return (
    <span
      title={label}
      aria-label={label}
      className={cn(
        size,
        "grid place-items-center text-[0.6rem] font-semibold text-white",
        tileOf(remote?.name ?? name)
      )}
    >
      {initials(remote?.name ?? name)}
    </span>
  )
}
