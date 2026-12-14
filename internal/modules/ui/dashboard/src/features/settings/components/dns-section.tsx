import { zodResolver } from "@hookform/resolvers/zod"
import { PlusIcon, SquareTerminalIcon, TriangleAlertIcon, XIcon } from "lucide-react"
import { useState } from "react"
import { useForm } from "react-hook-form"
import { z } from "zod"

import { usePaged } from "@/components/data-table/paged.hook"
import { Pager } from "@/components/data-table/pager.block"
import { useRefreshSettings } from "@/api/settings"
import { TerminalSession } from "@/components/terminal/shell-view"
import { TextField } from "@/components/text-field"
import { Tag } from "@/components/tone-tag"
import { Alert, AlertDescription, AlertTitle } from "@/components/ui/alert"
import { Button } from "@/components/ui/button"
import { FieldGroup } from "@/components/ui/field"
import { BusyIcon } from "@/components/ui/spinner"
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "@/components/ui/table"
import { useAddDomain } from "@/features/settings/api/settings"
import { Check, Command } from "@/features/settings/components/machine-sections"
import { Section } from "@/features/settings/components/section"
import { toasts } from "@/lib/toasts"
import type * as c from "@/types/api"

/** Session is a command the section runs in a terminal on the page, where sudo asks for the password. */
interface Session {
  key: number
  path: string
  command: string
}

/**
 * DNSSection is localspace's DNS server and the domains it answers: the proxy's domain, where every name is this
 * machine, and the domains added, where only the names workspaces use are, each with the template that asked for it
 * and whether the system's resolver sends it to the server. Setting a resolver up and removing a domain run `lo` in a
 * terminal on the page, since they take sudo; adding a domain does not.
 */
export function DNSSection({ dns }: { dns: c.DNSStatus }) {
  const [session, setSession] = useState<Session | null>(null)
  const refreshSettings = useRefreshSettings()

  const run = (path: string, command: string) => {
    setSession((s) => ({ key: (s?.key ?? 0) + 1, path, command }))
  }

  return (
    <Section
      title="DNS"
      description="localspace's DNS server answers the names of workspaces under the domains below and hands every other name to your system's resolver."
    >
      <div className="flex flex-col gap-4">
        {dns.needed ? (
          <>
            <ul className="flex flex-col gap-2 text-sm">
              <Check
                ok={dns.running}
                label={
                  dns.running
                    ? `The DNS server runs on 127.0.0.1, port ${String(dns.port)}`
                    : `The DNS server is not running; it starts with the proxy, at the next lo up, on 127.0.0.1, port ${String(dns.port)}`
                }
              />
            </ul>
            <Notes notes={dns.notes ?? []} />
            <Domains dns={dns} onRun={run} />
          </>
        ) : (
          <p className="text-sm text-muted-foreground">
            No domain needs the DNS server: the domain is .localhost, which resolves to this machine by itself, or IP
            and port needs no names. Add a domain below, or pick another one under Public URLs.
          </p>
        )}
        {session !== null && (
          <div className="flex flex-col gap-2">
            {dns.runs !== undefined && session.command === dns.setup && (
              <span className="font-mono text-xs break-all text-muted-foreground">It runs: {dns.runs}</span>
            )}
            <TerminalSession
              key={session.key}
              path={session.path}
              command={session.command}
              className="h-56 w-full"
              onEnd={refreshSettings}
            />
            <Button
              variant="outline"
              size="sm"
              className="self-start"
              onClick={() => {
                setSession(null)
              }}
            >
              Close the terminal
            </Button>
          </div>
        )}
        <AddDomain />
      </div>
    </Section>
  )
}

/** Notes warn about domains that work but surprise. */
function Notes({ notes }: { notes: string[] }) {
  if (notes.length === 0) {
    return null
  }

  return (
    <Alert className="border-amber-500/40 bg-amber-50 dark:bg-amber-500/10">
      <TriangleAlertIcon />
      <AlertTitle>Worth knowing</AlertTitle>
      <AlertDescription>
        {notes.map((n) => (
          <p key={n}>{n}</p>
        ))}
      </AlertDescription>
    </Alert>
  )
}

