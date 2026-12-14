import { keepPreviousData, useMutation, useQuery, useQueryClient, type QueryClient } from '@tanstack/react-query'
import { useState, type SubmitEvent } from 'react'

import { api } from '../../api/client'
import { unwrap } from '../../api/errors'
import type { components } from '../../api/schema'
import { AdminTable, cell, FormButtons, Pager, Panel, RowActions, SearchBox } from '../../components/admin'
import { Button, Field, FormError, SelectField, TextAreaField } from '../../components/form'
import { LoadError } from '../../components/LoadError'
import { formatDuration } from '../../lib/format'
import { formText } from '../../lib/formData'
import { useListParams } from '../../lib/useListParams'

type Movie = components['schemas']['Movie']
type MovieInput = components['schemas']['MovieInput']
type AgeRating = components['schemas']['AgeRating']

const pageSize = 20
const ageRatings: AgeRating[] = ['0+', '6+', '12+', '16+', '18+']

// фильм виден в афише, в карточках сеансов и в топе недели
function invalidateMovies(queryClient: QueryClient) {
  void queryClient.invalidateQueries({ queryKey: ['movies'] })
  void queryClient.invalidateQueries({ queryKey: ['sessions'] })
  void queryClient.invalidateQueries({ queryKey: ['top-movies'] })
}

export function MoviesAdmin() {
  const list = useListParams()
  const queryClient = useQueryClient()
  const [editing, setEditing] = useState<Movie | 'new' | null>(null)
  const movies = useQuery({
    queryKey: ['movies', 'list', list.q, list.offset],
    queryFn: ({ signal }) =>
      unwrap(api.GET('/movies', { params: { query: { q: list.q || undefined, limit: pageSize, offset: list.offset } }, signal })),
    placeholderData: keepPreviousData,
  })
  const remove = useMutation({
    mutationFn: (id: number) => unwrap(api.DELETE('/movies/{id}', { params: { path: { id } } })),
    onSuccess: () => {
      invalidateMovies(queryClient)
    },
  })

  return (
    <>
      <div className="mb-6 flex flex-wrap items-center justify-between gap-4">
        <SearchBox value={list.q} placeholder="Название фильма" onSearch={list.search} />
        <Button onClick={() => { setEditing('new') }}>Добавить фильм</Button>
      </div>
      {editing && (
        <MovieForm
          key={editing === 'new' ? 'new' : editing.id}
          movie={editing === 'new' ? null : editing}
          onClose={() => { setEditing(null) }}
        />
      )}
      {remove.error && (
        <div className="mb-4">
          <FormError error={remove.error} />
        </div>
      )}
      {!movies.data ? (
        movies.isError ? (
          <LoadError error={movies.error} onRetry={() => void movies.refetch()} />
        ) : (
          <p className="text-neutral-400">Загружаем фильмы…</p>
        )
      ) : (
        <>
          <AdminTable head={['Название', 'Год', 'Длительность', 'Возраст', 'Жанры', '']}>
            {movies.data.items.map((movie) => (
              <tr key={movie.id}>
                <td className={`${cell} font-medium`}>{movie.title}</td>
                <td className={cell}>{movie.release_year ?? '—'}</td>
                <td className={cell}>{formatDuration(movie.duration_min)}</td>
                <td className={cell}>{movie.age_rating}</td>
                <td className={`${cell} text-neutral-400`}>{movie.genres.map((g) => g.name).join(', ')}</td>
                <td className={cell}>
                  <RowActions
                    deleting={remove.isPending}
                    onEdit={() => { setEditing(movie) }}
                    onDelete={() => { remove.mutate(movie.id) }}
                  />
                </td>
              </tr>
            ))}
          </AdminTable>
          {movies.data.items.length === 0 && <p className="mt-4 text-neutral-400">Ничего не нашлось</p>}
          <Pager total={movies.data.total} offset={list.offset} limit={pageSize} onPage={list.page} />
        </>
      )}
    </>
  )
}

function MovieForm({ movie, onClose }: { movie: Movie | null; onClose: () => void }) {
  const queryClient = useQueryClient()
  const genres = useQuery({
    queryKey: ['genres'],
    queryFn: ({ signal }) => unwrap(api.GET('/genres', { signal })),
    staleTime: 5 * 60_000,
  })
  const save = useMutation({
    mutationFn: (body: MovieInput) =>
      movie
        ? unwrap(api.PUT('/movies/{id}', { params: { path: { id: movie.id } }, body }))
        : unwrap(api.POST('/movies', { body })),
    onSuccess: () => {
      invalidateMovies(queryClient)
      onClose()
    },
  })

  function onSubmit(event: SubmitEvent<HTMLFormElement>) {
    event.preventDefault()
    const form = new FormData(event.currentTarget)
    save.mutate({
      title: formText(form, 'title'),
      duration_min: Number(formText(form, 'duration_min')),
      age_rating: formText(form, 'age_rating') as AgeRating,
      // пустое поле — 0, для API это «год не указан»
      release_year: Number(formText(form, 'release_year')),
      description: formText(form, 'description'),
      poster_url: formText(form, 'poster_url'),
      genre_ids: form.getAll('genre_ids').map(Number),
    })
  }

  const fields = save.error?.fields ?? {}
  const chosen = new Set(movie?.genres.map((g) => g.id))
  return (
    <Panel title={movie ? `Фильм «${movie.title}»` : 'Новый фильм'} onClose={onClose}>
      <form onSubmit={onSubmit} className="space-y-4">
        <Field label="Название" name="title" required maxLength={200} defaultValue={movie?.title} error={fields.title} />
        <div className="grid gap-4 sm:grid-cols-3">
          <Field
            label="Длительность, мин"
            name="duration_min"
            type="number"
            required
            min={1}
            max={400}
            defaultValue={movie?.duration_min}
            error={fields.duration_min}
          />
          <SelectField label="Возраст" name="age_rating" defaultValue={movie?.age_rating ?? '12+'} error={fields.age_rating}>
            {ageRatings.map((r) => (
              <option key={r}>{r}</option>
            ))}
          </SelectField>
          <Field
            label="Год выхода"
            name="release_year"
            type="number"
            min={1895}
            max={2100}
            defaultValue={movie?.release_year}
            hint="Необязательно"
            error={fields.release_year}
          />
        </div>
        <Field label="Ссылка на постер" name="poster_url" type="url" maxLength={2048} defaultValue={movie?.poster_url} hint="Необязательно, ссылка HTTP или HTTPS" error={fields.poster_url} />
        <TextAreaField
          label="Описание"
          name="description"
          rows={3}
          maxLength={5000}
          defaultValue={movie?.description}
          error={fields.description}
        />
        <fieldset>
          <legend className="mb-1.5 text-sm text-neutral-300">Жанры</legend>
          <div className="flex flex-wrap gap-x-5 gap-y-2 text-sm">
            {genres.data?.items.map((g) => (
              <label key={g.id} className="flex items-center gap-2">
                <input type="checkbox" name="genre_ids" value={g.id} defaultChecked={chosen.has(g.id)} className="accent-red-600" />
                {g.name}
              </label>
            ))}
          </div>
          {fields.genre_ids && <p className="mt-1 text-xs text-red-400">{fields.genre_ids}</p>}
        </fieldset>
        <FormError error={save.error} />
        <FormButtons pending={save.isPending} onCancel={onClose} />
      </form>
    </Panel>
  )
}
