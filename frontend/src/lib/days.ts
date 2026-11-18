// время сеансов показываем по поясу кинотеатра, а не браузера
export const cinemaTimeZone = 'Europe/Moscow'

const keyFormat = new Intl.DateTimeFormat('en-CA', {
  timeZone: cinemaTimeZone,
  year: 'numeric',
  month: '2-digit',
  day: '2-digit',
})
const weekdayFormat = new Intl.DateTimeFormat('ru-RU', { weekday: 'short', timeZone: 'UTC' })
const dateFormat = new Intl.DateTimeFormat('ru-RU', { day: 'numeric', month: 'short', timeZone: 'UTC' })

export type Day = {
  key: string
  weekday: string
  date: string
  weekend: boolean
}

// dayKey — день по поясу кинотеатра в виде 2026-11-18
export function dayKey(date: Date): string {
  return keyFormat.format(date)
}

const wallFormat = new Intl.DateTimeFormat('en-CA', {
  timeZone: cinemaTimeZone,
  year: 'numeric',
  month: '2-digit',
  day: '2-digit',
  hour: '2-digit',
  minute: '2-digit',
  hourCycle: 'h23',
})
const offsetFormat = new Intl.DateTimeFormat('en-US', { timeZone: cinemaTimeZone, timeZoneName: 'longOffset' })

// toWallTime — время в поясе кинотеатра для <input type="datetime-local">: 2026-11-19T18:00
export function toWallTime(iso: string): string {
  const parts = wallFormat.formatToParts(new Date(iso))
  const part = (type: Intl.DateTimeFormatPartTypes) => parts.find((p) => p.type === type)?.value ?? ''
  return `${part('year')}-${part('month')}-${part('day')}T${part('hour')}:${part('minute')}`
}

// fromWallTime — время из поля ввода со смещением пояса кинотеатра: 2026-11-19T18:00:00+03:00.
// смещение берётся на эту дату, а не на сегодня: так переживёт и возврат перевода часов
export function fromWallTime(wall: string): string {
  const name = offsetFormat.formatToParts(new Date(`${wall}:00Z`)).find((p) => p.type === 'timeZoneName')?.value
  // для нулевого смещения Intl пишет просто «GMT»
  const offset = name && name !== 'GMT' ? name.slice(3) : '+00:00'
  return `${wall}:00${offset}`
}

// week — семь дней начиная с сегодняшнего; ключ дня разбирается как полночь UTC,
// поэтому дальше пояс уже не влияет на подписи
export function week(now: Date): Day[] {
  const today = new Date(`${dayKey(now)}T00:00:00Z`)
  return Array.from({ length: 7 }, (_, i) => {
    const day = new Date(today)
    day.setUTCDate(today.getUTCDate() + i)
    return {
      key: day.toISOString().slice(0, 10),
      weekday: ['Сегодня', 'Завтра'][i] ?? weekdayFormat.format(day),
      date: dateFormat.format(day),
      weekend: day.getUTCDay() === 0 || day.getUTCDay() === 6,
    }
  })
}
