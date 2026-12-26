import { createContext, useContext } from 'react'
import type { Profile } from './api'

export const SessionContext = createContext<{ me: Profile; refresh: () => Promise<void> } | null>(null)

export function useSession() {
  const s = useContext(SessionContext)
  if (!s) throw new Error('Not signed in')
  return { ...s, can: (permission: string) => s.me.permissions.includes(permission) }
}
