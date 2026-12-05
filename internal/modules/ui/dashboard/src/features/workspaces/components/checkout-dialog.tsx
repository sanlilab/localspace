import { useState, type ReactNode } from "react"

import {
  AlertDialog,
  AlertDialogCancel,
  AlertDialogContent,
  AlertDialogDescription,
  AlertDialogFooter,
  AlertDialogHeader,
  AlertDialogTitle,
} from "@/components/ui/alert-dialog"
import { Button } from "@/components/ui/button"
import { Checkbox } from "@/components/ui/checkbox"
import { Field, FieldLabel } from "@/components/ui/field"
import { BusyIcon, Spinner } from "@/components/ui/spinner"
import { useCheckout, useCheckoutPlan, useReleaseCheckout } from "@/features/workspaces/api/checkout"
import type * as c from "@/types/api"
import { toasts } from "@/lib/toasts"
import { cn } from "cn"

interface DialogProps {
  open: boolean
  onOpenChange: (open: boolean) => void
}

/**
 * CheckoutDialog is lo checkout after the user has seen its plan: which ports on 127.0.0.1 it takes and which aliases
 * it points at the workspace, from which workspace, and which ports it skips and frees. A port a program localspace
 * did not start holds keeps it from running. A template with aliases offers to move the aliases only, as --hosts does.
 */
export function CheckoutDialog({ name, open, onOpenChange }: DialogProps & { name: string }) {
  const [hosts, setHosts] = useState(false)
  const plan = useCheckoutPlan(name, hosts, open)
  const checkout = useCheckout(name, hosts)
  const busy = plan.data?.ports.filter((p) => p.busyBy) ?? []
  const hasAliases = hosts || (plan.data?.aliases.length ?? 0) > 0

  return (
    <AlertDialog open={open} onOpenChange={onOpenChange}>
      <AlertDialogContent className="sm:max-w-lg">
        <AlertDialogHeader>
          <AlertDialogTitle>
            Check out {hosts ? "aliases" : "ports"} for {name}?
          </AlertDialogTitle>
          <AlertDialogDescription>
            {hosts ? "These fixed host names" : "These ports on 127.0.0.1 and fixed host names"} will reach {name}
            &apos;s services, for apps with hard-coded ports or OAuth callback URLs. Whatever reaches them now stops
            reaching it. Every workspace keeps its own URL, and the workspace that had them keeps running.
          </AlertDialogDescription>
        </AlertDialogHeader>
        {hasAliases && (
          <Field orientation="horizontal">
            <Checkbox
              id="checkout-hosts"
              checked={hosts}
              onCheckedChange={(v) => {
                setHosts(v === true)
              }}
            />
            <FieldLabel htmlFor="checkout-hosts">Move only the aliases, not the ports</FieldLabel>
          </Field>
        )}
        {plan.isPending && <Spinner className="mx-auto" />}
        {plan.error && <Note tone="error">{plan.error.message}</Note>}
        {plan.data && <PlanList plan={plan.data} />}
        <AlertDialogFooter>
          <AlertDialogCancel>Cancel</AlertDialogCancel>
          <Button
            disabled={!plan.data || busy.length > 0 || checkout.isPending}
            onClick={() => {
              checkout.mutate(
                undefined,
                toasts(
                  (r) =>
                    `${r.workspace} now has ${[...r.ports.map((p) => String(p.port)), ...r.aliases.map((a) => a.host)].join(", ")}`,
                  () => {
                    onOpenChange(false)
                  }
                )
              )
            }}
          >
            <BusyIcon busy={checkout.isPending} data-icon="inline-start" />
            Check out
          </Button>
        </AlertDialogFooter>
      </AlertDialogContent>
    </AlertDialog>
  )
}

