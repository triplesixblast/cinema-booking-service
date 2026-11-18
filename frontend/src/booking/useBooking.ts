import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { useRef } from 'react'

import { api } from '../api/client'
import { unwrap } from '../api/errors'
import type { components } from '../api/schema'
import { useSession } from '../auth/useSession'
import { patchSeats, seatsKey } from './useSeatMap'

export type Cart = components['schemas']['Cart']

// useBooking — бронь клиента и действия с ней на странице сеанса
export function useBooking(sessionId: number) {
  const session = useSession()
  const queryClient = useQueryClient()
  const customerId = session.status === 'signed-in' ? session.customer.id : null
  const cartKey = ['checkout', customerId]

  const cart = useQuery({
    queryKey: cartKey,
    // на 204 openapi-fetch отдаёт data: undefined, хотя в типе ответа его нет
    queryFn: async ({ signal }) => (await unwrap<Cart | undefined>(api.GET('/checkout', { signal }))) ?? null,
    enabled: customerId !== null,
  })

  // свои действия не ждут события SSE: схема меняется сразу, а запрос, начатый раньше, её не затрёт
  async function patch(next: Parameters<typeof patchSeats>[2]) {
    await queryClient.cancelQueries({ queryKey: seatsKey(sessionId) })
    patchSeats(queryClient, sessionId, next)
  }

  const lock = useMutation({
    mutationFn: (seatIds: number[]) =>
      unwrap(api.POST('/sessions/{id}/lock', { params: { path: { id: sessionId } }, body: { seat_ids: seatIds } })),
    onSuccess: async (next) => {
      queryClient.setQueryData(cartKey, next)
      const mine = new Set(next.seats.map((s) => s.seat_id))
      await patch((seat) => (mine.has(seat.id) ? 'mine' : seat.status === 'mine' ? 'free' : seat.status))
    },
    onError: (err) => {
      // места заняли раньше, чем пришло событие
      if (err.seatIds.length > 0) {
        void queryClient.invalidateQueries({ queryKey: seatsKey(sessionId) })
      }
    },
  })

  const unlock = useMutation({
    mutationFn: () => unwrap(api.DELETE('/sessions/{id}/lock', { params: { path: { id: sessionId } } })),
    onSuccess: async () => {
      queryClient.setQueryData(cartKey, null)
      await patch((seat) => (seat.status === 'mine' ? 'free' : seat.status))
    },
  })

  const checkout = useMutation({
    mutationFn: ({ held, key }: { held: Cart; key: string }) =>
      unwrap(
        api.POST('/orders/checkout', {
          params: { header: { 'Idempotency-Key': key } },
          body: { session_id: held.session_id, seat_ids: held.seats.map((s) => s.seat_id) },
        }),
      ),
    onSuccess: async () => {
      queryClient.setQueryData(cartKey, null)
      await patch((seat) => (seat.status === 'mine' ? 'sold' : seat.status))
      // в афише и топе недели теперь другие цифры, в моих заказах — новый заказ
      void queryClient.invalidateQueries({ queryKey: ['sessions'] })
      void queryClient.invalidateQueries({ queryKey: ['top-movies'] })
      void queryClient.invalidateQueries({ queryKey: ['orders'] })
    },
    onError: (err) => {
      if (err.code === 'lock_expired') {
        void queryClient.invalidateQueries({ queryKey: cartKey })
        void queryClient.invalidateQueries({ queryKey: seatsKey(sessionId) })
      }
    },
  })

  // повтор оплаты той же брони идёт с тем же ключом: если ответ потерялся, второй заказ не создастся
  const attempt = useRef<{ cart: string; key: string } | null>(null)
  function pay(held: Cart) {
    const id = JSON.stringify([held.session_id, held.expires_at, held.seats.map((s) => s.seat_id)])
    if (attempt.current?.cart !== id) {
      attempt.current = { cart: id, key: idempotencyKey() }
    }
    checkout.mutate({ held, key: attempt.current.key })
  }

  // бронь истекла по таймеру: корзина пуста, места освобождает воркер
  function refresh() {
    void queryClient.invalidateQueries({ queryKey: cartKey })
    void queryClient.invalidateQueries({ queryKey: seatsKey(sessionId) })
  }

  return { cart, lock, unlock, checkout, pay, refresh }
}

// crypto.randomUUID есть только на https и localhost, getRandomValues — везде
function idempotencyKey(): string {
  return Array.from(crypto.getRandomValues(new Uint8Array(16)), (b) => b.toString(16).padStart(2, '0')).join('')
}
