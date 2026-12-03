import { createContext, useContext } from 'react'
import type { AccountItem, HealthLocalResponse } from '../api/local'

export interface AppContextValue {
  health: HealthLocalResponse | null
  healthError: string | null
  accounts: AccountItem[]
  keysDir: string
  activeUserId: string
  activeAccount: AccountItem | null
  loading: boolean
  setActiveUserId: (userId: string) => void
  refreshAll: (selectUserId?: string) => Promise<void>
}

export const AppContext = createContext<AppContextValue | null>(null)

export function useApp(): AppContextValue {
  const ctx = useContext(AppContext)
  if (!ctx) {
    throw new Error('useApp must be used inside AppProvider')
  }
  return ctx
}