function PlanList({ plan }: { plan: c.CheckoutPlan }) {
  return (
    <ul className="flex flex-col gap-2 text-sm">
      {plan.ports.map((p) => (
        <li key={p.port} className="flex flex-col gap-1">
          <span>
            <code className="font-mono">127.0.0.1:{p.port}</code> → {plan.workspace}/{p.unit}
          </span>
          {p.from && (
            <Note tone="warning">
              Taken from {p.from.workspace}/{p.from.unit}, which stops answering on it.
            </Note>
          )}
          {p.busyBy && (
            <Note tone="error">
              In use by {p.busyBy}, which localspace did not start. Stop it to check the port out; localspace never
              stops it.
            </Note>
          )}
        </li>
      ))}
      {plan.aliases.map((a) => (
        <li key={a.host} className="flex flex-col gap-1">
          <span>
            <code className="font-mono">{a.host}</code> → {plan.workspace}/{a.service}
          </span>
          {a.from && (
            <Note tone="warning">
              Taken from {a.from.workspace}/{a.from.service}, which keeps running at its own URL.
            </Note>
          )}
        </li>
      ))}
      {(plan.released ?? []).map((h) => (
        <li key={h.port}>
          <Note tone="warning">
            <code className="font-mono">127.0.0.1:{h.port}</code> is freed and stops reaching {h.workspace}/{h.unit}.
          </Note>
        </li>
      ))}
      {(plan.releasedAliases ?? []).map((h) => (
        <li key={h.host}>
          <Note tone="warning">
            <code className="font-mono">{h.host}</code> is freed and stops reaching {h.workspace}/{h.service}.
          </Note>
        </li>
      ))}
      {(plan.skipped ?? []).map((s) => (
        <li key={s.port} className="text-muted-foreground">
          Skipped {s.port}: {s.units.join(", ")} all listen on it; give them different ports in the template to check it
          out.
        </li>
      ))}
    </ul>
  )
}

/** ReleaseDialog is lo checkout --release after the user has seen what stops reaching the workspace. */
export function ReleaseDialog({ held, open, onOpenChange }: DialogProps & { held: c.Held }) {
  const release = useReleaseCheckout()

  return (
    <AlertDialog open={open} onOpenChange={onOpenChange}>
      <AlertDialogContent>
        <AlertDialogHeader>
          <AlertDialogTitle>Release the checked out ports and aliases?</AlertDialogTitle>
          <AlertDialogDescription>
            These ports on 127.0.0.1 and fixed host names stop reaching the workspace; whatever uses them, such as an
            OAuth callback, stops reaching it. The workspace keeps running at its own URL and on its own ports.
          </AlertDialogDescription>
        </AlertDialogHeader>
        <ul className="flex flex-col gap-1 text-sm">
          {held.ports.map((h) => (
            <li key={h.port}>
              <code className="font-mono">127.0.0.1:{h.port}</code> stops reaching {h.workspace}/{h.unit}
            </li>
          ))}
          {held.aliases.map((h) => (
            <li key={h.host}>
              <code className="font-mono">{h.host}</code> stops reaching {h.workspace}/{h.service}
            </li>
          ))}
        </ul>
        <AlertDialogFooter>
          <AlertDialogCancel>Cancel</AlertDialogCancel>
          <Button
            variant="destructive"
            disabled={release.isPending}
            onClick={() => {
              release.mutate(
                undefined,
                toasts(
                  (freed) =>
                    `Released ${[...freed.ports.map((h) => String(h.port)), ...freed.aliases.map((h) => h.host)].join(", ") || "nothing"}`,
                  () => {
                    onOpenChange(false)
                  }
                )
              )
            }}
          >
            <BusyIcon busy={release.isPending} data-icon="inline-start" />
            Release
          </Button>
        </AlertDialogFooter>
      </AlertDialogContent>
    </AlertDialog>
  )
}

/** Note is a line the user should read before confirming. */
function Note({ tone, children }: { tone: "warning" | "error"; children: ReactNode }) {
  return (
    <p
      className={cn(
        "rounded-md px-2 py-1 text-xs",
        tone === "warning" && "bg-amber-50 text-amber-800 dark:bg-amber-500/10 dark:text-amber-300",
        tone === "error" && "bg-red-50 text-red-700 dark:bg-red-500/10 dark:text-red-300"
      )}
    >
      {children}
    </p>
  )
}
