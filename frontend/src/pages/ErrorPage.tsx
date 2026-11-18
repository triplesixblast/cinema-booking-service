import { isRouteErrorResponse, Link, useRouteError } from 'react-router'

// ErrorPage стоит и на неизвестных адресах, и как errorElement: ошибки там нет — это 404
export function ErrorPage() {
  const error = useRouteError()
  const notFound = !error || (isRouteErrorResponse(error) && error.status === 404)
  return (
    <div className="mx-auto mt-16 max-w-md text-center">
      <p className="text-6xl font-bold text-red-500">{notFound ? '404' : 'Ой'}</p>
      <h1 className="mt-4 text-xl font-semibold">{notFound ? 'Страница не найдена' : 'Что-то пошло не так'}</h1>
      <p className="mt-2 text-neutral-400">
        {notFound ? 'Возможно, сеанс уже прошёл или адрес набран с ошибкой.' : 'Обновите страницу или вернитесь на афишу.'}
      </p>
      <Link to="/" className="mt-6 inline-block text-red-400 hover:text-red-300">
        На афишу
      </Link>
    </div>
  )
}
