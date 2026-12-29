/** shown is how many names the cell has room for. */
const shown = 2

/** NeededBy says why a service of a profile is there: it lists the profile, or the services that need it. */
export function NeededBy({ by }: { by: string[] }) {
  if (by.length === 0) {
    return <span className="text-muted-foreground">in the profile</span>
  }

  const more = by.length > shown ? ` +${String(by.length - shown)}` : ""

  return (
    <span className="text-muted-foreground" title={by.join(", ")}>
      {by.slice(0, shown).join(", ")}
      {more}
    </span>
  )
}
