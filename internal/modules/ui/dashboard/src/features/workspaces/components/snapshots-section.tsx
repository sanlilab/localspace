import { CameraIcon, EllipsisIcon } from "lucide-react"
import { useState } from "react"

import type * as c from "@/types/api"
import { Confirm } from "@/components/confirm-dialog"
import { Since } from "@/components/since"
import { Button } from "@/components/ui/button"
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from "@/components/ui/dialog"
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuLabel,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
} from "@/components/ui/dropdown-menu"
import { Input } from "@/components/ui/input"
import { BusyIcon } from "@/components/ui/spinner"
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "@/components/ui/table"
import { removeSnapshot, restoreSnapshot, useSnapshots, useTakeSnapshot } from "@/features/workspaces/api/snapshots"
import { formatBytes } from "@/lib/usage"

/** pending is the change a snapshot's menu asked for, until the user confirms it. */
type Pending = { kind: "restore"; snapshot: string; resources: string[] } | { kind: "remove"; snapshot: string }

/** SnapshotsSection lists a workspace's snapshots, `lo snapshot ls`, with Take snapshot, a restore menu and delete. */
export function SnapshotsSection({ workspace }: { workspace: string }) {
  const snapshots = useSnapshots(workspace)
  const [pending, setPending] = useState<Pending | null>(null)
  const [taking, setTaking] = useState(false)

  return (
    <section className="flex flex-col gap-2 border-t pt-4">
      <div className="flex items-center justify-between gap-2 px-(--card-spacing)">
        <h3 className="text-sm font-medium">Snapshots</h3>
        <Button
          variant="outline"
          size="sm"
          onClick={() => {
            setTaking(true)
          }}
        >
          <CameraIcon data-icon="inline-start" />
          Take snapshot
        </Button>
      </div>
      {snapshots.data?.length === 0 && (
        <p className="px-(--card-spacing) text-sm text-muted-foreground">
          No snapshots. A snapshot saves the data of the resources, to put it back later.
        </p>
      )}
      {snapshots.data !== undefined && snapshots.data.length > 0 && (
        <Table>
          <TableHeader>
            <TableRow>
              <TableHead>Name</TableHead>
              <TableHead>Taken</TableHead>
              <TableHead>Size</TableHead>
              <TableHead>Resources</TableHead>
              <TableHead className="w-0" />
            </TableRow>
          </TableHeader>
          <TableBody>
            {snapshots.data.map((s) => (
              <SnapshotRow key={s.name} snapshot={s} onPick={setPending} />
            ))}
          </TableBody>
        </Table>
      )}
      <TakeSnapshot workspace={workspace} open={taking} onOpenChange={setTaking} />
      {pending && (
        <Confirm
          open
          onOpenChange={(o) => {
            if (!o) {
              setPending(null)
            }
          }}
          title={
            pending.kind === "restore"
              ? `Restore ${pending.resources.join(", ") || "all resources"} from ${pending.snapshot}?`
              : `Delete ${pending.snapshot}?`
          }
          description={
            pending.kind === "restore"
              ? "The services that use the resources stop, the data is replaced, and the services start again. What the resources hold now is lost."
              : "The saved data is deleted. The resources are not changed."
          }
          action={pending.kind === "restore" ? "Restore" : "Delete"}
          run={async () => {
            if (pending.kind === "restore") {
              await restoreSnapshot(workspace, pending.snapshot, pending.resources)

              return `Snapshot ${pending.snapshot} restored`
            }

            await removeSnapshot(workspace, pending.snapshot)

            return `Snapshot ${pending.snapshot} deleted`
          }}
        />
      )}
    </section>
  )
}

function SnapshotRow({ snapshot: s, onPick }: { snapshot: c.Snapshot; onPick: (p: Pending) => void }) {
  const saved = s.resources.filter((r) => !r.skipped)
  const skipped = s.resources.filter((r) => r.skipped)

  return (
    <TableRow>
      <TableCell className="font-medium">{s.name}</TableCell>
      <TableCell className="text-muted-foreground">
        <Since at={s.created} />
      </TableCell>
      <TableCell className="tabular-nums">{formatBytes(s.size)}</TableCell>
      <TableCell>
        <span>{saved.map((r) => r.name).join(", ")}</span>
        {skipped.length > 0 && (
          <span
            className="ml-2 text-xs text-muted-foreground"
            title={skipped.map((r) => `${r.name}: ${r.skipped ?? ""}`).join("\n")}
          >
            {skipped.length} skipped
          </span>
        )}
      </TableCell>
      <TableCell>
        <div className="flex justify-end">
          <DropdownMenu>
            <DropdownMenuTrigger asChild>
              <Button variant="ghost" size="icon-sm" aria-label={`Actions of snapshot ${s.name}`}>
                <EllipsisIcon />
              </Button>
            </DropdownMenuTrigger>
            <DropdownMenuContent align="end">
              <DropdownMenuLabel>Restore</DropdownMenuLabel>
              <DropdownMenuItem
                onSelect={() => {
                  onPick({ kind: "restore", snapshot: s.name, resources: [] })
                }}
              >
                All resources
              </DropdownMenuItem>
              {saved.map((r) => (
                <DropdownMenuItem
                  key={r.name}
                  onSelect={() => {
                    onPick({ kind: "restore", snapshot: s.name, resources: [r.name] })
                  }}
                >
                  Only {r.name}
                </DropdownMenuItem>
              ))}
              <DropdownMenuSeparator />
              <DropdownMenuItem
                variant="destructive"
                onSelect={() => {
                  onPick({ kind: "remove", snapshot: s.name })
                }}
              >
                Delete snapshot
              </DropdownMenuItem>
            </DropdownMenuContent>
          </DropdownMenu>
        </div>
      </TableCell>
    </TableRow>
  )
}

interface TakeSnapshotProps {
  workspace: string
  open: boolean
  onOpenChange: (open: boolean) => void
}

/** TakeSnapshot asks for a name, and saves the data of every resource; without a name it is the time. */
function TakeSnapshot({ workspace, open, onOpenChange }: TakeSnapshotProps) {
  const [name, setName] = useState("")
  const take = useTakeSnapshot(workspace)

  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent>
        <form
          className="flex flex-col gap-4"
          onSubmit={(e) => {
            e.preventDefault()
            take.mutate(name.trim(), {
              onSuccess: () => {
                setName("")
                onOpenChange(false)
              },
            })
          }}
        >
          <DialogHeader>
            <DialogTitle>Take a snapshot</DialogTitle>
            <DialogDescription>
              It saves the data of every resource that runs. A resource that cannot be saved is skipped.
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
          <DialogFooter>
            <Button type="submit" disabled={take.isPending}>
              <BusyIcon busy={take.isPending} data-icon="inline-start" />
              Take snapshot
            </Button>
          </DialogFooter>
        </form>
      </DialogContent>
    </Dialog>
  )
}
