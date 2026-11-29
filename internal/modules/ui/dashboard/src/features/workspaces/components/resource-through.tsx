import type * as c from "@/types/api"

/** Through is how a service reaches a resource: the env variables that read it, and where it mounts a volume. */
export function Through({ use: u }: { use: c.ResourceUse }) {
  return (
    <div className="flex flex-col gap-0.5">
      {u.vars?.map((v) => (
        <span key={v.name} className="flex items-baseline gap-2">
          <code className="font-mono text-xs">{v.name}</code>
          <span className="text-xs text-muted-foreground">{`\${${u.resource}.${v.attr}}`}</span>
        </span>
      ))}
      {u.mount && (
        <span className="flex items-baseline gap-2">
          <span className="text-xs text-muted-foreground">mounted at</span>
          <code className="font-mono text-xs">{u.mount}</code>
        </span>
      )}
    </div>
  )
}
