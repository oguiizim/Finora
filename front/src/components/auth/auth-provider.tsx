import { createContext, useCallback, useContext, useEffect, useRef, useState, type ReactNode } from 'react'
import { clearSession, getSession, removeLegacySession, saveSession, sessionGeneration, type AuthSession } from '#/lib/auth.ts'
import { apiFetch } from '#/domains/transactions/queries.ts'
import { useQueryClient } from '@tanstack/react-query'

type AuthContextValue = {
  session: AuthSession | null
  isAuthenticated: boolean
  isLoading: boolean
  sessionError: string | null
  retrySession: () => void
  signIn: (data: { name: string; password: string }) => Promise<void>
  signUp: (data: { name: string; password: string }) => Promise<void>
  signOut: () => Promise<void>
}
const AuthContext = createContext<AuthContextValue | null>(null)
export function AuthProvider({ children }: { children: ReactNode }) {
  const queryClient = useQueryClient()
  const authChannel = useRef<BroadcastChannel | null>(null)
  const [session, setSession] = useState<AuthSession | null>(() => getSession())
  const [isLoading, setLoading] = useState(true)
  const [sessionError, setSessionError] = useState<string | null>(null)
  const restore = useCallback(async () => {
    const generation = sessionGeneration()
    setLoading(true); setSessionError(null)
    try {
      const next = await apiFetch<AuthSession>('/auth/me')
      if (generation === sessionGeneration() || getSession()?.user.id === next.user.id) { saveSession(next); setSession(next) }
    } catch (error) {
      if ((error as { status?: number }).status !== 401) setSessionError('Não foi possível verificar sua sessão. Confira a conexão e tente novamente.')
    } finally { setLoading(false) }
  }, [])
  useEffect(() => {
    removeLegacySession()
    const sync = () => setSession(getSession())
    window.addEventListener('finora:auth-change', sync)
    const channel = typeof BroadcastChannel !== 'undefined' ? new BroadcastChannel('finora-auth') : null
    authChannel.current = channel
    if (channel) channel.onmessage = () => { queryClient.clear(); void restore() }
    void restore()
    return () => { window.removeEventListener('finora:auth-change', sync); channel?.close(); authChannel.current = null }
  }, [restore, queryClient])
  const authenticate = async (path: '/auth/login' | '/auth/register', data: { name: string; password: string }) => {
    const next = await apiFetch<AuthSession>(path, { method: 'POST', body: JSON.stringify(data) })
    queryClient.clear(); saveSession(next); setSession(next); setSessionError(null); authChannel.current?.postMessage('changed')
  }
  const signOut = async () => {
    try { await apiFetch('/auth/logout', { method: 'POST' }) } catch (error) { if ((error as { status?: number }).status !== 401) throw error }
    queryClient.clear(); clearSession(); setSession(null); authChannel.current?.postMessage('changed')
  }
  return <AuthContext.Provider value={{ session, isAuthenticated: Boolean(session), isLoading, sessionError, retrySession: () => void restore(), signIn: (data) => authenticate('/auth/login', data), signUp: (data) => authenticate('/auth/register', data), signOut }}>{children}</AuthContext.Provider>
}
export function useAuth() {
  const context = useContext(AuthContext)
  if (!context) throw new Error('useAuth must be used inside AuthProvider')
  return context
}
