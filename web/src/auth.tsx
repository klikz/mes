import { createContext, useCallback, useContext, useEffect, useMemo, useState, type ReactNode } from 'react'
import { get, post, setToken, getToken, tvKey, setUnauthorizedHandler, type Me, type Level } from './api'

interface AuthCtx {
  me: Me | null
  loading: boolean
  login: (login: string, password: string) => Promise<void>
  logout: () => void
  can: (key: string, level?: Level) => boolean
}

const Ctx = createContext<AuthCtx>(null as any)
export const useAuth = () => useContext(Ctx)

export function AuthProvider({ children }: { children: ReactNode }) {
  const [me, setMe] = useState<Me | null>(null)
  const [loading, setLoading] = useState<boolean>(!!getToken() && !tvKey())

  const logout = useCallback(() => {
    setToken(null)
    setMe(null)
  }, [])

  useEffect(() => {
    setUnauthorizedHandler(logout)
    if (!getToken() || tvKey()) return // TV kaliti bilan /auth/me chaqirilmaydi (oddiy sessiyaga tegmaslik uchun)
    get<Me>('/auth/me')
      .then(setMe)
      .catch(() => setToken(null))
      .finally(() => setLoading(false))
  }, [logout])

  const login = useCallback(async (loginName: string, password: string) => {
    const r = await post<{ token: string; user: Me }>('/auth/login', { login: loginName, password, client: 'web' })
    setToken(r.token)
    setMe(r.user)
  }, [])

  const value = useMemo<AuthCtx>(
    () => ({
      me,
      loading,
      login,
      logout,
      can: (key, level = 'view') => {
        if (!me) return false
        if (me.is_superadmin) return true
        const p = me.permissions.find((x) => x.key === key)
        if (!p) return false
        return level === 'view' ? true : p.level === 'manage'
      },
    }),
    [me, loading, login, logout],
  )
  return <Ctx.Provider value={value}>{children}</Ctx.Provider>
}
