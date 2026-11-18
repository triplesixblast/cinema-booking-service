import { useEffect, useEffectEvent, useState, type ReactNode } from 'react'

import type { ApiError } from '../api/errors'
import type { components } from '../api/schema'
import type { Cart } from '../booking/useBooking'
import { formatPrice, formatSeat, plural, sumPrices } from '../lib/format'
import { FormError } from './form'

type Seat = components['schemas']['Seat']
type Order = components['schemas']['Order']

export const maxSeats = 10

type BookingPanelProps = {
  chosen: Seat[]
  held: Cart | null
  // выбор отличается от брони: её нужно обновить, прежде чем платить
  dirty: boolean
  heldElsewhere: boolean
  deadline: number
  expired: boolean
  busy: boolean
  error: ApiError | null
  onLock: () => void
  onUnlock: () => void
  onPay: () => void
  onExpire: () => void
}

export function BookingPanel(props: BookingPanelProps) {
  const { chosen, held, dirty, busy } = props
  const total = held && !dirty ? held.total : sumPrices(chosen.map((s) => s.price))

  return (
    <Card>
      {chosen.length === 0 && !held ? (
        <p className="text-neutral-400">Выберите места на схеме, не больше {maxSeats} за раз</p>
      ) : (
        <>
          <ul className="flex flex-wrap gap-2 text-sm">
            {chosen.map((seat) => (
              <li key={seat.id} className="rounded-md bg-neutral-800 px-2 py-1">
                {formatSeat(seat)} · {formatPrice(seat.price)}
              </li>
            ))}
          </ul>
          <div className="mt-4 flex flex-wrap items-center gap-x-6 gap-y-3">
            <p>
              {plural(chosen.length, 'место', 'места', 'мест')} на <span className="font-semibold">{formatPrice(total)}</span>
            </p>
            {held && (
              <p className="text-sm text-neutral-400">
                Бронь действует ещё <Countdown key={props.deadline} deadline={props.deadline} onExpire={props.onExpire} />
              </p>
            )}
            <div className="flex gap-3 sm:ml-auto">
              {held && (
                <Button kind="secondary" disabled={busy} onClick={props.onUnlock}>
                  Отменить бронь
                </Button>
              )}
              {chosen.length > 0 &&
                (held && !dirty ? (
                  <Button disabled={busy} onClick={props.onPay}>
                    Оплатить
                  </Button>
                ) : (
                  <Button disabled={busy} onClick={props.onLock}>
                    {held ? 'Обновить бронь' : 'Забронировать'}
                  </Button>
                ))}
            </div>
          </div>
        </>
      )}
      {chosen.length >= maxSeats && <Note>Больше {maxSeats} мест за раз выбрать нельзя</Note>}
      {props.heldElsewhere && !held && <Note>У вас есть бронь на другой сеанс: новая бронь её заменит</Note>}
      {props.expired && <Note>Время брони вышло, места освобождены</Note>}
      {props.error && (
        <div className="mt-4">
          <FormError error={props.error} />
        </div>
      )}
    </Card>
  )
}

export function OrderDone({ order }: { order: Order }) {
  return (
    <Card>
      <p className="text-lg font-semibold text-emerald-400">Заказ № {order.id} оплачен</p>
      <p className="mt-1 text-neutral-300">
        {plural(order.tickets.length, 'билет', 'билета', 'билетов')} на {formatPrice(order.total)}
      </p>
      <ul className="mt-3 flex flex-wrap gap-2 text-sm">
        {order.tickets.map((t) => (
          <li key={t.id} className="rounded-md bg-neutral-800 px-2 py-1">
            {formatSeat(t)}
          </li>
        ))}
      </ul>
    </Card>
  )
}

export function Card({ children }: { children: ReactNode }) {
  return (
    <div className="sticky bottom-4 rounded-xl border border-neutral-800 bg-neutral-900/95 p-5 shadow-2xl shadow-black/50 backdrop-blur">
      {children}
    </div>
  )
}

function Note({ children }: { children: ReactNode }) {
  return <p className="mt-3 text-sm text-amber-300">{children}</p>
}

function Button({ kind = 'primary', ...props }: { kind?: 'primary' | 'secondary'; disabled: boolean; onClick: () => void; children: ReactNode }) {
  const colors =
    kind === 'primary' ? 'bg-red-600 text-white hover:bg-red-500' : 'border border-neutral-700 text-neutral-200 hover:border-neutral-500'
  return <button type="button" {...props} className={`rounded-lg px-4 py-2 font-medium transition disabled:cursor-wait disabled:opacity-60 ${colors}`} />
}

// таймер идёт от expires_in сервера, а не от expires_at: часы клиента могут спешить
function Countdown({ deadline, onExpire }: { deadline: number; onExpire: () => void }) {
  const [left, setLeft] = useState(() => secondsUntil(deadline))
  const expire = useEffectEvent(onExpire)
  useEffect(() => {
    const timer = setInterval(() => {
      const next = secondsUntil(deadline)
      setLeft(next)
      if (next === 0) {
        clearInterval(timer)
        expire()
      }
    }, 1000)
    return () => {
      clearInterval(timer)
    }
  }, [deadline])

  const mm = String(Math.floor(left / 60)).padStart(2, '0')
  const ss = String(left % 60).padStart(2, '0')
  return (
    <span className={`font-semibold tabular-nums ${left < 60 ? 'text-red-400' : 'text-white'}`}>
      {mm}:{ss}
    </span>
  )
}

function secondsUntil(deadline: number): number {
  return Math.max(0, Math.ceil((deadline - Date.now()) / 1000))
}
