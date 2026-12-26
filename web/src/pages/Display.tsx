import type { DisplayRow } from '../api'
import { LiveBadge } from '../App'
import { useLive } from '../live'
import { Loaded, clock, useNow } from '../ui'

/** Public waiting-room screen. The server sends token numbers only, never names. */
export function Display() {
  const from = useLive<DisplayRow[]>('/api/display', 'queue')
  const now = useNow()
  return (
    <main className="display">
      <header><h1>Now serving</h1><time>{clock(now)}</time></header>
      <Loaded from={from}>{(rows) => (
        <div className="display-grid">{rows.map((r) => (
          <section key={r.department}>
            <h2>{r.department}</h2>
            <p className="tokens" aria-live="polite">{r.serving.length ? r.serving.map((t) => <span key={t}>{t}</span>) : <span aria-label="Nobody yet">–</span>}</p>
            <p>{r.waiting === 0 ? 'Nobody waiting' : `${r.waiting} waiting`}</p>
          </section>
        ))}</div>
      )}</Loaded>
      <LiveBadge />
    </main>
  )
}
