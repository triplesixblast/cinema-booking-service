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
