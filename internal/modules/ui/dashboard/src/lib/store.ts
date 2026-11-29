import { useSyncExternalStore } from "react"

/** Store is one value this browser keeps, which components follow as it changes. */
export interface Store<T> {
  get: () => T
  /** set keeps the value and tells every component that follows the store. */
  set: (value: T) => void
  subscribe: (listener: () => void) => () => void
}

/**
 * createStore keeps a value in localStorage under key. parse takes what is stored, null when nothing is, and answers
 * the value, a default for what it cannot use; serialize says how a value is stored.
 */
export function createStore<T>(key: string, parse: (stored: string | null) => T, serialize: (value: T) => string) {
  const listeners = new Set<() => void>()
  let current = parse(localStorage.getItem(key))

  const store: Store<T> = {
    get: () => current,
    set: (value) => {
      current = value
      localStorage.setItem(key, serialize(value))
      for (const l of listeners) {
        l()
      }
    },
    subscribe: (listener) => {
      listeners.add(listener)

      return () => {
        listeners.delete(listener)
      }
    },
  }

  return store
}

/** useStore is the value of a store as it is now, following changes. */
export function useStore<T>(store: Store<T>) {
  return useSyncExternalStore(store.subscribe, store.get)
}
