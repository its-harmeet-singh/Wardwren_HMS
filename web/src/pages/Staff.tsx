import { useState } from 'react'
import { post, put, type Bed, type Role, type Staff, type Ward } from '../api'
import { useLive } from '../live'
import { useSession } from '../session'
import { Dialog, ErrorNote, Field, Form, Loaded, Page, Panel, useAction } from '../ui'

const roles: Role[] = ['admin', 'reception', 'nurse', 'doctor']

export function StaffPage() {
  const { me } = useSession()
  const from = useLive<Staff[]>('/api/staff', 'staff')
  const wards = useLive<Ward[]>('/api/wards', 'beds')
  const beds = useLive<Bed[]>('/api/beds', 'beds')
  const [editing, setEditing] = useState<Staff | 'new' | null>(null)
  const [addingWard, setAddingWard] = useState(false)
  const action = useAction()
  const wardName = (id: number) => wards.data?.find((w) => w.id === id)?.name ?? 'All wards'
  return (
    <Page title="Staff and wards" actions={<><button onClick={() => setEditing('new')}>Add staff</button><button className="secondary" onClick={() => setAddingWard(true)}>Add ward</button></>}>
      <Panel title="Wards">
        <ErrorNote>{action.error}</ErrorNote>
        {wards.data?.map((w) => (
          <div className="line" key={w.id}><span>{w.name} <span className="muted">{w.code}, {beds.data?.filter((b) => b.wardId === w.id).length ?? 0} beds</span></span>
            <button className="secondary" disabled={action.busy} onClick={() => action.run(() => post('/api/beds', { wardId: w.id }))}>Add bed</button></div>
        ))}
      </Panel>
      <Loaded from={from}>{(list) => (
        <table><thead><tr><th>Name</th><th>Username</th><th>Role</th><th>Ward</th><th>Status</th><th><span className="sr">Actions</span></th></tr></thead>
          <tbody>{list.map((s) => (
            <tr key={s.id} className={s.active ? '' : 'inactive'}>
              <td>{s.name}</td><td>{s.username}</td><td className="cap">{s.role}</td><td>{wardName(s.wardId)}</td>
              <td>{!s.active ? 'Deactivated' : s.onDuty ? '● On duty' : '○ Off duty'}</td>
              <td>{s.id !== me.id && <button className="secondary" onClick={() => setEditing(s)}>Edit</button>}</td>
            </tr>
          ))}</tbody></table>
      )}</Loaded>
      {editing && <StaffForm staff={editing === 'new' ? undefined : editing} wards={wards.data ?? []} onClose={() => setEditing(null)} />}
      {addingWard && <WardForm onClose={() => setAddingWard(false)} />}
    </Page>
  )
}

function StaffForm({ staff, wards, onClose }: { staff?: Staff; wards: Ward[]; onClose: () => void }) {
  const action = useAction()
  return (
    <Dialog title={staff ? `Edit ${staff.name}` : 'Add staff'} onClose={onClose}>
      <Form submit="Save" action={action} onSubmit={async (f) => {
        const shared = { role: f.get('role'), wardId: Number(f.get('ward')), password: f.get('password') }
        if (await action.run(() => staff
          ? put(`/api/staff/${staff.id}`, { ...shared, active: f.get('active') === 'on' })
          : post('/api/staff', { ...shared, name: f.get('name'), username: f.get('username') }))) onClose()
      }}>
        {!staff && <>
          <Field label="Full name"><input name="name" required /></Field>
          <Field label="Username"><input name="username" required autoCapitalize="none" autoComplete="off" /></Field>
        </>}
        <Field label="Role"><select name="role" defaultValue={staff?.role ?? 'nurse'}>{roles.map((r) => <option key={r}>{r}</option>)}</select></Field>
        <Field label="Ward (decides which alerts a nurse gets)"><select name="ward" defaultValue={staff?.wardId ?? 0}><option value={0}>All wards</option>{wards.map((w) => <option key={w.id} value={w.id}>{w.name}</option>)}</select></Field>
        <Field label={staff ? 'New temporary password (leave empty to keep)' : 'Temporary password (at least 10 characters)'}><input name="password" type="password" autoComplete="new-password" minLength={10} required={!staff} /></Field>
        {staff && <label className="check"><input type="checkbox" name="active" defaultChecked={staff.active} /> Can sign in</label>}
      </Form>
    </Dialog>
  )
}

function WardForm({ onClose }: { onClose: () => void }) {
  const action = useAction()
  return (
    <Dialog title="Add ward" onClose={onClose}>
      <Form submit="Add ward" action={action} onSubmit={async (f) => { if (await action.run(() => post('/api/wards', { name: f.get('name'), code: f.get('code') }))) onClose() }}>
        <Field label="Name"><input name="name" required maxLength={100} /></Field>
        <Field label="Short code for bed labels, e.g. ICU"><input name="code" required maxLength={6} /></Field>
      </Form>
    </Dialog>
  )
}
