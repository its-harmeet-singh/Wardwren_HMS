import { Search } from 'lucide-react'
import { useEffect, useState } from 'react'
import { get, type Patient } from './api'

export function PatientPicker({ onPick, label }: { onPick: (p: Patient) => void; label: string }) {
  const [text, setText] = useState('')
  const [found, setFound] = useState<Patient[] | null>(null)
  useEffect(() => {
    const q = text.trim()
    if (q.length < 2) { setFound(null); return }
    let stale = false
    const id = setTimeout(() => get<Patient[]>(`/api/patients?q=${encodeURIComponent(q)}`).then((l) => { if (!stale) setFound(l.slice(0, 8)) }, () => {}), 200)
    return () => { stale = true; clearTimeout(id) }
  }, [text])
  return (
    <div className="picker" onKeyDown={(e) => { if (e.key === 'Escape' && found) { e.stopPropagation(); e.preventDefault(); setText('') } }}
      onBlur={(e) => { if (!e.currentTarget.contains(e.relatedTarget)) setFound(null) }}>
      <Search size={16} aria-hidden />
      <input type="search" aria-label={label} placeholder={label} value={text} onChange={(e) => setText(e.target.value)} autoComplete="off" />
      {found && (
        <ul aria-label="Matching patients">
          {found.length === 0 && <li className="empty">No patients match.</li>}
          {found.map((p) => <li key={p.id}><button type="button" onClick={() => { setText(''); onPick(p) }}><span>{p.name}</span><small className="num">{p.mrn}</small></button></li>)}
        </ul>
      )}
    </div>
  )
}
