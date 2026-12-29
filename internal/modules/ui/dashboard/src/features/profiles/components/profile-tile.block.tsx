import { LayersIcon } from "lucide-react"

import { cn } from "cn"

/** ProfileTile is the icon of a profile, in the tile that a template's has. */
export function ProfileTile({ large = false }: { large?: boolean }) {
  return (
    <span
      className={cn(
        "flex shrink-0 items-center justify-center rounded-lg bg-indigo-500/10 text-indigo-600 dark:text-indigo-400",
        large ? "size-10" : "size-8"
      )}
    >
      <LayersIcon className={large ? "size-5" : "size-4"} />
    </span>
  )
}
