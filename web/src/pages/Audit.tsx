import { useEffect, useState } from 'react'
import { get, type AuditEntry } from '../api'
import { ErrorNote, Page, useAction } from '../ui'

export function Audit() {
  const [list, setList] = useState<AuditEntry[]>([])
  const [more, setMore] = useState(true)
  const action = useAction()
  const load = (before: number) => action.run(async () => {
    const next = await get<AuditEntry[]>(`/api/audit?before=${before}`)
    setList((old) => (before ? [...old, ...next] : next))
    setMore(next.length === 100)
  })
  useEffect(() => { void load(0) }, [])
  return (
    <Page title="Audit log" actions={<button className="secondary" disabled={action.busy} onClick={() => load(0)}>Refresh</button>}>
      <p className="muted">Who did what, and when. Entries cannot be changed or deleted.</p>
      <ErrorNote>{action.error}</ErrorNote>
      <table><thead><tr><th>Time</th><th>Who</th><th>Action</th><th>Record</th><th>Detail</th></tr></thead>
        <tbody>{list.map((e) => (
          <tr key={e.id}><td className="num">{new Date(e.at).toLocaleString()}</td><td>{e.actor}</td><td>{e.action.replaceAll(/[._]/g, ' ')}</td>
            <td>{e.entity === 'patient' ? `HMS-${String(e.entityId).padStart(6, '0')}` : `${e.entity} ${e.entityId || ''}`}</td><td>{e.detail}</td></tr>
        ))}</tbody></table>
      {more && list.length > 0 && <button className="secondary" disabled={action.busy} onClick={() => load(list[list.length - 1]!.id)}>Show older</button>}
    </Page>
  )
}
