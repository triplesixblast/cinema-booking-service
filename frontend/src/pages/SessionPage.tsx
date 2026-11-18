import { useQuery } from '@tanstack/react-query'
import { useState } from 'react'
import { Link, useLocation, useParams } from 'react-router'

import { api } from '../api/client'
import { unwrap } from '../api/errors'
import type { components } from '../api/schema'
import { useSession } from '../auth/useSession'
import { useBooking } from '../booking/useBooking'
import { useSeatMap } from '../booking/useSeatMap'
import { BookingPanel, Card, maxSeats, OrderDone } from '../components/BookingPanel'
import { LoadError } from '../components/LoadError'
import { SeatLegend, SeatMap } from '../components/SeatMap'
import { dayKey } from '../lib/days'
import { formatDate, formatHall, formatTime, plural } from '../lib/format'
import { ErrorPage } from './ErrorPage'

export function SessionPage() {
  const { id } = useParams()
  // id в API — int32, девяти цифр хватает
  if (!id || !/^[1-9]\d{0,8}$/.test(id)) {
    return <ErrorPage />
  }
  // при переходе на другой сеанс состояние страницы начинается заново
  return <SessionView key={id} id={Number(id)} />
}

function SessionView({ id }: { id: number }) {
  const session = useQuery({
    queryKey: ['sessions', id],
    queryFn: ({ signal }) => unwrap(api.GET('/sessions/{id}', { params: { path: { id } }, signal })),
  })

  if (session.isPending) {
    return <p className="text-neutral-400">Загружаем сеанс…</p>
  }
  if (session.isError) {
    return session.error.code === 'not_found' ? (
      <ErrorPage />
    ) : (
      <LoadError error={session.error} onRetry={() => void session.refetch()} />
    )
  }

  const { movie, hall, starts_at, ends_at } = session.data
  return (
    <>
      <Link to={`/?date=${dayKey(new Date(starts_at))}`} className="text-sm text-neutral-400 transition hover:text-white">
        ← Афиша
      </Link>
      <header className="mt-3 mb-10">
        <div className="flex items-start gap-3">
          <h1 className="text-3xl font-semibold">{movie.title}</h1>
          <span className="mt-2 shrink-0 rounded border border-neutral-700 px-1.5 py-0.5 text-xs text-neutral-300">
            {movie.age_rating}
          </span>
        </div>
        <p className="mt-2 text-neutral-400 first-letter:uppercase">
          {formatDate(starts_at)}, {formatTime(starts_at)}–{formatTime(ends_at)} · {formatHall(hall)}
        </p>
      </header>
      <Seats sessionId={id} startsAt={starts_at} />
    </>
  )
}

type Seat = components['schemas']['Seat']

function Seats({ sessionId, startsAt }: { sessionId: number; startsAt: string }) {
  const viewer = useSession()
  const { map, live } = useSeatMap(sessionId)
  const booking = useBooking(sessionId)
  // null — выбор ещё не трогали, и он совпадает с бронью
  const [draft, setDraft] = useState<ReadonlySet<number> | null>(null)
  const [expired, setExpired] = useState(false)

  // после неудачного опроса остаётся прошлая схема, ошибку показываем только без неё
  if (!map.data) {
    return map.isError ? (
      <LoadError error={map.error} onRetry={() => void map.refetch()} />
    ) : (
      <p className="text-neutral-400">Загружаем схему зала…</p>
    )
  }

  const { seats } = map.data
  const cart = booking.cart.data ?? null
  const held = cart?.session_id === sessionId ? cart : null
  const heldIds = new Set(held?.seats.map((s) => s.seat_id))
  // место, которое тем временем занял другой, из выбора выпадает
  const picked = draft ?? heldIds
  const chosen = seats.filter((s) => picked.has(s.id) && (s.status === 'free' || s.status === 'mine'))
  const chosenIds = new Set(chosen.map((s) => s.id))
  const dirty = held !== null && (chosenIds.size !== heldIds.size || chosen.some((s) => !heldIds.has(s.id)))
  // время сверяем с последним обновлением схемы, а не с часами при каждой отрисовке
  const started = Date.parse(startsAt) <= map.dataUpdatedAt
  const busy = booking.lock.isPending || booking.unlock.isPending || booking.checkout.isPending
  const order = booking.checkout.data

  function reset() {
    booking.lock.reset()
    booking.unlock.reset()
    booking.checkout.reset()
    setExpired(false)
  }

  function toggle(seat: Seat) {
    reset()
    const next = new Set(chosenIds)
    if (!next.delete(seat.id)) {
      next.add(seat.id)
    }
    setDraft(next)
  }

  function lock() {
    reset()
    booking.lock.mutate([...chosenIds], {
      onSuccess: () => {
        setDraft(null)
      },
      onError: (err) => {
        setDraft(new Set([...chosenIds].filter((id) => !err.seatIds.includes(id))))
      },
    })
  }

  function unlock() {
    reset()
    booking.unlock.mutate(undefined, {
      onSuccess: () => {
        setDraft(null)
      },
    })
  }

  function expire() {
    setExpired(true)
    setDraft(null)
    booking.refresh()
  }

  const free = seats.filter((s) => s.status === 'free').length
  return (
    <section className="space-y-8">
      <SeatMap
        seats={seats}
        selected={chosenIds}
        onToggle={viewer.status === 'signed-in' && !started && !busy ? toggle : undefined}
        canAdd={chosen.length < maxSeats}
      />
      <SeatLegend seats={seats} />
      <div className="flex flex-wrap items-center justify-center gap-x-6 gap-y-2 text-sm text-neutral-400">
        <span>
          {free === 0 ? 'Свободных мест нет' : `Свободно ${plural(free, 'место', 'места', 'мест')} из ${String(seats.length)}`}
        </span>
        <span className="flex items-center gap-2">
          <span className={`size-2 rounded-full ${live ? 'bg-emerald-500' : 'bg-amber-500'}`} />
          {live ? 'Схема обновляется сразу' : 'Нет связи с сервером событий, обновляем раз в 5 секунд'}
        </span>
      </div>
      {started ? (
        <Card>
          <p className="text-neutral-400">Сеанс уже начался, продажа закрыта</p>
        </Card>
      ) : viewer.status === 'guest' ? (
        <GuestNote />
      ) : order && chosen.length === 0 ? (
        <OrderDone order={order} />
      ) : (
        viewer.status === 'signed-in' && (
          <BookingPanel
            chosen={chosen}
            held={held}
            dirty={dirty}
            heldElsewhere={cart !== null && held === null}
            deadline={booking.cart.dataUpdatedAt + (held?.expires_in ?? 0) * 1000}
            expired={expired}
            busy={busy}
            error={booking.lock.error ?? booking.unlock.error ?? booking.checkout.error}
            onLock={lock}
            onUnlock={unlock}
            onPay={() => {
              if (held) {
                reset()
                booking.pay(held)
              }
            }}
            onExpire={expire}
          />
        )
      )}
    </section>
  )
}

function GuestNote() {
  const location = useLocation()
  const from = { from: location.pathname }
  return (
    <Card>
      <p className="text-neutral-300">
        Чтобы выбрать места,{' '}
        <Link to="/login" state={from} className="text-red-400 hover:text-red-300">
          войдите
        </Link>{' '}
        или{' '}
        <Link to="/register" state={from} className="text-red-400 hover:text-red-300">
          зарегистрируйтесь
        </Link>
      </p>
    </Card>
  )
}
