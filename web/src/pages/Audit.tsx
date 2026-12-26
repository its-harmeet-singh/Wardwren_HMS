import { useEffect, useState } from 'react'
import { get, type AuditEntry } from '../api'
import { ErrorNote, Page, Table, dateTime, useAction } from '../ui'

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
    <Page title="Audit log" about="Who did what, and when. Entries cannot be changed or deleted." actions={<button className="secondary" disabled={action.busy} onClick={() => load(0)}>Refresh</button>}>
      <ErrorNote>{action.error}</ErrorNote>
      <Table head={['Time', 'Who', 'Action', 'Record', 'Detail']}>{list.map((e) => (
          <tr key={e.id}><td className="num">{dateTime(e.at)}</td><td>{e.actor}</td><td className="sentence">{e.action.replaceAll(/[._]/g, ' ')}</td>
            <td className="num">{e.entity === 'patient' ? `HMS-${String(e.entityId).padStart(6, '0')}` : `${e.entity} ${e.entityId || ''}`}</td><td>{e.detail}</td></tr>
        ))}</Table>
      {more && list.length > 0 && <button className="secondary" disabled={action.busy} onClick={() => load(list[list.length - 1]!.id)}>Show older</button>}
    </Page>
  )
}
