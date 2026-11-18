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
        <div className="mx-auto flex h-14 max-w-6xl items-center gap-4 px-4 sm:gap-8">
          <Link to="/" className="text-base font-bold tracking-widest text-red-500 uppercase sm:text-lg">
            Кинотеатр
          </Link>
          <nav className="flex gap-5 text-sm whitespace-nowrap">
            <NavLink to="/" end className={navClass}>
              Афиша
            </NavLink>
            {session.status === 'signed-in' && (
              <NavLink to="/orders" className={navClass}>
                Мои заказы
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
    <div className="ml-auto flex min-w-0 items-center gap-4 text-sm">
      {/* на телефоне места под имя нет, остаётся «Выйти» */}
      <span className="hidden truncate text-neutral-300 sm:block">
        {customer.full_name}
        {customer.role === 'admin' && (
          <span className="ml-2 rounded bg-amber-500/15 px-1.5 py-0.5 text-xs text-amber-400">админ</span>
        )}
      </span>
      <button type="button" onClick={() => void logout()} className="text-neutral-400 transition hover:text-white">
        Выйти
      </button>
    </div>
  )
}
