import { DialogDescription, DialogHeader, DialogTitle } from "@/components/ui/dialog"

/** UpdateLeft is an update that is installed while the old dashboard still runs: notes say what the user does next. */
export function UpdateLeft({ version, notes }: { version: string; notes: string[] }) {
  return (
    <>
      <DialogHeader>
        <DialogTitle>{version} is installed</DialogTitle>
        <DialogDescription>This page still comes from the old version.</DialogDescription>
      </DialogHeader>
      <ul className="flex flex-col gap-2 rounded-lg border bg-muted/40 p-3 text-sm">
        {notes.map((n) => (
          <li key={n} className="break-words">
            {n}
          </li>
        ))}
      </ul>
    </>
  )
}
