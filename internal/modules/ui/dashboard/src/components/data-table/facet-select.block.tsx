import type { FacetMenu } from "@/components/data-table/facet.types"
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@/components/ui/select"

/** all stands for no choice, as the menu cannot hold an empty value. */
const all = "all"

/** FacetSelect is a facet's menu for one choice. */
export function FacetSelect({ menu }: { menu: FacetMenu }) {
  return (
    <Select
      value={menu.chosen[0] ?? all}
      onValueChange={(v) => {
        menu.onChange(v === all ? [] : [v])
      }}
    >
      <SelectTrigger size="sm" aria-label={menu.label}>
        <SelectValue />
      </SelectTrigger>
      <SelectContent>
        <SelectItem value={all}>{menu.all}</SelectItem>
        {menu.options.map((o) => (
          <SelectItem key={o} value={o}>
            {o}
          </SelectItem>
        ))}
      </SelectContent>
    </Select>
  )
}
