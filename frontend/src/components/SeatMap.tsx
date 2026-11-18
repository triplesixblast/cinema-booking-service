import { useEffect, useRef } from 'react'

import type { components } from '../api/schema'
import { formatPrice, formatSeat } from '../lib/format'
import { groupBy } from '../lib/groupBy'

type Seat = components['schemas']['Seat']
type SeatType = components['schemas']['SeatType']
// selected — выбрано на странице, но ещё не забронировано
type SeatView = components['schemas']['SeatStatus'] | 'selected'

const seatTypes: SeatType[] = ['standard', 'vip', 'sofa']

const typeNames: Record<SeatType, string> = { standard: 'Обычное', vip: 'VIP', sofa: 'Диван' }
const viewNames: Record<SeatView, string> = {
  free: 'свободно',
  selected: 'выбрано',
  mine: 'ваша бронь',
  locked: 'занято',
  sold: 'продано',
}

// свободное место окрашено по типу, остальные — по статусу
const freeColors: Record<SeatType, string> = {
  standard: 'border-neutral-500 text-neutral-300',
  vip: 'border-amber-500 bg-amber-500/10 text-amber-200',
  sofa: 'border-violet-500 bg-violet-500/15 text-violet-200',
}
const takenColors: Record<Exclude<SeatView, 'free'>, string> = {
  selected: 'border-red-500 bg-red-500/25 text-red-100',
  mine: 'border-red-500 bg-red-600 text-white',
  locked: 'border-sky-600 bg-sky-600/40 text-sky-100',
  sold: 'border-transparent bg-neutral-800 text-neutral-600',
}

function seatView(seat: Seat, chosen: boolean): SeatView {
  if (chosen) {
    return seat.status === 'mine' ? 'mine' : 'selected'
  }
  // своё место, снятое с выбора, освободится при обновлении брони
  return seat.status === 'mine' ? 'free' : seat.status
}

const seatShape = 'flex items-center justify-center rounded-t-lg rounded-b-sm border'

type SeatMapProps = {
  seats: Seat[]
  selected: ReadonlySet<number>
  // без onToggle схему можно только смотреть
  onToggle?: ((seat: Seat) => void) | undefined
  canAdd: boolean
}

export function SeatMap({ seats, selected, onToggle, canAdd }: SeatMapProps) {
  const scroller = useRef<HTMLDivElement>(null)
  // на телефоне зал шире экрана: открываем его с середины, а не с левого края
  useEffect(() => {
    const el = scroller.current
    if (el) {
      el.scrollLeft = (el.scrollWidth - el.clientWidth) / 2
    }
  }, [])

  const rows = [...groupBy(seats, (s) => s.row)]
  return (
    <div ref={scroller} className="-mx-4 overflow-x-auto px-4 pb-2">
      <div className="mx-auto w-max">
        <div className="mx-auto h-1.5 w-4/5 rounded-full bg-neutral-300 shadow-[0_10px_40px_rgba(212,212,212,0.35)]" />
        <p className="mt-2 mb-10 text-center text-xs tracking-[0.4em] text-neutral-500 uppercase">Экран</p>
        <div className="space-y-1.5">
          {rows.map(([row, rowSeats]) => (
            <div key={row} className="flex items-center justify-center gap-3">
              <RowNumber row={row} />
              <ul className="flex gap-1">
                {rowSeats.map((seat) => {
                  const chosen = selected.has(seat.id)
                  const view = seatView(seat, chosen)
                  const label = `${formatSeat(seat)}, ${typeNames[seat.seat_type]}, ${formatPrice(seat.price)}, ${viewNames[view]}`
                  const enabled = onToggle && (seat.status === 'free' || seat.status === 'mine') && (chosen || canAdd)
                  return (
                    <li key={seat.id}>
                      <button
                        type="button"
                        title={label}
                        aria-label={label}
                        aria-pressed={onToggle ? chosen : undefined}
                        disabled={!enabled}
                        onClick={() => onToggle?.(seat)}
                        className={`${seatShape} size-7 text-[10px] transition enabled:cursor-pointer enabled:hover:border-red-400 ${view === 'free' ? freeColors[seat.seat_type] : takenColors[view]}`}
                      >
                        {seat.number}
                      </button>
                    </li>
                  )
                })}
              </ul>
              <RowNumber row={row} />
            </div>
          ))}
        </div>
      </div>
    </div>
  )
}

function RowNumber({ row }: { row: number }) {
  return <span className="w-5 text-center text-xs text-neutral-500 tabular-nums">{row}</span>
}

export function SeatLegend({ seats }: { seats: Seat[] }) {
  // цена зависит только от типа места, поэтому любое место типа годится
  const prices = new Map(seats.map((s) => [s.seat_type, s.price]))
  const items = [
    ...seatTypes.flatMap((type) => {
      const price = prices.get(type)
      return price ? [{ key: type, colors: freeColors[type], label: `${typeNames[type]} · ${formatPrice(price)}` }] : []
    }),
    { key: 'selected', colors: takenColors.selected, label: 'Выбрано' },
    { key: 'mine', colors: takenColors.mine, label: 'Ваша бронь' },
    { key: 'locked', colors: takenColors.locked, label: 'Выбирают другие' },
    { key: 'sold', colors: takenColors.sold, label: 'Продано' },
  ]
  return (
    <ul className="flex flex-wrap justify-center gap-x-5 gap-y-2 text-sm text-neutral-300">
      {items.map((item) => (
        <li key={item.key} className="flex items-center gap-2">
          <span className={`${seatShape} size-5 ${item.colors}`} />
          {item.label}
        </li>
      ))}
    </ul>
  )
}
