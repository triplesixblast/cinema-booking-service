import { useQuery } from '@tanstack/react-query'

import { api } from '../api/client'
import { unwrap } from '../api/errors'
import type { components } from '../api/schema'
import { formatDuration } from '../lib/format'

type Movie = components['schemas']['Movie']

export function MoviesPage() {
  const movies = useQuery({
    queryKey: ['movies'],
    queryFn: ({ signal }) => unwrap(api.GET('/movies', { params: { query: { limit: 100 } }, signal })),
  })

  return (
    <section>
      <h1 className="mb-6 text-3xl font-semibold">Фильмы в прокате</h1>
      {movies.isPending && <p className="text-neutral-400">Загружаем фильмы…</p>}
      {movies.isError && (
        <div className="flex items-center gap-4 text-red-300">
          <p>{movies.error.message}</p>
          <button type="button" onClick={() => void movies.refetch()} className="text-sm text-neutral-300 underline hover:text-white">
            Повторить
          </button>
        </div>
      )}
      {movies.isSuccess && (
        <ul className="grid gap-4 sm:grid-cols-2 lg:grid-cols-3">
          {movies.data.items.map((movie) => (
            <MovieCard key={movie.id} movie={movie} />
          ))}
        </ul>
      )}
    </section>
  )
}

function MovieCard({ movie }: { movie: Movie }) {
  return (
    <li className="rounded-xl border border-neutral-800 bg-neutral-900/60 p-5">
      <div className="flex items-start justify-between gap-3">
        <h2 className="text-lg font-medium">{movie.title}</h2>
        <span className="shrink-0 rounded border border-neutral-700 px-1.5 py-0.5 text-xs text-neutral-300">
          {movie.age_rating}
        </span>
      </div>
      <p className="mt-1 text-sm text-neutral-400">
        {[movie.release_year, formatDuration(movie.duration_min)].filter(Boolean).join(' · ')}
      </p>
      {movie.genres.length > 0 && (
        <p className="mt-3 text-sm text-neutral-300">{movie.genres.map((g) => g.name).join(', ')}</p>
      )}
      {movie.description && <p className="mt-3 line-clamp-3 text-sm text-neutral-400">{movie.description}</p>}
    </li>
  )
}
