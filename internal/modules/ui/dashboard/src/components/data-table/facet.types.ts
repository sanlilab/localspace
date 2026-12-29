/** FacetMenu is a menu above a table that narrows its rows to the values chosen in it. */
export interface FacetMenu {
  id: string
  /** label names the menu to a screen reader. */
  label: string
  /** all is the menu's entry that lets every row through, such as "All statuses". */
  all: string
  options: string[]
  /** several lets the menu hold more than one choice. */
  several?: boolean
  /** chosen are the values that let a row through; none lets every row through. */
  chosen: string[]
  onChange: (chosen: string[]) => void
}
