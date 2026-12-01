import { useCallback, useEffect, useMemo, useState } from 'react'
import type { ReactNode } from 'react'
import {
  localApi,
  type AccountItem,
  type HealthLocalResponse,
} from '../api/local'
import { formatError } from '../lib/format'
import { AppContext } from './appContextDef'

const STORAGE_KEY = 'blindcart.active_user_id'

function readStoredUserId(): string {
  try {
    return window.localStorage.getItem(STORAGE_KEY) ?? ''
  } catch {
    return ''
  }
}

function writeStoredUserId(userId: string) {
  try {
    if (userId) {
      window.localStorage.setItem(STORAGE_KEY, userId)
    } else {
      window.localStorage.removeItem(STORAGE_KEY)
    }
  } catch {
    // Ignore storage errors in private/restricted environments.
  }
}

export function AppProvider({ children }: { children: ReactNode }) {
  const [health, setHealth] = useState<HealthLocalResponse | null>(null)
  const [healthError, setHealthError] = useState<string | null>(null)
  const [accounts, setAccounts] = useState<AccountItem[]>([])
  const [keysDir, setKeysDir] = useState('')
  const [activeUserId, setActiveUserIdState] =
    useState<string>(readStoredUserId)
  const [loading, setLoading] = useState(true)

  const setActiveUserId = useCallback((userId: string) => {
    setActiveUserIdState(userId)
    writeStoredUserId(userId)
  }, [])

  const applyRefreshResults = useCallback(
    (
      healthRes: PromiseSettledResult<HealthLocalResponse>,
      accountsRes: PromiseSettledResult<{
        keys_dir: string
        accounts: AccountItem[]
      }>,
      selectUserId?: string,
    ) => {
      if (healthRes.status === 'fulfilled') {
        setHealth(healthRes.value)
        setHealthError(null)
      } else {
        setHealth(null)
        setHealthError(formatError(healthRes.reason))
      }

      if (accountsRes.status === 'fulfilled') {
        const list = accountsRes.value.accounts ?? []
        setAccounts(list)
        setKeysDir(accountsRes.value.keys_dir ?? '')
        setActiveUserIdState((current) => {
          const preferred = selectUserId ?? current
          if (preferred && list.some((a) => a.user_id === preferred)) {
            writeStoredUserId(preferred)
            return preferred
          }
          const fallback = list[0]?.user_id ?? ''
          writeStoredUserId(fallback)
          return fallback
        })
      } else {
        setAccounts([])
        if (healthRes.status === 'fulfilled') {
          setHealthError(formatError(accountsRes.reason))
        }
      }

      setLoading(false)
    },
    [],
  )

  const refreshAll = useCallback(
    async (selectUserId?: string) => {
      const [healthRes, accountsRes] = await Promise.allSettled([
        localApi.health(),
        localApi.listAccounts(),
      ])
      applyRefreshResults(healthRes, accountsRes, selectUserId)
    },
    [applyRefreshResults],
  )

  useEffect(() => {
    let cancelled = false
    Promise.allSettled([localApi.health(), localApi.listAccounts()]).then(
      ([healthRes, accountsRes]) => {
        if (!cancelled) {
          applyRefreshResults(healthRes, accountsRes)
        }
      },
    )
    return () => {
      cancelled = true
    }
  }, [applyRefreshResults])

  const activeAccount = useMemo(
    () => accounts.find((a) => a.user_id === activeUserId) ?? null,
    [accounts, activeUserId],
  )

  const value = useMemo(
    () => ({
      health,
      healthError,
      accounts,
      keysDir,
      activeUserId,
      activeAccount,
      loading,
      setActiveUserId,
      refreshAll,
    }),
    [
      health,
      healthError,
      accounts,
      keysDir,
      activeUserId,
      activeAccount,
      loading,
      setActiveUserId,
      refreshAll,
    ],
  )

  return <AppContext.Provider value={value}>{children}</AppContext.Provider>
}
