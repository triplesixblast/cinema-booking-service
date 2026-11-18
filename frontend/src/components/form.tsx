import {
  useId,
  type InputHTMLAttributes,
  type ReactNode,
  type SelectHTMLAttributes,
  type TextareaHTMLAttributes,
} from 'react'

import type { ApiError } from '../api/errors'

export const controlClass =
  'block w-full rounded-lg border border-neutral-700 bg-neutral-900 px-3 py-2 text-neutral-100 outline-none placeholder:text-neutral-500 focus:border-red-500 focus:ring-2 focus:ring-red-500/30 aria-invalid:border-red-500'

type Labeled = {
  label: string
  error?: string | undefined
  hint?: string
}

type ControlProps = { 'aria-invalid': true | undefined; 'aria-describedby': string | undefined; className: string }

// LabeledControl — подпись и подсказка или ошибка под полем, общие для input, select и textarea
function LabeledControl({ label, error, hint, control }: Labeled & { control: (props: ControlProps) => ReactNode }) {
  const noteId = useId()
  const note = error ?? hint
  return (
    <label className="block">
      <span className="mb-1.5 block text-sm text-neutral-300">{label}</span>
      {control({ 'aria-invalid': error ? true : undefined, 'aria-describedby': note ? noteId : undefined, className: controlClass })}
      {note && (
        <span id={noteId} className={`mt-1 block text-xs ${error ? 'text-red-400' : 'text-neutral-500'}`}>
          {note}
        </span>
      )}
    </label>
  )
}

export function Field({ label, error, hint, ...input }: InputHTMLAttributes<HTMLInputElement> & Labeled) {
  return <LabeledControl label={label} error={error} hint={hint} control={(props) => <input {...input} {...props} />} />
}

export function SelectField({ label, error, hint, ...select }: SelectHTMLAttributes<HTMLSelectElement> & Labeled) {
  return <LabeledControl label={label} error={error} hint={hint} control={(props) => <select {...select} {...props} />} />
}

export function TextAreaField({ label, error, hint, ...area }: TextareaHTMLAttributes<HTMLTextAreaElement> & Labeled) {
  return <LabeledControl label={label} error={error} hint={hint} control={(props) => <textarea {...area} {...props} />} />
}

type ButtonProps = {
  kind?: 'primary' | 'secondary'
  type?: 'button' | 'submit'
  disabled?: boolean
  onClick?: () => void
  children: ReactNode
}

export function Button({ kind = 'primary', type = 'button', ...props }: ButtonProps) {
  const colors =
    kind === 'primary' ? 'bg-red-600 text-white hover:bg-red-500' : 'border border-neutral-700 text-neutral-200 hover:border-neutral-500'
  return (
    <button
      type={type}
      {...props}
      className={`rounded-lg px-4 py-2 font-medium transition disabled:cursor-not-allowed disabled:opacity-60 ${colors}`}
    />
  )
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
