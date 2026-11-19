import { Link, NavLink, Outlet } from 'react-router'

import { logout } from '../auth/session'
import { useSession } from '../auth/useSession'

function navClass({ isActive }: { isActive: boolean }) {
  return isActive ? 'text-white' : 'text-neutral-400 transition hover:text-white'
}

export function Layout() {
  const session = useSession()
  return (
    <div className="flex min-h-svh flex-col">
      <header className="sticky top-0 z-10 border-b border-neutral-800 bg-neutral-950/80 backdrop-blur">
        <div className="mx-auto flex max-w-6xl flex-wrap items-center gap-x-4 gap-y-2 px-4 py-3 sm:h-14 sm:flex-nowrap sm:gap-x-8 sm:py-0">
          <Link to="/" className="text-base font-bold tracking-widest text-red-500 uppercase sm:text-lg">
            Кинотеатр
          </Link>
          {/* на телефоне ссылки не помещаются рядом с логотипом и уходят второй строкой */}
          <nav className="order-last flex w-full gap-5 text-sm whitespace-nowrap sm:order-none sm:w-auto">
            <NavLink to="/" end className={navClass}>
              Афиша
            </NavLink>
            {session.status === 'signed-in' && (
              <NavLink to="/orders" className={navClass}>
                Мои заказы
              </NavLink>
            )}
            {session.status === 'signed-in' && session.customer.role !== 'customer' && (
              <NavLink to="/admin" className={navClass}>
                Управление
              </NavLink>
            )}
          </nav>
          <UserMenu />
        </div>
      </header>
      <main className="mx-auto w-full max-w-6xl flex-1 px-4 py-8">
        <Outlet />
      </main>
    </div>
  )
}

function UserMenu() {
  const session = useSession()
  if (session.status === 'loading') {
    return null
  }
  if (session.status === 'guest') {
    return (
      <div className="ml-auto flex items-center gap-4 text-sm">
        <NavLink to="/login" className={navClass}>
          Войти
        </NavLink>
        <Link to="/register" className="rounded-lg bg-red-600 px-3 py-1.5 font-medium text-white transition hover:bg-red-500">
          Регистрация
        </Link>
      </div>
    )
  }
  const { customer } = session
  return (
    // flex-1 — чтобы на телефоне имя сжималось рядом с логотипом, а не переносилось строкой ниже
    <div className="ml-auto flex min-w-0 flex-1 items-center justify-end gap-4 text-sm sm:flex-none">
      <span className="flex min-w-0 items-center gap-2 text-neutral-300">
        <span className="truncate">{customer.full_name}</span>
        {customer.role !== 'customer' && (
          <span className="shrink-0 rounded bg-amber-500/15 px-1.5 py-0.5 text-xs text-amber-400">
            {customer.role === 'root' ? 'главный админ' : 'админ'}
          </span>
        )}
      </span>
      <button type="button" onClick={() => void logout()} className="text-neutral-400 transition hover:text-white">
        Выйти
      </button>
    </div>
  )
}
