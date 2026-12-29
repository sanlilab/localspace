import { CheckIcon, ChevronsUpDownIcon, FolderIcon, GitBranchIcon } from "lucide-react"
import { useState } from "react"

import { Button } from "@/components/ui/button"
import { Command, CommandEmpty, CommandGroup, CommandInput, CommandItem, CommandList } from "@/components/ui/command"
import { Popover, PopoverContent, PopoverTrigger } from "@/components/ui/popover"
import { cn } from "cn"

interface BranchPickerProps {
  id: string
  /** value is the chosen branch or checkout path; empty takes fallback. */
  value: string
  onChange: (value: string) => void
  branches: string[]
  /** fallback is what an empty value takes, shown in its place. */
  fallback: string
  /** matched says that the match word found the fallback, which is else the default of the template. */
  matched: boolean
}

/** isPath tells a checkout path from a branch name, as the core does: paths start with /, ~/, ./ or ../. */
function isPath(ref: string) {
  return ref.startsWith("/") || ref.startsWith("~/") || ref.startsWith("./") || ref.startsWith("../")
}

/**
 * BranchPicker picks one of a repo's branches, read from git, or takes what is typed: another branch, or the path of a
 * checkout to use as it is.
 */
export function BranchPicker({ id, value, onChange, branches, fallback, matched }: BranchPickerProps) {
  const [open, setOpen] = useState(false)
  const [typed, setTyped] = useState("")
  const pick = (v: string) => {
    onChange(v)
    setTyped("")
    setOpen(false)
  }
  const custom = typed.trim()
  const why = matched ? "match" : "default"

  return (
    <Popover open={open} onOpenChange={setOpen}>
      <PopoverTrigger asChild>
        <Button id={id} variant="outline" className="w-full justify-between">
          <span className={cn("flex min-w-0 items-center gap-2 truncate", value === "" && "text-muted-foreground")}>
            {isPath(value) ? <FolderIcon /> : <GitBranchIcon />}
            {value === "" ? `${fallback} (${why})` : value}
          </span>
          <ChevronsUpDownIcon className="opacity-50" />
        </Button>
      </PopoverTrigger>
      <PopoverContent className="w-(--radix-popover-trigger-width) p-0" align="start">
        <Command>
          <CommandInput placeholder="A branch, or a checkout path" value={typed} onValueChange={setTyped} />
          <CommandList>
            <CommandEmpty>No branch has that name.</CommandEmpty>
            <CommandGroup heading="Branches">
              <CommandItem
                value={`default ${fallback}`}
                onSelect={() => {
                  pick("")
                }}
              >
                <CheckIcon className={cn(value !== "" && "opacity-0")} />
                {fallback} <span className="text-muted-foreground">{why}</span>
              </CommandItem>
              {branches
                .filter((b) => b !== fallback)
                .map((b) => (
                  <CommandItem
                    key={b}
                    value={b}
                    onSelect={() => {
                      pick(b)
                    }}
                  >
                    <CheckIcon className={cn(value !== b && "opacity-0")} />
                    {b}
                  </CommandItem>
                ))}
            </CommandGroup>
            {custom !== "" && !branches.includes(custom) && (
              <CommandGroup heading={isPath(custom) ? "Checkout" : "Other"} forceMount>
                <CommandItem
                  value={`use ${custom}`}
                  forceMount
                  onSelect={() => {
                    pick(custom)
                  }}
                >
                  {isPath(custom) ? <FolderIcon /> : <GitBranchIcon />}
                  Use {custom}
                </CommandItem>
              </CommandGroup>
            )}
          </CommandList>
        </Command>
      </PopoverContent>
    </Popover>
  )
}
