import { ArrowUpRightIcon, DownloadIcon } from "lucide-react"

import * as c from "@/types/api"
import { Tag, type Tone } from "@/components/tone-tag"
import { Button } from "@/components/ui/button"
import { DialogDescription, DialogFooter, DialogHeader, DialogTitle } from "@/components/ui/dialog"
import { CopyCommand } from "@/components/updates/copy-command.block"
import { formatSince } from "@/utils/time"

const kinds: Partial<Record<c.ReleaseNoteKind, { label: string; tone: Tone }>> = {
  [c.NoteNew]: { label: "New", tone: "ok" },
  [c.NoteFixed]: { label: "Fixed", tone: "sky" },
  [c.NoteDeprecated]: { label: "Deprecated", tone: "amber" },
  [c.NoteRemoved]: { label: "Removed", tone: "bad" },
}

interface ReleaseNotesProps {
  current: string
  /** news are the releases newer than current, the newest first. */
  news: c.Release[]
  homebrew: boolean
  onUpdate: () => void
}

/** ReleaseNotes says what each release since the user's changes, and offers the update. */
export function ReleaseNotes({ current, news, homebrew, onUpdate }: ReleaseNotesProps) {
  return (
    <>
      <DialogHeader>
        <DialogTitle>localspace {news[0]?.version} is out</DialogTitle>
        <DialogDescription>You have {current}. Here is what changes when you update.</DialogDescription>
      </DialogHeader>
      <div className="-mx-1 flex max-h-[50svh] flex-col gap-6 overflow-y-auto px-1">
        {news.map((r) => (
          <ReleaseSection key={r.version} release={r} />
        ))}
      </div>
      {homebrew && (
        <div className="flex flex-col gap-2 rounded-lg border bg-muted/40 p-3">
          <span className="text-sm">You installed localspace with Homebrew. To update, run this in a terminal:</span>
          <CopyCommand command="brew upgrade localspace" />
        </div>
      )}
      <DialogFooter>
        <Button variant="outline" asChild>
          <a href="https://github.com/sanlilab/localspace/releases" target="_blank" rel="noreferrer">
            All releases
            <ArrowUpRightIcon data-icon="inline-end" />
          </a>
        </Button>
        {!homebrew && (
          <Button onClick={onUpdate}>
            <DownloadIcon data-icon="inline-start" />
            Update now
          </Button>
        )}
      </DialogFooter>
    </>
  )
}

function ReleaseSection({ release: r }: { release: c.Release }) {
  const notes = r.notes ?? []

  return (
    <section className="flex flex-col gap-3">
      <h3 className="flex items-baseline gap-2 text-sm font-semibold">
        {r.version}
        <span className="text-xs font-normal text-muted-foreground">{formatSince(r.published)}</span>
      </h3>
      {notes.length === 0 && (
        <p className="text-sm text-muted-foreground">
          This release has no notes here.{" "}
          <a href={r.url} target="_blank" rel="noreferrer" className="underline underline-offset-2">
            See it on GitHub
          </a>
        </p>
      )}
      <ul className="flex flex-col gap-3">
        {notes.map((n) => (
          <li key={n.title} className="grid grid-cols-[5.5rem_1fr] items-start gap-x-3 text-sm">
            <Tag tone={kinds[n.kind]?.tone ?? "sky"}>{kinds[n.kind]?.label ?? n.kind}</Tag>
            <span>
              <span className="block font-medium">
                <WithCode text={n.title} />
              </span>
              {n.text !== undefined && (
                <span className="text-muted-foreground">
                  <WithCode text={n.text} />
                </span>
              )}
            </span>
          </li>
        ))}
      </ul>
    </section>
  )
}

/** WithCode shows what stands between backticks as code. */
function WithCode({ text }: { text: string }) {
  return text.split("`").map((part, i) => (i % 2 === 1 ? <code key={`${String(i)}${part}`}>{part}</code> : part))
}
