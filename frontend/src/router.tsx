import { createBrowserRouter } from 'react-router'

import { Layout } from './components/Layout'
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
          { path: 'login', element: <LoginPage /> },
          { path: 'register', element: <RegisterPage /> },
          { path: '*', element: <ErrorPage /> },
        ],
      },
    ],
  },
])
