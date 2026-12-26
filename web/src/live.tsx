import { createContext, useCallback, useContext, useEffect, useMemo, useRef, useState, type ReactNode } from 'react'
import { get } from './api'

export type Topic = 'patients' | 'queue' | 'emergency' | 'beds' | 'vitals' | 'alerts' | 'staff' | 'appointments' | 'chart' | 'pharmacy' | 'doses' | 'lab' | 'theatre' | 'billing' | 'shifts'
export type Status = 'connecting' | 'live' | 'reconnecting'

type Listener = (changed: Set<string> | 'everything') => void
interface Live { status: Status; listen: (fn: Listener) => () => void }

const Context = createContext<Live | null>(null)
const GATHER_MS = 150 // several changes in quick succession cause one reload
const RETRY_MS = 2000

/**
 * Holds one connection on which the server names what changed. Panels then
 * re-fetch through the normal API, so permissions always apply.
 */
export function LiveProvider({ path, children }: { path: string; children: ReactNode }) {
  const [status, setStatus] = useState<Status>('connecting')
  const listeners = useRef(new Set<Listener>())

  useEffect(() => {
    let source: EventSource
    let retry: number | undefined
    let gather: number | undefined
    let opened = false
    const changed = new Set<string>()
    const tell = (what: Set<string> | 'everything') => listeners.current.forEach((fn) => fn(what))

    const connect = () => {
      source = new EventSource(path)
      source.onopen = () => {
        setStatus('live')
        if (opened) tell('everything') // changes may have been missed while away
        opened = true
      }
      source.onmessage = (e: MessageEvent<string>) => {
        changed.add(e.data)
        gather ??= window.setTimeout(() => {
          gather = undefined
          tell(new Set(changed))
          changed.clear()
        }, GATHER_MS)
      }
      source.onerror = () => {
        setStatus('reconnecting')
        if (source.readyState !== EventSource.CLOSED) return // the browser retries by itself
        // Refused: either signed out, which this request will reveal, or a server fault.
        if (path === '/api/events') get('/api/me').catch(() => {})
        retry = window.setTimeout(connect, RETRY_MS)
      }
    }
    connect()
    return () => {
      source.close()
      clearTimeout(retry)
      clearTimeout(gather)
    }
  }, [path])

  const listen = useCallback((fn: Listener) => {
    listeners.current.add(fn)
    return () => { listeners.current.delete(fn) }
  }, [])
  const value = useMemo(() => ({ status, listen }), [status, listen])
  return <Context value={value}>{children}</Context>
}

function useConnection() {
  const live = useContext(Context)
  if (!live) throw new Error('LiveProvider is missing')
  return live
}

export const useLiveStatus = () => useConnection().status

/** Loads data and reloads it whenever one of the topics changes. */
export function useLive<T>(path: string | null, ...topics: Topic[]) {
  const { listen } = useConnection()
  const [result, setResult] = useState<{ path: string; data?: T; error?: string }>()
  const latest = useRef(0)
  const key = topics.join()

  const reload = useCallback(async () => {
    if (!path) return
    const mine = ++latest.current
    try {
      const data = await get<T>(path)
      if (mine === latest.current) setResult({ path, data })
    } catch (e) {
      if (mine === latest.current) setResult((old) => ({ path, data: old?.path === path ? old.data : undefined, error: (e as Error).message }))
    }
  }, [path])

  useEffect(() => {
    void reload()
    const stop = listen((changed) => {
      if (changed === 'everything' || key.split(',').some((t) => changed.has(t))) void reload()
    })
    return () => { stop(); latest.current++ }
  }, [reload, listen, key])

  const current = result?.path === path ? result : undefined
  return { data: current?.data, error: current?.error, reload }
}
