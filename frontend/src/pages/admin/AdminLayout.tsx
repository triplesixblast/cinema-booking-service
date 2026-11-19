import { Navigate, NavLink, Outlet, useLocation } from 'react-router'

import { useSession } from '../../auth/useSession'
import { ErrorPage } from '../ErrorPage'

const tabs = [
  { to: 'movies', label: 'Фильмы' },
  { to: 'sessions', label: 'Сеансы' },
  { to: 'customers', label: 'Клиенты' },
  { to: 'reports', label: 'Отчёты' },
]

export function AdminLayout() {
  const session = useSession()
  const location = useLocation()

  if (session.status === 'loading') {
    return <p className="text-neutral-400">Загружаем…</p>
  }
  if (session.status === 'guest') {
    return <Navigate to="/login" state={{ from: location.pathname }} replace />
  }
  // клиенту раздел не виден вовсе, как несуществующая страница
  if (session.customer.role === 'customer') {
    return <ErrorPage />
  }

  return (
    <section>
      <h1 className="mb-6 text-3xl font-semibold">Управление</h1>
      <nav className="mb-8 flex gap-1 border-b border-neutral-800 text-sm">
        {tabs.map((tab) => (
          <NavLink
            key={tab.to}
            to={tab.to}
            className={({ isActive }) =>
              `-mb-px border-b-2 px-4 py-2 transition ${isActive ? 'border-red-500 text-white' : 'border-transparent text-neutral-400 hover:text-white'}`
            }
          >
            {tab.label}
          </NavLink>
        ))}
      </nav>
      <Outlet context={session.customer} />
    </section>
  )
}
