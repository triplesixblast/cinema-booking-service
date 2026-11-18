import { useQuery } from '@tanstack/react-query'
import { Link, useParams } from 'react-router'

import { api } from '../api/client'
import { unwrap } from '../api/errors'
import { useSeatMap } from '../booking/useSeatMap'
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
      <Seats sessionId={id} />
    </>
  )
}

function Seats({ sessionId }: { sessionId: number }) {
  const { map, live } = useSeatMap(sessionId)

  // после неудачного опроса остаётся прошлая схема, ошибку показываем только без неё
  if (!map.data) {
    return map.isError ? (
      <LoadError error={map.error} onRetry={() => void map.refetch()} />
    ) : (
      <p className="text-neutral-400">Загружаем схему зала…</p>
    )
  }

  const { seats } = map.data
  const free = seats.filter((s) => s.status === 'free').length
  return (
    <section className="space-y-8">
      <SeatMap seats={seats} />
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
    </section>
  )
}
