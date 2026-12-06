import { usePaged } from "@/components/data-table/paged.hook"
import { Pager } from "@/components/data-table/pager.block"
import { zodResolver } from "@hookform/resolvers/zod"
import { KeyRoundIcon } from "lucide-react"
import { useForm } from "react-hook-form"
import { Skeleton } from "skullet/react"
import { z } from "zod"

import { useSecrets, useSetSecret } from "@/features/secrets/api/secrets"
import { sampleSecrets } from "@/lib/samples"
import { toasts } from "@/lib/toasts"
import { EmptyState } from "@/components/empty-state"
import { TextField } from "@/components/text-field"
import { Button } from "@/components/ui/button"
import { Card, CardContent, CardDescription, CardFooter, CardHeader, CardTitle } from "@/components/ui/card"
import { FieldGroup } from "@/components/ui/field"
import { BusyIcon } from "@/components/ui/spinner"
import { Table, TableBody, TableCell, TableRow } from "@/components/ui/table"

const schema = z.object({
  path: z.string().regex(/^[^/\s]+(\/[^/\s]+)*$/u, "A path such as stripe/test_key"),
  value: z.string().min(1, "A secret needs a value"),
})

type Form = z.infer<typeof schema>

/** SecretsPage is `lo secret ls` and `lo secret set`: paths are shown, values never are. */
function SecretPaths({ paths }: { paths: string[] }) {
  const paged = usePaged(paths)

  return (
    <>
      <Table>
        <TableBody>
          {paged.rows.map((p) => (
            <TableRow key={p}>
              <TableCell className="font-mono text-xs">{p}</TableCell>
            </TableRow>
          ))}
        </TableBody>
      </Table>
      <Pager {...paged.pager} noun="secrets" />
    </>
  )
}

export function SecretsPage() {
  const secrets = useSecrets()
  const form = useForm<Form>({
    resolver: zodResolver(schema),
    defaultValues: { path: "", value: "" },
  })
  const save = useSetSecret()

  return (
    <div className="grid gap-6 md:grid-cols-2">
      <Card>
        <CardHeader>
          <CardTitle>Secrets</CardTitle>
          <CardDescription>
            What templates reference as <code>{"${secret:path}"}</code>, in the store config.yaml names.
          </CardDescription>
        </CardHeader>
        <CardContent className="card-flush">
          <Skeleton data={secrets.data} sample={sampleSecrets} label="Loading secrets">
            {(paths) =>
              paths.length === 0 ? (
                <EmptyState icon={KeyRoundIcon} title="No secrets yet">
                  Store one with the form.
                </EmptyState>
              ) : (
                <SecretPaths paths={paths} />
              )
            }
          </Skeleton>
        </CardContent>
      </Card>
      <Card className="self-start">
        <CardHeader>
          <CardTitle>Store a secret</CardTitle>
          <CardDescription>Storing a path that exists replaces its value.</CardDescription>
        </CardHeader>
        <form
          onSubmit={(e) => {
            void form.handleSubmit((f) => {
              save.mutate(
                f,
                toasts(
                  (r) => `${r.path} saved`,
                  () => {
                    form.reset()
                  }
                )
              )
            })(e)
          }}
        >
          <CardContent>
            <FieldGroup>
              <TextField control={form.control} name="path" label="Path" placeholder="stripe/test_key" />
              <TextField
                control={form.control}
                name="value"
                label="Value"
                type="password"
                autoComplete="off"
                description="Sent once to lo ui serve; the dashboard never shows it again."
              />
            </FieldGroup>
          </CardContent>
          <CardFooter className="mt-6 justify-end">
            <Button type="submit" disabled={save.isPending}>
              <BusyIcon busy={save.isPending} data-icon="inline-start" />
              Store
            </Button>
          </CardFooter>
        </form>
      </Card>
    </div>
  )
}