/** Domains is one row per domain the DNS server answers, with what each needs from the user. */
function Domains({ dns, onRun }: { dns: c.DNSStatus; onRun: (path: string, command: string) => void }) {
  const paged = usePaged(dns.domains)

  return (
    <div className="flex flex-col gap-3">
      <Table>
        <TableHeader>
          <TableRow>
            <TableHead>Domain</TableHead>
            <TableHead>Names it answers</TableHead>
            <TableHead>Template</TableHead>
            <TableHead>Your system</TableHead>
            <TableHead className="text-right">
              <span className="sr-only">Actions</span>
            </TableHead>
          </TableRow>
        </TableHeader>
        <TableBody>
          {paged.rows.map((d) => (
            <DomainRow key={d.name} domain={d} setup={dns.setup} onRun={onRun} />
          ))}
        </TableBody>
      </Table>
      <Pager {...paged.pager} noun="domains" className="px-2" />
      {!dns.resolver && dns.setup !== "" && (
        <p className="text-sm text-muted-foreground">
          Setting up writes a resolver file for each domain that needs one, with sudo and your password, once. From your
          own terminal: <Command text={dns.setup} />
        </p>
      )}
    </div>
  )
}

function muted(text: string) {
  return <span className="text-muted-foreground">{text}</span>
}

/** DomainRow is a domain: what it answers, who asked for it, whether the system sends it here, and what to do next. */
function DomainRow({
  domain: d,
  setup,
  onRun,
}: {
  domain: c.DNSDomain
  setup: string
  onRun: (path: string, command: string) => void
}) {
  const proxys = d.default === true

  return (
    <TableRow>
      <TableCell className="align-top font-mono">{proxys ? `.${d.name}` : d.name}</TableCell>
      <TableCell className="align-top whitespace-normal">
        {proxys && muted("Every name")}
        {!proxys && d.names.length === 0 && muted("No workspace uses a name here yet")}
        {!proxys && d.names.length > 0 && (
          <ul className="flex flex-col gap-0.5 font-mono text-xs">
            {d.names.map((n) => (
              <li key={n}>{n}</li>
            ))}
          </ul>
        )}
      </TableCell>
      <TableCell className="align-top">
        {proxys ? muted("The public URL setting") : (d.template ?? muted("You"))}
      </TableCell>
      <TableCell className="align-top">
        <Tag tone={d.resolver ? "ok" : "amber"}>{d.resolver ? "Sends it here" : "Not set up"}</Tag>
      </TableCell>
      <TableCell className="text-right align-top whitespace-nowrap">
        {!d.resolver && setup !== "" && (
          <Button
            size="sm"
            onClick={() => {
              onRun("/api/settings/dns/setup", setup)
            }}
          >
            <SquareTerminalIcon data-icon="inline-start" />
            Set up
          </Button>
        )}
        {!proxys && (
          <Button
            variant="ghost"
            size="icon-sm"
            aria-label={`Remove ${d.name}`}
            title={
              d.remove === undefined ? "Removes the domain" : "Removes the domain and its resolver file, with sudo"
            }
            onClick={() => {
              onRun(`/api/settings/dns/domains/${encodeURIComponent(d.name)}/remove`, `lo proxy dns rm ${d.name}`)
            }}
          >
            <XIcon className="text-red-600" />
          </Button>
        )}
      </TableCell>
    </TableRow>
  )
}

const schema = z.object({ domain: z.string().trim().toLowerCase().min(1, "A domain such as acme.com") })

type Form = z.infer<typeof schema>

/** AddDomain is `lo proxy dns add`: it needs no sudo, which only the resolver setup of the new domain does. */
function AddDomain() {
  const add = useAddDomain()
  const form = useForm<Form>({ resolver: zodResolver(schema), defaultValues: { domain: "" } })

  return (
    <form
      onSubmit={(e) => {
        void form.handleSubmit(({ domain }) => {
          add.mutate(
            domain,
            toasts(
              () => `${domain} added; set up your system's resolver next`,
              () => {
                form.reset()
              }
            )
          )
        })(e)
      }}
    >
      <FieldGroup>
        <TextField
          control={form.control}
          name="domain"
          id="dns-domain"
          label="Add a domain"
          placeholder="acme.com"
          className="font-mono"
          autoComplete="off"
          description="The DNS server answers the names that workspaces use under it, such as front.shop-a.acme.com, and passes every other name on. A template that needs a domain asks for it when you create or start a workspace."
        />
        <div className="flex justify-end">
          <Button type="submit" disabled={add.isPending}>
            <BusyIcon busy={add.isPending} data-icon="inline-start">
              <PlusIcon data-icon="inline-start" />
            </BusyIcon>
            Add domain
          </Button>
        </div>
      </FieldGroup>
    </form>
  )
}
