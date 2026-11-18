import { useMutation } from '@tanstack/react-query'
import type { SubmitEvent } from 'react'
import { Link, Navigate, useLocation } from 'react-router'

import { register } from '../auth/session'
import { useSession } from '../auth/useSession'
import { AuthCard, Field, FormError, SubmitButton } from '../components/form'
import { formText } from '../lib/formData'
import { redirectTarget } from '../lib/redirect'

export function RegisterPage() {
  const session = useSession()
  const location = useLocation()
  const mutation = useMutation({ mutationFn: register })

  if (session.status === 'signed-in') {
    return <Navigate to={redirectTarget(location.state)} replace />
  }

  function onSubmit(event: SubmitEvent<HTMLFormElement>) {
    event.preventDefault()
    const form = new FormData(event.currentTarget)
    const phone = formText(form, 'phone').trim()
    mutation.mutate({
      full_name: formText(form, 'full_name'),
      email: formText(form, 'email'),
      password: formText(form, 'password'),
      ...(phone && { phone }),
    })
  }

  const fields = mutation.error?.fields ?? {}
  return (
    <AuthCard
      title="Регистрация"
      footer={
        <>
          Уже есть аккаунт?{' '}
          <Link to="/login" state={location.state as unknown} className="text-red-400 hover:text-red-300">
            Войдите
          </Link>
        </>
      }
    >
      <form onSubmit={onSubmit} className="space-y-4">
        <Field label="Имя и фамилия" name="full_name" autoComplete="name" required maxLength={150} error={fields.full_name} />
        <Field label="Email" name="email" type="email" autoComplete="email" required maxLength={150} error={fields.email} />
        <Field
          label="Телефон"
          name="phone"
          type="tel"
          autoComplete="tel"
          placeholder="+79001234567"
          hint="Необязательно"
          error={fields.phone}
        />
        <Field
          label="Пароль"
          name="password"
          type="password"
          autoComplete="new-password"
          required
          minLength={8}
          hint="Не короче 8 символов"
          error={fields.password}
        />
        <FormError error={mutation.error} />
        <SubmitButton pending={mutation.isPending}>Зарегистрироваться</SubmitButton>
      </form>
    </AuthCard>
  )
}
