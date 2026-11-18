import { useQuery } from '@tanstack/react-query'

import { api } from '../api/client'
import { unwrap } from '../api/errors'
import { plural } from '../lib/format'
import { LoadError } from './LoadError'

export function TopWeek() {
  const top = useQuery({
    queryKey: ['top-movies'],
    queryFn: ({ signal }) => unwrap(api.GET('/top-movies', { params: { query: { limit: 5 } }, signal })),
  })

  return (
    <section className="rounded-xl border border-neutral-800 bg-neutral-900/60 p-5">
      <h2 className="mb-4 text-lg font-semibold">Топ недели</h2>
      {top.isPending && <p className="text-sm text-neutral-400">Загружаем…</p>}
      {top.isError && <LoadError error={top.error} onRetry={() => void top.refetch()} />}
      {top.isSuccess && top.data.items.length === 0 && (
        <p className="text-sm text-neutral-400">За неделю ещё не купили ни одного билета</p>
      )}
      {top.isSuccess && top.data.items.length > 0 && (
        <ol className="space-y-3">
          {top.data.items.map(({ movie, tickets }, i) => (
            <li key={movie.id} className="flex gap-3">
              <span className="w-5 shrink-0 text-2xl leading-none font-bold text-red-500 tabular-nums">{i + 1}</span>
              <div className="min-w-0">
                <p className="truncate font-medium">{movie.title}</p>
                <p className="text-xs text-neutral-400">{plural(tickets, 'билет', 'билета', 'билетов')}</p>
              </div>
            </li>
          ))}
        </ol>
      )}
    </section>
  )
}
