import { useMutation } from '@tanstack/react-query'
import type { SubmitEvent } from 'react'
import { Link, Navigate, useLocation } from 'react-router'

import { login } from '../auth/session'
import { useSession } from '../auth/useSession'
import { AuthCard, Field, FormError, SubmitButton } from '../components/form'
import { formText } from '../lib/formData'
import { redirectTarget } from '../lib/redirect'

export function LoginPage() {
  const session = useSession()
  const location = useLocation()
  const mutation = useMutation({ mutationFn: login })

  if (session.status === 'signed-in') {
    return <Navigate to={redirectTarget(location.state)} replace />
  }

  function onSubmit(event: SubmitEvent<HTMLFormElement>) {
    event.preventDefault()
    const form = new FormData(event.currentTarget)
    mutation.mutate({ email: formText(form, 'email'), password: formText(form, 'password') })
  }

  const fields = mutation.error?.fields ?? {}
  return (
    <AuthCard
      title="Вход"
      footer={
        <>
          Нет аккаунта?{' '}
          <Link to="/register" state={location.state as unknown} className="text-red-400 hover:text-red-300">
            Зарегистрируйтесь
          </Link>
        </>
      }
    >
      <form onSubmit={onSubmit} className="space-y-4">
        <Field label="Email" name="email" type="email" autoComplete="email" required error={fields.email} />
        <Field label="Пароль" name="password" type="password" autoComplete="current-password" required error={fields.password} />
        <FormError error={mutation.error} />
        <SubmitButton pending={mutation.isPending}>Войти</SubmitButton>
      </form>
    </AuthCard>
  )
}
