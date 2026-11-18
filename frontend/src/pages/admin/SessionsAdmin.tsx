import { keepPreviousData, useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { useState, type SubmitEvent } from 'react'
import { Link, useSearchParams } from 'react-router'

import { api } from '../../api/client'
import { unwrap } from '../../api/errors'
import type { components } from '../../api/schema'
import { AdminTable, cell, FormButtons, Panel, RowActions } from '../../components/admin'
import { Button, controlClass, Field, FormError, SelectField } from '../../components/form'
import { LoadError } from '../../components/LoadError'
import { dayKey, fromWallTime, toWallTime } from '../../lib/days'
import { formatHall, formatPrice, formatTime } from '../../lib/format'
import { formText } from '../../lib/formData'

type Session = components['schemas']['Session']
type SessionInput = components['schemas']['SessionInput']
type Movie = components['schemas']['Movie']

export function SessionsAdmin() {
  const [params, setParams] = useSearchParams()
  const [today] = useState(() => dayKey(new Date()))
  const date = params.get('date') ?? today
  const queryClient = useQueryClient()
  const [editing, setEditing] = useState<Session | 'new' | null>(null)
  const sessions = useQuery({
    queryKey: ['sessions', 'day', date],
    queryFn: ({ signal }) => unwrap(api.GET('/sessions', { params: { query: { date } }, signal })),
    placeholderData: keepPreviousData,
  })
  const remove = useMutation({
    mutationFn: (id: number) => unwrap(api.DELETE('/sessions/{id}', { params: { path: { id } } })),
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: ['sessions'] })
    },
  })

  return (
    <>
      <div className="mb-6 flex flex-wrap items-end justify-between gap-4">
        <label className="block">
          <span className="mb-1.5 block text-sm text-neutral-300">День</span>
          <input
            type="date"
            value={date}
            required
            onChange={(e) => {
              if (e.target.value) {
                setParams({ date: e.target.value })
              }
            }}
            className={controlClass}
          />
        </label>
        <Button onClick={() => { setEditing('new') }}>Добавить сеанс</Button>
      </div>
      {editing && (
        <SessionForm
          key={editing === 'new' ? 'new' : editing.id}
          session={editing === 'new' ? null : editing}
          onClose={() => { setEditing(null) }}
        />
      )}
      {remove.error && (
        <div className="mb-4">
          <FormError error={remove.error} />
        </div>
      )}
      {!sessions.data ? (
        sessions.isError ? (
          <LoadError error={sessions.error} onRetry={() => void sessions.refetch()} />
        ) : (
          <p className="text-neutral-400">Загружаем сеансы…</p>
        )
      ) : sessions.data.items.length === 0 ? (
        <p className="text-neutral-400">В этот день сеансов нет</p>
      ) : (
        <AdminTable head={['Время', 'Фильм', 'Зал', 'Цена', 'Свободно', '']}>
          {sessions.data.items.map((s) => (
            <tr key={s.id}>
              <td className={`${cell} tabular-nums`}>
                {formatTime(s.starts_at)}–{formatTime(s.ends_at)}
              </td>
              <td className={`${cell} font-medium`}>
                <Link to={`/sessions/${String(s.id)}`} className="transition hover:text-red-400">
                  {s.movie.title}
                </Link>
              </td>
              <td className={cell}>{formatHall(s.hall)}</td>
              <td className={cell}>{formatPrice(s.base_price)}</td>
              <td className={`${cell} tabular-nums`}>{s.free_seats}</td>
              <td className={cell}>
                <RowActions deleting={remove.isPending} onEdit={() => { setEditing(s) }} onDelete={() => { remove.mutate(s.id) }} />
              </td>
            </tr>
          ))}
        </AdminTable>
      )}
    </>
  )
}

// useAllMovies — все фильмы для выбора в форме: API отдаёт не больше 100 за запрос
function useAllMovies() {
  return useQuery({
    queryKey: ['movies', 'all'],
    queryFn: async ({ signal }) => {
      const all: Movie[] = []
      for (;;) {
        const page = await unwrap(api.GET('/movies', { params: { query: { limit: 100, offset: all.length } }, signal }))
        all.push(...page.items)
        if (page.items.length === 0 || all.length >= page.total) {
          return all
        }
      }
    },
  })
}

function SessionForm({ session, onClose }: { session: Session | null; onClose: () => void }) {
  const queryClient = useQueryClient()
  const movies = useAllMovies()
  const halls = useQuery({ queryKey: ['halls'], queryFn: ({ signal }) => unwrap(api.GET('/halls', { signal })) })
  const save = useMutation({
    mutationFn: (body: SessionInput) =>
      session
        ? unwrap(api.PUT('/sessions/{id}', { params: { path: { id: session.id } }, body }))
        : unwrap(api.POST('/sessions', { body })),
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: ['sessions'] })
      onClose()
    },
  })

  function onSubmit(event: SubmitEvent<HTMLFormElement>) {
    event.preventDefault()
    const form = new FormData(event.currentTarget)
    const startsAt = formText(form, 'starts_at')
    save.mutate({
      movie_id: Number(formText(form, 'movie_id')),
      hall_id: Number(formText(form, 'hall_id')),
      starts_at: startsAt && fromWallTime(startsAt),
      base_price: formText(form, 'base_price'),
    })
  }

  const fields = save.error?.fields ?? {}
  return (
    <Panel title={session ? `Сеанс «${session.movie.title}»` : 'Новый сеанс'} onClose={onClose}>
      <form onSubmit={onSubmit} className="space-y-4">
        <div className="grid gap-4 sm:grid-cols-2">
          <SelectField label="Фильм" name="movie_id" required defaultValue={session?.movie.id} error={fields.movie_id}>
            {movies.data?.map((m) => (
              <option key={m.id} value={m.id}>
                {m.title}
              </option>
            ))}
          </SelectField>
          <SelectField label="Зал" name="hall_id" required defaultValue={session?.hall.id} error={fields.hall_id}>
            {halls.data?.items.map((h) => (
              <option key={h.id} value={h.id}>
                {formatHall(h)} · {h.seat_count} мест
              </option>
            ))}
          </SelectField>
          <Field
            label="Начало"
            name="starts_at"
            type="datetime-local"
            required
            defaultValue={session ? toWallTime(session.starts_at) : undefined}
            hint="Время кинотеатра, Москва"
            error={fields.starts_at}
          />
          <Field
            label="Базовая цена, ₽"
            name="base_price"
            type="number"
            required
            min={0.01}
            step={0.01}
            defaultValue={session?.base_price}
            hint="VIP и диваны дороже на свой коэффициент"
            error={fields.base_price}
          />
        </div>
        <FormError error={save.error} />
        {/* пересечение ловит триггер в базе: в одном зале между сеансами нужно время на уборку */}
        {save.error?.code === 'session_overlap' && (
          <p className="text-sm text-neutral-400">
            Между сеансами в одном зале нужно 15 минут на уборку. Выберите другое время или зал.
          </p>
        )}
        <FormButtons pending={save.isPending} onCancel={onClose} />
      </form>
    </Panel>
  )
}
