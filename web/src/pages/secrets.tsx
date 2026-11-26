import { zodResolver } from "@hookform/resolvers/zod"
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query"
import { KeyRoundIcon } from "lucide-react"
import { Controller, useForm } from "react-hook-form"
import { toast } from "sonner"
import { z } from "zod"

import { api, keys } from "@/api/client"
import { Button } from "@/components/ui/button"
import {
  Card,
  CardContent,
  CardDescription,
  CardFooter,
  CardHeader,
  CardTitle,
} from "@/components/ui/card"
import {
  Empty,
  EmptyDescription,
  EmptyHeader,
  EmptyMedia,
  EmptyTitle,
} from "@/components/ui/empty"
import {
  Field,
  FieldDescription,
  FieldError,
  FieldGroup,
  FieldLabel,
} from "@/components/ui/field"
import { Input } from "@/components/ui/input"
import { Skeleton } from "@/components/ui/skeleton"
import { Spinner } from "@/components/ui/spinner"
import { Table, TableBody, TableCell, TableRow } from "@/components/ui/table"

const schema = z.object({
  path: z
    .string()
    .regex(/^[^/\s]+(\/[^/\s]+)*$/, "A path such as stripe/test_key"),
  value: z.string().min(1, "A secret needs a value"),
})

type Form = z.infer<typeof schema>

/** SecretsPage is `lo secret ls` and `lo secret set`: paths are shown, values never are. */
export function SecretsPage() {
  const client = useQueryClient()
  const secrets = useQuery({ queryKey: keys.secrets, queryFn: api.secrets })
  const form = useForm<Form>({
    resolver: zodResolver(schema),
    defaultValues: { path: "", value: "" },
  })

  const save = useMutation({
    mutationFn: (f: Form) => api.setSecret(f.path, f.value),
    onSuccess: (r) => {
      toast.success(`${r.path} saved`)
      form.reset()
    },
    onError: (error) => {
      toast.error(error.message)
    },
    onSettled: () => {
      void client.invalidateQueries({ queryKey: keys.secrets })
    },
  })

  return (
    <div className="grid gap-6 md:grid-cols-2">
      <Card>
        <CardHeader>
          <CardTitle>Secrets</CardTitle>
          <CardDescription>
            What templates reference as <code>{"${secret:path}"}</code>, in the
            store config.yaml names.
          </CardDescription>
        </CardHeader>
        <CardContent>
          {secrets.data === undefined ? (
            <Skeleton className="h-24" />
          ) : secrets.data.length === 0 ? (
            <Empty>
              <EmptyHeader>
                <EmptyMedia variant="icon">
                  <KeyRoundIcon />
                </EmptyMedia>
                <EmptyTitle>No secrets yet</EmptyTitle>
                <EmptyDescription>Store one with the form.</EmptyDescription>
              </EmptyHeader>
            </Empty>
          ) : (
            <Table>
              <TableBody>
                {secrets.data.map((p) => (
                  <TableRow key={p}>
                    <TableCell className="font-mono text-xs">{p}</TableCell>
                  </TableRow>
                ))}
              </TableBody>
            </Table>
          )}
        </CardContent>
      </Card>
      <Card className="self-start">
        <CardHeader>
          <CardTitle>Store a secret</CardTitle>
          <CardDescription>
            Storing a path that exists replaces its value.
          </CardDescription>
        </CardHeader>
        <form
          onSubmit={(e) => {
            void form.handleSubmit((f) => {
              save.mutate(f)
            })(e)
          }}
        >
          <CardContent>
            <FieldGroup>
              <Controller
                control={form.control}
                name="path"
                render={({ field, fieldState }) => (
                  <Field data-invalid={fieldState.invalid}>
                    <FieldLabel htmlFor="path">Path</FieldLabel>
                    <Input
                      id="path"
                      placeholder="stripe/test_key"
                      aria-invalid={fieldState.invalid}
                      {...field}
                    />
                    {fieldState.error && (
                      <FieldError>{fieldState.error.message}</FieldError>
                    )}
                  </Field>
                )}
              />
              <Controller
                control={form.control}
                name="value"
                render={({ field, fieldState }) => (
                  <Field data-invalid={fieldState.invalid}>
                    <FieldLabel htmlFor="value">Value</FieldLabel>
                    <Input
                      id="value"
                      type="password"
                      autoComplete="off"
                      aria-invalid={fieldState.invalid}
                      {...field}
                    />
                    <FieldDescription>
                      Sent once to lo ui serve; the dashboard never shows it
                      again.
                    </FieldDescription>
                    {fieldState.error && (
                      <FieldError>{fieldState.error.message}</FieldError>
                    )}
                  </Field>
                )}
              />
            </FieldGroup>
          </CardContent>
          <CardFooter className="mt-6 justify-end">
            <Button type="submit" disabled={save.isPending}>
              {save.isPending && <Spinner data-icon="inline-start" />}
              Store
            </Button>
          </CardFooter>
        </form>
      </Card>
    </div>
  )
}
