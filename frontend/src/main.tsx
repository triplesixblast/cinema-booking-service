import './index.css'

import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { StrictMode } from 'react'
import { createRoot } from 'react-dom/client'
import { RouterProvider } from 'react-router/dom'

import { ApiError } from './api/errors'
import { restore } from './auth/session'
import { router } from './router'

declare module '@tanstack/react-query' {
  interface Register {
    defaultError: ApiError
  }
}

const queryClient = new QueryClient({
  defaultOptions: {
    queries: {
      staleTime: 30_000,
      // ошибку клиента повтор не исправит, а сбой сети или сервера может пройти
      retry: (count, error) => count < 2 && (error.status === 0 || error.status >= 500),
    },
  },
})

void restore()

const root = document.getElementById('root')
if (!root) {
  throw new Error('no #root element')
}
createRoot(root).render(
  <StrictMode>
    <QueryClientProvider client={queryClient}>
      <RouterProvider router={router} />
    </QueryClientProvider>
  </StrictMode>,
)
