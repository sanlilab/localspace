import { ChevronDownIcon } from "lucide-react"

import type { FacetMenu } from "@/components/data-table/facet.types"
import { Button } from "@/components/ui/button"
import {
  DropdownMenu,
  DropdownMenuCheckboxItem,
  DropdownMenuContent,
  DropdownMenuTrigger,
} from "@/components/ui/dropdown-menu"

/** named is how many choices the closed menu names; it counts the others. */
const named = 2

/** FacetChecks is a facet's menu for several choices: it stays open while they are made. */
export function FacetChecks({ menu }: { menu: FacetMenu }) {
  const { chosen } = menu
  const more = chosen.length - named
  const label = chosen.length === 0 ? menu.all : chosen.slice(0, named).join(", ")

  return (
    <DropdownMenu>
      <DropdownMenuTrigger asChild>
        <Button
          variant="outline"
          size="sm"
          className="gap-1.5 text-sm font-normal"
          aria-label={`${menu.label}: ${chosen.join(", ") || menu.all}`}
        >
          <span className="max-w-64 truncate">{label}</span>
          {more > 0 && <span className="text-muted-foreground">+{more}</span>}
          <ChevronDownIcon data-icon="inline-end" className="size-4 text-muted-foreground" />
        </Button>
      </DropdownMenuTrigger>
      <DropdownMenuContent className="w-auto min-w-36">
        <DropdownMenuCheckboxItem
          checked={chosen.length === 0}
          onSelect={keepOpen}
          onCheckedChange={() => {
            menu.onChange([])
          }}
        >
          {menu.all}
        </DropdownMenuCheckboxItem>
        {menu.options.map((o) => (
          <DropdownMenuCheckboxItem
            key={o}
            checked={chosen.includes(o)}
            onSelect={keepOpen}
            onCheckedChange={(on) => {
              menu.onChange(menu.options.filter((v) => (v === o ? on : chosen.includes(v))))
            }}
          >
            {o}
          </DropdownMenuCheckboxItem>
        ))}
      </DropdownMenuContent>
    </DropdownMenu>
  )
}

function keepOpen(e: Event) {
  e.preventDefault()
}
