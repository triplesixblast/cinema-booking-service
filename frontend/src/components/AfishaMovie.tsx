import { useQuery } from '@tanstack/react-query'
import { Link } from 'react-router'

import { api } from '../api/client'
import { unwrap } from '../api/errors'
import type { components } from '../api/schema'
import { formatDuration, formatHall, formatPrice, formatTime, plural } from '../lib/format'

type AfishaSession = components['schemas']['AfishaSession']
type SessionMovie = components['schemas']['SessionMovie']

export function AfishaMovie({ movie, sessions }: { movie: SessionMovie; sessions: AfishaSession[] }) {
  // жанров и описания в афише нет, карточка дозагружает их сама
  const details = useQuery({
    queryKey: ['movies', movie.id],
    queryFn: ({ signal }) => unwrap(api.GET('/movies/{id}', { params: { path: { id: movie.id } }, signal })),
    staleTime: 5 * 60_000,
  })
  const genres = details.data?.genres.map((g) => g.name).join(', ')

  return (
    <li className="rounded-xl border border-neutral-800 bg-neutral-900/60 p-5">
      {details.data?.poster_url && (
        <img src={details.data.poster_url} alt={`Постер фильма «${movie.title}»`} className="mb-4 aspect-[2/3] w-32 rounded-lg object-cover" loading="lazy" onError={(event) => { event.currentTarget.hidden = true }} />
      )}
      <div className="flex items-start justify-between gap-3">
        <h2 className="text-xl font-medium">{movie.title}</h2>
        <span className="shrink-0 rounded border border-neutral-700 px-1.5 py-0.5 text-xs text-neutral-300">
          {movie.age_rating}
        </span>
      </div>
      <p className="mt-1 text-sm text-neutral-400">
        {[genres, formatDuration(movie.duration_min), details.data?.release_year].filter(Boolean).join(' · ')}
      </p>
      {details.data?.description && <p className="mt-3 line-clamp-2 text-sm text-neutral-400">{details.data.description}</p>}
      <ul className="mt-4 flex flex-wrap gap-2">
        {sessions.map((session) => (
          <SessionChip key={session.id} session={session} />
        ))}
      </ul>
    </li>
  )
}

function SessionChip({ session }: { session: AfishaSession }) {
  const soldOut = session.free_seats === 0
  return (
    <li>
      <Link
        to={`/sessions/${String(session.id)}`}
        className={`block w-36 rounded-lg border px-3 py-2 transition ${soldOut ? 'border-neutral-800 text-neutral-500 hover:border-neutral-700' : 'border-neutral-700 bg-neutral-900 hover:border-red-500'}`}
      >
        <span className="flex items-baseline justify-between gap-2">
          <span className="text-lg font-semibold tabular-nums">{formatTime(session.starts_at)}</span>
          <span className="text-xs text-neutral-400">{formatHall(session.hall)}</span>
        </span>
        {/* у VIP и диванов цена выше, базовая — самая низкая */}
        <span className="mt-0.5 block text-sm">от {formatPrice(session.base_price)}</span>
        <span className={`block text-xs ${soldOut ? '' : 'text-neutral-400'}`}>
          {soldOut ? 'мест нет' : plural(session.free_seats, 'место', 'места', 'мест')}
        </span>
      </Link>
    </li>
  )
}
