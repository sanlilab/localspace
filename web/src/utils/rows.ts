import type { MouseEvent } from "react"

/**
 * stopRowClick goes on the cell of a clickable table row that holds its own buttons: a click there, or in the menu
 * or dialog they open (React bubbles events out of portals too), must not also open the row.
 */
export function stopRowClick(e: MouseEvent) {
  e.stopPropagation()
}
