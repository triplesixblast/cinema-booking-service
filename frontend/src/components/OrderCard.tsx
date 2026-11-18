import { useState } from 'react'
import { Link } from 'react-router'

import type { components } from '../api/schema'
import { useRefund } from '../booking/useOrders'
import { formatDateTime, formatPrice, formatSeat, formatShowtime, plural, seatTypeNames, sumPrices } from '../lib/format'
import { Button, FormError } from './form'

type Order = components['schemas']['Order']

const statuses: Record<Order['status'], { label: string; colors: string }> = {
  paid: { label: 'Оплачен', colors: 'bg-emerald-500/15 text-emerald-400' },
  refunded: { label: 'Возвращён', colors: 'bg-neutral-700/60 text-neutral-300' },
  pending: { label: 'Ждёт оплаты', colors: 'bg-amber-500/15 text-amber-400' },
  cancelled: { label: 'Отменён', colors: 'bg-neutral-700/60 text-neutral-400' },
}

export function OrderCard({ order }: { order: Order }) {
  const refund = useRefund()
  const [confirming, setConfirming] = useState(false)
  const { session } = order
  const status = statuses[order.status]
  // сумма заказа в базе считается по активным билетам, после возврата она нулевая
  const refunded = order.status === 'refunded'
  const amount = refunded ? sumPrices(order.tickets.map((t) => t.price)) : order.total

  return (
    <li className="rounded-xl border border-neutral-800 bg-neutral-900/60 p-5">
      <div className="flex items-start justify-between gap-3">
        <div className="min-w-0">
          <h2 className="text-lg font-medium">
            <Link to={`/sessions/${String(session.id)}`} className="transition hover:text-red-400">
              {session.movie.title}
            </Link>
            <span className="ml-2 rounded border border-neutral-700 px-1.5 py-0.5 align-middle text-xs text-neutral-300">
              {session.movie.age_rating}
            </span>
          </h2>
          <p className="mt-1 text-sm text-neutral-400 first-letter:uppercase">{formatShowtime(session)}</p>
        </div>
        <span className={`shrink-0 rounded px-2 py-0.5 text-xs font-medium ${status.colors}`}>{status.label}</span>
      </div>

      <ul className="mt-4 flex flex-wrap gap-2 text-sm">
        {order.tickets.map((t) => (
          <li
            key={t.id}
            className={`rounded-md bg-neutral-800 px-2 py-1 ${t.status === 'refunded' ? 'text-neutral-500 line-through' : ''}`}
          >
            {formatSeat(t)} · {seatTypeNames[t.seat_type]} · {formatPrice(t.price)}
          </li>
        ))}
      </ul>

      <div className="mt-4 flex flex-wrap items-center gap-x-6 gap-y-3 text-sm">
        <p className="text-neutral-400">
          Заказ № {order.id} от {formatDateTime(order.created_at)} · {refunded && 'возвращено '}
          <span className="font-semibold text-neutral-100">{formatPrice(amount)}</span>
        </p>
        {order.refundable &&
          (confirming ? (
            <div className="flex flex-wrap items-center gap-3 sm:ml-auto">
              <span>
                Вернуть {plural(order.tickets.length, 'билет', 'билета', 'билетов')} на {formatPrice(order.total)}?
              </span>
              <Button
                disabled={refund.isPending}
                onClick={() => {
                  refund.mutate(order.id, {
                    onSettled: () => {
                      setConfirming(false)
                    },
                  })
                }}
              >
                Вернуть
              </Button>
              <Button
                kind="secondary"
                disabled={refund.isPending}
                onClick={() => {
                  setConfirming(false)
                }}
              >
                Не надо
              </Button>
            </div>
          ) : (
            <div className="sm:ml-auto">
              <Button
                kind="secondary"
                disabled={false}
                onClick={() => {
                  refund.reset()
                  setConfirming(true)
                }}
              >
                Вернуть билеты
              </Button>
            </div>
          ))}
        {order.status === 'paid' && !order.refundable && (
          <p className="text-neutral-500 sm:ml-auto">Вернуть билеты можно не позже чем за час до начала сеанса</p>
        )}
      </div>
      {refund.error && (
        <div className="mt-4">
          <FormError error={refund.error} />
        </div>
      )}
    </li>
  )
}
