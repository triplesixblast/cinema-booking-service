// redirectTarget — куда вернуть после входа: страница, с которой отправили на вход
export function redirectTarget(state: unknown): string {
  if (typeof state === 'object' && state !== null && 'from' in state && typeof state.from === 'string') {
    return state.from
  }
  return '/'
}
