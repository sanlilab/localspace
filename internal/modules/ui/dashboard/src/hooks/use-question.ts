import { useCallback, useRef, useState } from "react"

/**
 * useQuestion is the state of a dialog that asks the user one thing and waits: ask shows the question and resolves to
 * whether they agreed; answer settles it, and onOpenChange(false) declines it. A second question while one is open
 * declines the first.
 */
export function useQuestion<Q>() {
  const [question, setQuestion] = useState<Q | null>(null)
  const [open, setOpen] = useState(false)
  const settle = useRef<((agreed: boolean) => void) | null>(null)

  const ask = useCallback(
    (q: Q) =>
      new Promise<boolean>((resolve) => {
        settle.current?.(false)
        settle.current = resolve
        setQuestion(q)
        setOpen(true)
      }),
    []
  )

  const answer = (agreed: boolean) => {
    settle.current?.(agreed)
    settle.current = null
    setOpen(false)
  }

  return {
    ask,
    question,
    open,
    answer,
    onOpenChange: (o: boolean) => {
      if (!o) {
        answer(false)
      }
    },
  }
}
