export interface AuthUser {
  id: number
  name: string
  active: boolean
}
export interface AuthSession { user: AuthUser }

let session: AuthSession | null = null
let generation = 0
export function getSession(): AuthSession | null { return session }
export function sessionGeneration(): number { return generation }
export function saveSession(next: AuthSession) {
  generation++
  session = next
  if (typeof window !== 'undefined') window.dispatchEvent(new Event('finora:auth-change'))
}
export function clearSession() {
  generation++
  session = null
  if (typeof window !== 'undefined') window.dispatchEvent(new Event('finora:auth-change'))
}
export function removeLegacySession() {
  try { localStorage.removeItem('finora.session') } catch { /* Storage can be unavailable. */ }
}
