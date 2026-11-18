import createClient from 'openapi-fetch'

import { accessToken } from '../auth/session'
import type { paths } from './schema'

export const api = createClient<paths>({ baseUrl: '/api/v1' })

api.use({
  async onRequest({ request }) {
    const token = await accessToken()
    if (token) {
      request.headers.set('Authorization', `Bearer ${token}`)
    }
    return request
  },
})
