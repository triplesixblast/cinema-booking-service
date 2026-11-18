import { useQuery } from '@tanstack/react-query'
import { Link, useSearchParams } from 'react-router'

import { api } from '../api/client'
import { unwrap } from '../api/errors'
import type { components } from '../api/schema'
import { AfishaMovie } from '../components/AfishaMovie'
import { LoadError } from '../components/LoadError'
import { TopWeek } from '../components/TopWeek'
import { dayKey, week, type Day } from '../lib/days'

type AfishaSession = components['schemas']['AfishaSession']

export function AfishaPage() {
  // без date бэкенд отдаёт неделю от текущего момента: прошедших сеансов в ней нет
  const sessions = useQuery({
    queryKey: ['sessions'],
    queryFn: ({ signal }) => unwrap(api.GET('/sessions', { signal })),
  })
  const [params] = useSearchParams()

  return (
    <div className="grid gap-8 lg:grid-cols-[minmax(0,1fr)_18rem]">
      {/* без min-w-0 колонка растянется по вкладкам дней, и они не будут прокручиваться */}
      <section className="min-w-0">
        <h1 className="mb-6 text-3xl font-semibold">Афиша</h1>
        {sessions.isPending && <p className="text-neutral-400">Загружаем афишу…</p>}
        {sessions.isError && <LoadError error={sessions.error} onRetry={() => void sessions.refetch()} />}
        {sessions.isSuccess && (
          <Schedule
            days={week(new Date(sessions.dataUpdatedAt))}
            sessions={sessions.data.items}
            requested={params.get('date')}
          />
        )}
      </section>
      <aside className="lg:sticky lg:top-20 lg:self-start">
        <TopWeek />
      </aside>
    </div>
  )
}

function Schedule({ days, sessions, requested }: { days: Day[]; sessions: AfishaSession[]; requested: string | null }) {
  const byDay = groupBy(sessions, (s) => dayKey(new Date(s.starts_at)))
  // без даты в адресе открываем первый день, на который есть сеансы
  const selected = days.find((d) => d.key === requested) ?? days.find((d) => byDay.has(d.key)) ?? days[0]
  const movies = [...groupBy(byDay.get(selected?.key ?? '') ?? [], (s) => s.movie.id).values()]

  return (
    <>
      <DayTabs days={days} selected={selected?.key} withSessions={byDay} />
      {byDay.size === 0 && <p className="text-neutral-400">На ближайшую неделю сеансов нет</p>}
      {byDay.size > 0 && movies.length === 0 && <p className="text-neutral-400">На этот день сеансов нет</p>}
      <ul className="space-y-4">
        {movies.map((group) => (
          <AfishaMovie key={group[0].movie.id} movie={group[0].movie} sessions={group} />
        ))}
      </ul>
    </>
  )
}

function DayTabs({ days, selected, withSessions }: { days: Day[]; selected: string | undefined; withSessions: Map<string, unknown> }) {
  return (
    <nav aria-label="Дни" className="-mx-4 mb-6 flex gap-2 overflow-x-auto px-4 pb-1">
      {days.map((day) => {
        const label = (
          <>
            <span className={`block text-xs first-letter:uppercase ${day.weekend ? 'text-red-400' : 'text-neutral-400'}`}>
              {day.weekday}
            </span>
            <span className="block font-medium whitespace-nowrap">{day.date}</span>
          </>
        )
        const base = 'shrink-0 rounded-lg border px-4 py-2 text-center'
        if (!withSessions.has(day.key) && day.key !== selected) {
          return (
            <span key={day.key} aria-disabled="true" className={`${base} border-neutral-900 opacity-40`}>
              {label}
            </span>
          )
        }
        const current = day.key === selected
        return (
          <Link
            key={day.key}
            to={{ search: `?date=${day.key}` }}
            replace
            aria-current={current ? 'page' : undefined}
            className={`${base} transition ${current ? 'border-red-600 bg-red-600/15' : 'border-neutral-800 hover:border-neutral-600'}`}
          >
            {label}
          </Link>
        )
      })}
    </nav>
  )
}

// groupBy сохраняет порядок: сеансы пришли по времени, и фильмы идут по первому сеансу дня
function groupBy<T, K>(items: T[], key: (item: T) => K): Map<K, [T, ...T[]]> {
  const groups = new Map<K, [T, ...T[]]>()
  for (const item of items) {
    const k = key(item)
    const group = groups.get(k)
    if (group) {
      group.push(item)
    } else {
      groups.set(k, [item])
    }
  }
  return groups
}
