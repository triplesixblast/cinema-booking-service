import { Link, Navigate } from 'react-router'

import { useSession } from '../auth/useSession'
import { useMyOrders } from '../booking/useOrders'
import { LoadError } from '../components/LoadError'
import { OrderCard } from '../components/OrderCard'

export function OrdersPage() {
  const session = useSession()
  const orders = useMyOrders()

  if (session.status === 'guest') {
    return <Navigate to="/login" state={{ from: '/orders' }} replace />
  }

  const items = orders.data?.pages.flatMap((page) => page.items) ?? []
  return (
    <section>
      <h1 className="mb-6 text-3xl font-semibold">Мои заказы</h1>
      {/* после неудачной дозагрузки уже полученные заказы остаются на месте */}
      {!orders.data &&
        (orders.isError ? (
          <LoadError error={orders.error} onRetry={() => void orders.refetch()} />
        ) : (
          <p className="text-neutral-400">Загружаем заказы…</p>
        ))}
      {orders.data && items.length === 0 && (
        <p className="text-neutral-400">
          Вы ещё ничего не купили.{' '}
          <Link to="/" className="text-red-400 hover:text-red-300">
            Выбрать сеанс в афише
          </Link>
        </p>
      )}
      <ul className="space-y-4">
        {items.map((order) => (
          <OrderCard key={order.id} order={order} />
        ))}
      </ul>
      {orders.hasNextPage && (
        <button
          type="button"
          disabled={orders.isFetchingNextPage}
          onClick={() => void orders.fetchNextPage()}
          className="mt-6 rounded-lg border border-neutral-700 px-4 py-2 text-sm text-neutral-200 transition hover:border-neutral-500 disabled:cursor-wait disabled:opacity-60"
        >
          {orders.isFetchingNextPage ? 'Загружаем…' : 'Показать ещё'}
        </button>
      )}
      {orders.isFetchNextPageError && (
        <div className="mt-4">
          <LoadError error={orders.error} onRetry={() => void orders.fetchNextPage()} />
        </div>
      )}
    </section>
  )
}
