import { useState } from "react"

import type * as c from "@/types/api"
import { usePaged } from "@/components/data-table/paged.hook"
import { Pager } from "@/components/data-table/pager.block"
import { StatusBadge } from "@/components/status-badge"
import { Button } from "@/components/ui/button"
import { Checkbox } from "@/components/ui/checkbox"
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from "@/components/ui/dialog"
import { Input } from "@/components/ui/input"
import { BusyIcon } from "@/components/ui/spinner"
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "@/components/ui/table"
import { useTakeSnapshot } from "@/features/workspaces/api/snapshots"
import { compareNames } from "@/utils/compare"

interface TakeSnapshotProps {
  workspace: string
  resources: c.ResourceState[]
  open: boolean
  onOpenChange: (open: boolean) => void
}

/** hasOwnData says a resource holds data of this workspace: one that runs elsewhere or is shared holds none. */
function hasOwnData(r: c.ResourceState) {
  return !r.remote && !r.shared
}

/**
 * TakeSnapshot asks for a name and for the resources to save, all of them at first; without a name it is the time.
 * A resource that holds no data of this workspace cannot be chosen.
 */
export function TakeSnapshot({ workspace, resources, open, onOpenChange }: TakeSnapshotProps) {
  const [name, setName] = useState("")
  // left holds the resources the user took out: every resource is chosen until then, one added later too.
  const [left, setLeft] = useState<ReadonlySet<string>>(new Set())
  const take = useTakeSnapshot(workspace)

  const sorted = resources.toSorted((a, b) => compareNames(a.name, b.name))
  const choosable = sorted.filter((r) => hasOwnData(r)).map((r) => r.name)
  const chosen = choosable.filter((n) => !left.has(n))
  const paged = usePaged(sorted, 10)

  const reset = () => {
    setName("")
    setLeft(new Set())
  }

  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent className="sm:max-w-xl">
        <form
          className="flex min-w-0 flex-col gap-4"
          onSubmit={(e) => {
            e.preventDefault()
            // Every resource is asked for as none: lo then saves all of them, as `lo snapshot` without --resource.
            const picked = chosen.length === choosable.length ? [] : chosen
            take.mutate(
              { name: name.trim(), resources: picked },
              {
                onSuccess: () => {
                  reset()
                  onOpenChange(false)
                },
              }
            )
          }}
        >
          <DialogHeader>
            <DialogTitle>Take a snapshot</DialogTitle>
            <DialogDescription>
              It saves the data of the resources you choose. A resource must run to be saved; one that cannot be saved
              is skipped.
            </DialogDescription>
          </DialogHeader>
          <Input
            value={name}
            onChange={(e) => {
              setName(e.target.value)
            }}
            placeholder="Name, such as before-migration (the time when empty)"
            aria-label="Snapshot name"
          />
          <div className="flex flex-col gap-3 rounded-lg border pb-3">
            <Table>
              <TableHeader>
                <TableRow>
                  <TableHead className="w-0">
                    <Checkbox
                      aria-label="Select all resources"
                      disabled={choosable.length === 0}
                      checked={
                        chosen.length === 0 ? false : chosen.length === choosable.length ? true : "indeterminate"
                      }
                      onCheckedChange={(checked) => {
                        setLeft(checked === true ? new Set() : new Set(choosable))
                      }}
                    />
                  </TableHead>
                  <TableHead>Resource</TableHead>
                  <TableHead>Kind</TableHead>
                  <TableHead>Status</TableHead>
                </TableRow>
              </TableHeader>
              <TableBody>
                {paged.rows.map((r) => (
                  <ResourceRow
                    key={r.name}
                    resource={r}
                    chosen={hasOwnData(r) && !left.has(r.name)}
                    onChosen={(on) => {
                      setLeft((prev) => {
                        const next = new Set(prev)
                        if (on) {
                          next.delete(r.name)
                        } else {
                          next.add(r.name)
                        }

                        return next
                      })
                    }}
                  />
                ))}
              </TableBody>
            </Table>
            <Pager {...paged.pager} noun="resources" className="px-2" />
          </div>
          <DialogFooter className="items-center sm:justify-between">
            <span className="text-sm text-muted-foreground tabular-nums">
              {chosen.length} of {choosable.length} selected
            </span>
            <Button type="submit" disabled={take.isPending || chosen.length === 0}>
              <BusyIcon busy={take.isPending} data-icon="inline-start" />
              Take snapshot
            </Button>
          </DialogFooter>
        </form>
      </DialogContent>
    </Dialog>
  )
}

interface ResourceRowProps {
  resource: c.ResourceState
  chosen: boolean
  onChosen: (chosen: boolean) => void
}

function ResourceRow({ resource: r, chosen, onChosen }: ResourceRowProps) {
  const own = hasOwnData(r)
  const id = `snapshot-resource-${r.name}`

  return (
    <TableRow data-state={chosen ? "selected" : undefined}>
      <TableCell>
        <Checkbox
          id={id}
          disabled={!own}
          checked={chosen}
          onCheckedChange={(checked) => {
            onChosen(checked === true)
          }}
        />
      </TableCell>
      <TableCell>
        <label htmlFor={id} className={own ? "font-medium" : "font-medium text-muted-foreground"}>
          {r.name}
        </label>
        {!own && (
          <span className="block text-xs text-muted-foreground">
            {r.shared ? `belongs to shared ${r.shared}` : "runs elsewhere"}
          </span>
        )}
      </TableCell>
      <TableCell className="text-muted-foreground">{r.kind}</TableCell>
      <TableCell>
        <StatusBadge status={r.status} />
      </TableCell>
    </TableRow>
  )
}
