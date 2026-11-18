import type { components } from '../api/schema'
import { cinemaTimeZone } from './days'

const timeFormat = new Intl.DateTimeFormat('ru-RU', { hour: '2-digit', minute: '2-digit', timeZone: cinemaTimeZone })
const dateFormat = new Intl.DateTimeFormat('ru-RU', {
  weekday: 'long',
  day: 'numeric',
  month: 'long',
  timeZone: cinemaTimeZone,
})
const dateTimeFormat = new Intl.DateTimeFormat('ru-RU', {
  day: 'numeric',
  month: 'long',
  hour: '2-digit',
  minute: '2-digit',
  timeZone: cinemaTimeZone,
})
const priceFormat = new Intl.NumberFormat('ru-RU', {
  style: 'currency',
  currency: 'RUB',
  minimumFractionDigits: 2,
  trailingZeroDisplay: 'stripIfInteger',
})
const pluralRules = new Intl.PluralRules('ru-RU')

export const seatTypeNames: Record<components['schemas']['SeatType'], string> = {
  standard: 'Обычное',
  vip: 'VIP',
  sofa: 'Диван',
}

export function formatDuration(minutes: number): string {
  const h = Math.floor(minutes / 60)
  const m = minutes % 60
  if (h === 0) {
    return `${String(m)} мин`
  }
  return m === 0 ? `${String(h)} ч` : `${String(h)} ч ${String(m)} мин`
}

export function formatTime(iso: string): string {
  return timeFormat.format(new Date(iso))
}

// formatDateTime — «18 ноября в 22:15»
export function formatDateTime(iso: string): string {
  return dateTimeFormat.format(new Date(iso))
}

// у зала IMAX имя совпадает с форматом, второй раз его не пишем
export function formatHall(hall: components['schemas']['SessionHall']): string {
  return hall.name === hall.hall_type ? hall.name : `${hall.name} · ${hall.hall_type}`
}

// formatShowtime — «четверг, 19 ноября, 10:00–12:22 · IMAX»
export function formatShowtime(s: { starts_at: string; ends_at: string; hall: components['schemas']['SessionHall'] }): string {
  return `${dateFormat.format(new Date(s.starts_at))}, ${formatTime(s.starts_at)}–${formatTime(s.ends_at)} · ${formatHall(s.hall)}`
}

// цена приходит строкой с копейками, здесь её только показывают
export function formatPrice(money: string): string {
  return priceFormat.format(Number(money))
}

// sumPrices — сумма для показа до брони; считаем в копейках, чтобы не копить ошибку дробей
export function sumPrices(prices: string[]): string {
  const kopecks = prices.reduce((sum, p) => sum + Math.round(Number(p) * 100), 0)
  return (kopecks / 100).toFixed(2)
}

export function formatSeat(seat: { row: number; number: number }): string {
  return `Ряд ${String(seat.row)}, место ${String(seat.number)}`
}

// plural — число со словом в нужной форме: 1 место, 3 места, 5 мест
export function plural(n: number, one: string, few: string, many: string): string {
  switch (pluralRules.select(n)) {
    case 'one':
      return `${String(n)} ${one}`
    case 'few':
      return `${String(n)} ${few}`
    default:
      return `${String(n)} ${many}`
  }
}
