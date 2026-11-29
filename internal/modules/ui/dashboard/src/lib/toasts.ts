import { toast } from "sonner"

/** Outcome is what a mutation takes to report how it went, as mutate's options do. */
export interface Outcome<R = unknown, V = unknown> {
  onSuccess: (result: R, vars: V) => void
  onError: (error: Error) => void
}

/** toastError shows why a change failed. */
export function toastError(error: Error) {
  toast.error(error.message)
}

/**
 * toasts is the outcome of a mutation that reports in a toast: success shows message, a failure shows its own message.
 * after runs when it succeeded, once the toast is up. Spread it into the options of mutate or of the hook.
 */
export function toasts<R, V = unknown>(
  message: string | ((result: R, vars: V) => string),
  after?: (result: R) => void
): Outcome<R, V> {
  return {
    onSuccess: (result, vars) => {
      toast.success(typeof message === "string" ? message : message(result, vars))
      after?.(result)
    },
    onError: toastError,
  }
}
