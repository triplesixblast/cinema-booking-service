import { useId, type InputHTMLAttributes, type ReactNode } from 'react'

import type { ApiError } from '../api/errors'

type FieldProps = InputHTMLAttributes<HTMLInputElement> & {
  label: string
  error?: string | undefined
  hint?: string
}

export function Field({ label, error, hint, ...input }: FieldProps) {
  const noteId = useId()
  const note = error ?? hint
  return (
    <label className="block">
      <span className="mb-1.5 block text-sm text-neutral-300">{label}</span>
      <input
        {...input}
        aria-invalid={error ? true : undefined}
        aria-describedby={note ? noteId : undefined}
        className="block w-full rounded-lg border border-neutral-700 bg-neutral-900 px-3 py-2 text-neutral-100 outline-none placeholder:text-neutral-500 focus:border-red-500 focus:ring-2 focus:ring-red-500/30 aria-invalid:border-red-500"
      />
      {note && (
        <span id={noteId} className={`mt-1 block text-xs ${error ? 'text-red-400' : 'text-neutral-500'}`}>
          {note}
        </span>
      )}
    </label>
  )
}

export function Button({ kind = 'primary', ...props }: { kind?: 'primary' | 'secondary'; disabled: boolean; onClick: () => void; children: ReactNode }) {
  const colors =
    kind === 'primary' ? 'bg-red-600 text-white hover:bg-red-500' : 'border border-neutral-700 text-neutral-200 hover:border-neutral-500'
  return <button type="button" {...props} className={`rounded-lg px-4 py-2 font-medium transition disabled:cursor-wait disabled:opacity-60 ${colors}`} />
}

export function SubmitButton({ pending, children }: { pending: boolean; children: ReactNode }) {
  return (
    <button
      type="submit"
      disabled={pending}
      className="w-full rounded-lg bg-red-600 px-4 py-2.5 font-medium text-white transition hover:bg-red-500 disabled:cursor-wait disabled:opacity-60"
    >
      {children}
    </button>
  )
}

// FormError показывает ошибку формы целиком; ошибки по полям выводятся у самих полей
export function FormError({ error }: { error: ApiError | null }) {
  if (!error || error.code === 'validation_failed') {
    return null
  }
  return (
    <p role="alert" className="rounded-lg border border-red-900 bg-red-950/50 px-3 py-2 text-sm text-red-300">
      {error.message}
    </p>
  )
}

export function AuthCard({ title, children, footer }: { title: string; children: ReactNode; footer: ReactNode }) {
  return (
    <div className="mx-auto mt-8 max-w-sm rounded-2xl border border-neutral-800 bg-neutral-900/60 p-8 shadow-2xl shadow-red-950/20">
      <h1 className="mb-6 text-2xl font-semibold">{title}</h1>
      {children}
      <p className="mt-6 text-center text-sm text-neutral-400">{footer}</p>
    </div>
  )
}
