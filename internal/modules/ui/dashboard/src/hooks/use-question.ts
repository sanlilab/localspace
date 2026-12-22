import { useCallback, useRef, useState } from "react"

/**
 * useQuestion is the state of a dialog that asks the user one thing and waits: ask shows the question and resolves to
 * their answer, true unless A names others, or false when they decline; answer settles it, and onOpenChange(false) declines it. A second question while one is open
 * declines the first.
 */
export function useQuestion<Q, A = true>() {
  const [question, setQuestion] = useState<Q | null>(null)
  const [open, setOpen] = useState(false)
  const settle = useRef<((answer: A | false) => void) | null>(null)

  const ask = useCallback(
    (q: Q) =>
      new Promise<A | false>((resolve) => {
        settle.current?.(false)
        settle.current = resolve
        setQuestion(q)
        setOpen(true)
      }),
    []
  )

  const answer = (given: A | false) => {
    settle.current?.(given)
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
