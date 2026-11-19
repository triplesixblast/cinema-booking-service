import { createBrowserRouter, Navigate } from 'react-router'

import { Layout } from './components/Layout'
import { AdminLayout } from './pages/admin/AdminLayout'
import { CustomersAdmin } from './pages/admin/CustomersAdmin'
import { MoviesAdmin } from './pages/admin/MoviesAdmin'
import { SessionsAdmin } from './pages/admin/SessionsAdmin'
import { AfishaPage } from './pages/AfishaPage'
import { ErrorPage } from './pages/ErrorPage'
import { LoginPage } from './pages/LoginPage'
import { OrdersPage } from './pages/OrdersPage'
import { RegisterPage } from './pages/RegisterPage'
import { SessionPage } from './pages/SessionPage'

export const router = createBrowserRouter([
  {
    element: <Layout />,
    children: [
      {
        errorElement: <ErrorPage />,
        children: [
          { index: true, element: <AfishaPage /> },
          { path: 'sessions/:id', element: <SessionPage /> },
          { path: 'orders', element: <OrdersPage /> },
          {
            path: 'admin',
            element: <AdminLayout />,
            children: [
              { index: true, element: <Navigate to="movies" replace /> },
              { path: 'movies', element: <MoviesAdmin /> },
              { path: 'sessions', element: <SessionsAdmin /> },
              { path: 'customers', element: <CustomersAdmin /> },
              // recharts тяжёлый, поэтому отчёты грузятся отдельным файлом, когда их открывают
              { path: 'reports/:report?', lazy: async () => ({ Component: (await import('./pages/admin/ReportsAdmin')).ReportsAdmin }) },
            ],
          },
          { path: 'login', element: <LoginPage /> },
          { path: 'register', element: <RegisterPage /> },
          { path: '*', element: <ErrorPage /> },
        ],
      },
    ],
  },
])
