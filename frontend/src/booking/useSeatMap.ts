import { useQuery, useQueryClient } from '@tanstack/react-query'
import { useEffect, useState } from 'react'

import { api } from '../api/client'
import { unwrap } from '../api/errors'
import type { components } from '../api/schema'
import { useSession } from '../auth/useSession'

type SeatMap = components['schemas']['SeatMap']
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

function seatsKey(sessionId: number) {
  return ['sessions', sessionId, 'seats'] as const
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
        const { seat_ids } = JSON.parse(event.data as string) as SeatEvent
        queryClient.setQueriesData<SeatMap>({ queryKey: seatsKey(sessionId) }, (old) => old && withStatus(old, seat_ids, status))
      })
    }
    return () => {
      source.close()
    }
  }, [sessionId, queryClient])

  return { map, live }
}

function withStatus(map: SeatMap, seatIds: number[], status: SeatStatus): SeatMap {
  const changed = new Set(seatIds)
  return {
    ...map,
    seats: map.seats.map((seat) =>
      // своя блокировка тоже приходит событием seat_locked, место остаётся mine
      !changed.has(seat.id) || (status === 'locked' && seat.status === 'mine') ? seat : { ...seat, status },
    ),
  }
}
