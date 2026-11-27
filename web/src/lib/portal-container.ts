import { createContext, useContext } from "react"

/**
 * PortalContainer is where floating content (popovers, selects, menus, tooltips) goes instead of the page's body:
 * an element on full screen, outside of which nothing shows.
 */
export const PortalContainer = createContext<HTMLElement | undefined>(undefined)

/** usePortalContainer is the container floating content goes in; undefined means the page's body. */
export function usePortalContainer() {
  return useContext(PortalContainer)
}
