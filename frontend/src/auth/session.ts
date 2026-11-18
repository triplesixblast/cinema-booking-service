import createClient from 'openapi-fetch'

import { ApiError, unwrap } from '../api/errors'
import type { components, paths } from '../api/schema'

type Tokens = components['schemas']['Tokens']
export type Customer = components['schemas']['Customer']
export type LoginInput = components['schemas']['LoginInput']
export type RegisterInput = components['schemas']['RegisterInput']

export type Session =
  | { status: 'loading' }
  | { status: 'guest' }
  | { status: 'signed-in'; customer: Customer }

// токен обновляется заранее, чтобы запрос не ушёл с токеном, который истечёт по дороге
const refreshMargin = 30_000

// без middleware клиента api: иначе обновление токена ждало бы само себя
const authApi = createClient<paths>({ baseUrl: '/api/v1' })

let session: Session = { status: 'loading' }
let token: string | null = null
let expiresAt = 0
let refreshing: Promise<boolean> | null = null
const listeners = new Set<() => void>()

export function getSession(): Session {
  return session
}

export function subscribe(listener: () => void): () => void {
  listeners.add(listener)
  return () => listeners.delete(listener)
}

function setSession(next: Session) {
  session = next
  for (const listener of listeners) {
    listener()
  }
}

function start(tokens: Tokens) {
  token = tokens.access_token
  expiresAt = Date.now() + tokens.expires_in * 1000
  setSession({ status: 'signed-in', customer: tokens.customer })
}

function end() {
  token = null
  setSession({ status: 'guest' })
}

// accessToken — действующий access-токен или null для гостя
export async function accessToken(): Promise<string | null> {
  if (token && Date.now() >= expiresAt - refreshMargin) {
    await refresh()
  }
  return token
}

// refresh меняет refresh-cookie на новую пару токенов. одновременные вызовы, в том числе
// из разных вкладок, идут по очереди: бэкенд отзывает предъявленный refresh-токен,
// и второй запрос с ним же выкинул бы из системы
export function refresh(): Promise<boolean> {
  refreshing ??= withLock(async () => {
    try {
      start(await unwrap(authApi.POST('/auth/refresh')))
      return true
    } catch (err) {
      if (err instanceof ApiError && err.status === 401) {
        end()
        return false
      }
      throw err
    }
  }).finally(() => {
    refreshing = null
  })
  return refreshing
}

// Web Locks работают только на https и localhost
async function withLock(fn: () => Promise<boolean>): Promise<boolean> {
  return 'locks' in navigator ? await navigator.locks.request('cinema-auth-refresh', fn) : fn()
}

// restore восстанавливает вход после перезагрузки страницы по refresh-cookie
export async function restore() {
  try {
    await refresh()
  } catch {
    end()
  }
}

export async function login(input: LoginInput) {
  start(await unwrap(authApi.POST('/auth/login', { body: input })))
}

export async function register(input: RegisterInput) {
  start(await unwrap(authApi.POST('/auth/register', { body: input })))
}

export async function logout() {
  try {
    await unwrap(authApi.POST('/auth/logout'))
  } finally {
    end()
  }
}
