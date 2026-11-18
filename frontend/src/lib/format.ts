import type { components } from '../api/schema'
import { cinemaTimeZone } from './days'

const timeFormat = new Intl.DateTimeFormat('ru-RU', { hour: '2-digit', minute: '2-digit', timeZone: cinemaTimeZone })
const dateFormat = new Intl.DateTimeFormat('ru-RU', {
  weekday: 'long',
  day: 'numeric',
  month: 'long',
  timeZone: cinemaTimeZone,
})
const priceFormat = new Intl.NumberFormat('ru-RU', {
  style: 'currency',
  currency: 'RUB',
  minimumFractionDigits: 2,
  trailingZeroDisplay: 'stripIfInteger',
})
const pluralRules = new Intl.PluralRules('ru-RU')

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

// formatDate — «четверг, 19 ноября»
export function formatDate(iso: string): string {
  return dateFormat.format(new Date(iso))
}

// у зала IMAX имя совпадает с форматом, второй раз его не пишем
export function formatHall(hall: components['schemas']['SessionHall']): string {
  return hall.name === hall.hall_type ? hall.name : `${hall.name} · ${hall.hall_type}`
}

// цена приходит строкой с копейками, здесь её только показывают
export function formatPrice(money: string): string {
  return priceFormat.format(Number(money))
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
