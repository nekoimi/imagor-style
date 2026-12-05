import {
  createContext,
  useContext,
  useEffect,
  useState,
  type ReactNode,
} from 'react'
import { api, ApiError, getToken, setToken } from '@/lib/api'

type User = { id: string; username: string; email: string }
type Auth = {
  user: User | null
  loading: boolean
  error: string
  reload: () => void
  login: (account: string, password: string) => Promise<void>
  logout: () => void
}
const AuthContext = createContext<Auth | null>(null)

export function AuthProvider({ children }: { children: ReactNode }) {
  const [user, setUser] = useState<User | null>(null)
  const [loading, setLoading] = useState(true)
  const [error, setError] = useState('')
  async function reload() {
    try {
      setError('')
      if (getToken()) setUser(await api<User>('/users/profile'))
    } catch (err) {
      if (err instanceof ApiError && err.status === 401) {
        setToken('')
        setUser(null)
      } else {
        setError(err instanceof Error ? err.message : '连接失败')
      }
    } finally {
      setLoading(false)
    }
  }
  function logout() {
    setToken('')
    setUser(null)
  }
  useEffect(() => {
    let active = true
    void (getToken() ? api<User>('/users/profile') : Promise.resolve(null))
      .then((current) => {
        if (active) setUser(current)
      })
      .catch((err) => {
        if (!active) return
        if (err instanceof ApiError && err.status === 401) setToken('')
        else setError(err instanceof Error ? err.message : '连接失败')
      })
      .finally(() => {
        if (active) setLoading(false)
      })
    window.addEventListener('session-expired', logout)
    return () => {
      active = false
      window.removeEventListener('session-expired', logout)
    }
  }, [])
  async function login(account: string, password: string) {
    const result = await api<{ token: string; user: User }>(
      '/auth/login',
      'POST',
      { account, password }
    )
    setToken(result.token)
    setUser(result.user)
  }
  return (
    <AuthContext value={{ user, loading, error, reload, login, logout }}>
      {children}
    </AuthContext>
  )
}

// eslint-disable-next-line react-refresh/only-export-components
export function useAuth() {
  const context = useContext(AuthContext)
  if (!context) throw new Error('AuthProvider is required')
  return context
}
