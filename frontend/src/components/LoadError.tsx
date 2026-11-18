import type { ApiError } from '../api/errors'

export function LoadError({ error, onRetry }: { error: ApiError; onRetry: () => void }) {
  return (
    <div role="alert" className="flex items-center gap-4 text-red-300">
      <p>{error.message}</p>
      <button type="button" onClick={onRetry} className="text-sm text-neutral-300 underline hover:text-white">
        Повторить
      </button>
    </div>
  )
}
