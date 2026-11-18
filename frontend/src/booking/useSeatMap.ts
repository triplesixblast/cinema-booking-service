import { useQuery, useQueryClient, type QueryClient } from '@tanstack/react-query'
import { useEffect, useState } from 'react'

import { api } from '../api/client'
import { unwrap } from '../api/errors'
import type { components } from '../api/schema'
import { useSession } from '../auth/useSession'

type SeatMap = components['schemas']['SeatMap']
type Seat = components['schemas']['Seat']
type SeatStatus = components['schemas']['SeatStatus']
type SeatEvent = { session_id: number; seat_ids: number[] }

// пока поток событий не подключён, схему перечитывают с этим интервалом
const pollInterval = 5_000

// чьё место заблокировано, событие не сообщает: свои места видны как mine только в ответе GET
const eventStatus = {
  seat_locked: 'locked',
  seat_released: 'free',
  seat_sold: 'sold',
} as const satisfies Record<string, SeatStatus>

export function seatsKey(sessionId: number) {
  return ['sessions', sessionId, 'seats'] as const
}

// patchSeats меняет статусы мест во всех копиях схемы сеанса: у гостя и у клиента они разные
export function patchSeats(queryClient: QueryClient, sessionId: number, next: (seat: Seat) => SeatStatus) {
  queryClient.setQueriesData<SeatMap>({ queryKey: seatsKey(sessionId) }, (map) =>
    map && {
      ...map,
      seats: map.seats.map((seat) => {
        const status = next(seat)
        return status === seat.status ? seat : { ...seat, status }
      }),
    },
  )
}

// useSeatMap — схема зала, которую обновляют события SSE, а без них — опрос
export function useSeatMap(sessionId: number) {
  const session = useSession()
  const queryClient = useQueryClient()
  const [live, setLive] = useState(false)

  const map = useQuery({
    // у гостя и у каждого клиента своя схема: свои места отмечены как mine
    queryKey: [...seatsKey(sessionId), session.status === 'signed-in' ? session.customer.id : null],
    queryFn: ({ signal }) => unwrap(api.GET('/sessions/{id}/seats', { params: { path: { id: sessionId } }, signal })),
    enabled: session.status !== 'loading',
    refetchInterval: live ? false : pollInterval,
  })

  useEffect(() => {
    const source = new EventSource(`/api/v1/sessions/${String(sessionId)}/events`)
    source.onopen = () => {
      setLive(true)
      // события до подключения не повторяются, поэтому схему перечитываем
      void queryClient.invalidateQueries({ queryKey: seatsKey(sessionId) })
    }
    // EventSource переподключится сам, а пока схему обновляет опрос
    source.onerror = () => {
      setLive(false)
    }
    for (const [type, status] of Object.entries(eventStatus)) {
      source.addEventListener(type, (event) => {
        const changed = new Set((JSON.parse(event.data as string) as SeatEvent).seat_ids)
        patchSeats(queryClient, sessionId, (seat) =>
          // своя блокировка тоже приходит событием seat_locked, место остаётся mine
          changed.has(seat.id) && !(status === 'locked' && seat.status === 'mine') ? status : seat.status,
        )
      })
    }
    return () => {
      source.close()
    }
  }, [sessionId, queryClient])

  return { map, live }
}
