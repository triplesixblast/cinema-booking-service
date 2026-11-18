import { createBrowserRouter } from 'react-router'

import { Layout } from './components/Layout'
import { AfishaPage } from './pages/AfishaPage'
import { ErrorPage } from './pages/ErrorPage'
import { LoginPage } from './pages/LoginPage'
import { RegisterPage } from './pages/RegisterPage'

export const router = createBrowserRouter([
  {
    element: <Layout />,
    children: [
      {
        errorElement: <ErrorPage />,
        children: [
          { index: true, element: <AfishaPage /> },
          { path: 'login', element: <LoginPage /> },
          { path: 'register', element: <RegisterPage /> },
          { path: '*', element: <ErrorPage /> },
        ],
      },
    ],
  },
])
