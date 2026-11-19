import { keepPreviousData, skipToken, useQuery, type UseQueryResult } from '@tanstack/react-query'
import { useState, type ReactNode } from 'react'
import { Navigate, NavLink, useParams, useSearchParams } from 'react-router'

import { api } from '../../api/client'
import { unwrap } from '../../api/errors'
import { AdminTable, cell, SearchBox } from '../../components/admin'
import { Meter, RankedBars, type BarRow } from '../../components/charts'
import { controlClass } from '../../components/form'
import { LoadError } from '../../components/LoadError'
import { dayKey } from '../../lib/days'
import { formatDateTime, formatHall, formatPrice, formatTime, plural, seatTypeNames, sumPrices } from '../../lib/format'
import { ErrorPage } from '../ErrorPage'

const reports = [
  {
    slug: 'revenue-by-hall',
    title: 'Выручка по залам',
    about: 'Проданные билеты, выручка и средняя цена билета в каждом зале',
    View: HallRevenue,
  },
  {
    slug: 'movies-above-average',
    title: 'Фильмы выше средней',
    about: 'Фильмы с выручкой больше средней по всем фильмам. Данные из материализованного представления, оно обновляется в фоне',
    View: MoviesAboveAverage,
  },
  {
    slug: 'seat-types',
    title: 'Типы мест',
    about: 'Сколько мест каждого типа продано и на какую сумму',
    View: SeatTypes,
  },
  {
    slug: 'top-customers',
    title: 'Топ клиентов',
    about: 'Десять клиентов, потративших больше всех; при равных суммах место общее',
    View: TopCustomers,
  },
  {
    slug: 'occupancy',
    title: 'Заполненность сеанса',
    about: 'Доля проданных мест и число свободных, их считают функции в базе',
    View: Occupancy,
  },
  {
    slug: 'customer-tickets',
    title: 'Билеты клиента',
    about: 'Действующие билеты клиента по всем его заказам',
    View: CustomerTickets,
  },
  {
    slug: 'customers-without-orders',
    title: 'Клиенты без заказов',
    about: 'Клиенты, у которых нет ни одного оплаченного заказа',
    View: CustomersWithoutOrders,
  },
  {
    slug: 'price-log',
    title: 'Журнал цен',
    about: 'Последние 100 изменений базовой цены сеансов, их записывает триггер',
    View: PriceLog,
  },
]

export function ReportsAdmin() {
  const { report } = useParams()
  const current = reports.find((r) => r.slug === report)
  if (!current) {
    return report ? <ErrorPage /> : <Navigate to="/admin/reports/revenue-by-hall" replace />
  }
  return (
    <>
      <nav className="mb-6 flex flex-wrap gap-2 text-sm">
        {reports.map((r) => (
          <NavLink
            key={r.slug}
            to={`/admin/reports/${r.slug}`}
            className={({ isActive }) =>
              `rounded-full border px-3 py-1 transition ${isActive ? 'border-neutral-500 bg-neutral-800 text-white' : 'border-neutral-800 text-neutral-400 hover:text-white'}`
            }
          >
            {r.title}
          </NavLink>
        ))}
      </nav>
      <h2 className="text-xl font-semibold">{current.title}</h2>
      <p className="mt-1 mb-6 text-sm text-neutral-400">{current.about}</p>
      <current.View />
    </>
  )
}

// ReportResult показывает отчёт, когда он загрузился, и под ним выполненный SQL
function ReportResult<T extends { sql: string }>({ query, children }: { query: UseQueryResult<T>; children: (data: T) => ReactNode }) {
  if (query.isError) {
    return <LoadError error={query.error} onRetry={() => void query.refetch()} />
  }
  if (!query.data) {
    return <p className="text-neutral-400">Загружаем отчёт…</p>
  }
  return (
    <div className={`transition-opacity ${query.isPlaceholderData ? 'opacity-60' : ''}`}>
      {children(query.data)}
      <details className="mt-6 rounded-xl border border-neutral-800">
        <summary className="cursor-pointer px-4 py-3 text-sm text-neutral-300 hover:text-white">SQL-запрос</summary>
        <pre className="overflow-x-auto border-t border-neutral-800 px-4 py-3 text-xs leading-relaxed text-neutral-300">
          <code>{query.data.sql}</code>
        </pre>
      </details>
    </div>
  )
}

function Empty({ children }: { children: ReactNode }) {
  return <p className="text-neutral-400">{children}</p>
}

const money = `${cell} tabular-nums`

function moneyBar(name: string, amount: string): BarRow {
  return { name, value: Number(amount), display: formatPrice(amount) }
}

function HallRevenue() {
  const query = useQuery({
    queryKey: ['reports', 'revenue-by-hall'],
    queryFn: ({ signal }) => unwrap(api.GET('/reports/revenue-by-hall', { signal })),
  })
  return (
    <ReportResult query={query}>
      {({ data }) =>
        data.length === 0 ? (
          <Empty>Билеты ещё не продавались</Empty>
        ) : (
          <>
            <RankedBars title="Выручка, ₽" rows={data.map((h) => moneyBar(h.name, h.revenue))} />
            <AdminTable head={['Зал', 'Билетов', 'Выручка', 'Средняя цена']}>
              {data.map((h) => (
                <tr key={h.id}>
                  <td className={`${cell} font-medium`}>{h.name}</td>
                  <td className={money}>{h.tickets}</td>
                  <td className={money}>{formatPrice(h.revenue)}</td>
                  <td className={money}>{formatPrice(h.avg_price)}</td>
                </tr>
              ))}
            </AdminTable>
          </>
        )
      }
    </ReportResult>
  )
}

function MoviesAboveAverage() {
  const query = useQuery({
    queryKey: ['reports', 'movies-above-average'],
    queryFn: ({ signal }) => unwrap(api.GET('/reports/movies-above-average', { signal })),
  })
  return (
    <ReportResult query={query}>
      {({ data }) =>
        data.length === 0 ? (
          <Empty>Таких фильмов нет: выручка у всех одинаковая или билеты ещё не продавались</Empty>
        ) : (
          <>
            <RankedBars title="Выручка, ₽" rows={data.map((m) => moneyBar(m.title, m.revenue))} />
            <AdminTable head={['Фильм', 'Билетов', 'Выручка']}>
              {data.map((m) => (
                <tr key={m.id}>
                  <td className={`${cell} font-medium`}>{m.title}</td>
                  <td className={money}>{m.tickets_sold}</td>
                  <td className={money}>{formatPrice(m.revenue)}</td>
                </tr>
              ))}
            </AdminTable>
          </>
        )
      }
    </ReportResult>
  )
}

function SeatTypes() {
  const query = useQuery({
    queryKey: ['reports', 'seat-types'],
    queryFn: ({ signal }) => unwrap(api.GET('/reports/seat-types', { signal })),
  })
  return (
    <ReportResult query={query}>
      {({ data }) =>
        data.length === 0 ? (
          <Empty>Билеты ещё не продавались</Empty>
        ) : (
          <>
            <RankedBars title="Выручка, ₽" rows={data.map((s) => moneyBar(seatTypeNames[s.seat_type], s.revenue))} />
            <AdminTable head={['Тип места', 'Продано', 'Выручка']}>
              {data.map((s) => (
                <tr key={s.seat_type}>
                  <td className={`${cell} font-medium`}>{seatTypeNames[s.seat_type]}</td>
                  <td className={money}>{s.sold}</td>
                  <td className={money}>{formatPrice(s.revenue)}</td>
                </tr>
              ))}
            </AdminTable>
          </>
        )
      }
    </ReportResult>
  )
}

function TopCustomers() {
  const query = useQuery({
    queryKey: ['reports', 'top-customers'],
    queryFn: ({ signal }) => unwrap(api.GET('/reports/top-customers', { signal })),
  })
  return (
    <ReportResult query={query}>
      {({ data }) =>
        data.length === 0 ? (
          <Empty>Оплаченных заказов ещё нет</Empty>
        ) : (
          <>
            <RankedBars title="Потрачено, ₽" rows={data.map((c) => moneyBar(c.full_name, c.spent))} />
            <AdminTable head={['Место', 'Клиент', 'Email', 'Потрачено']}>
              {data.map((c) => (
                <tr key={c.id}>
                  <td className={money}>{c.place}</td>
                  <td className={`${cell} font-medium`}>{c.full_name}</td>
                  <td className={cell}>{c.email}</td>
                  <td className={money}>{formatPrice(c.spent)}</td>
                </tr>
              ))}
            </AdminTable>
          </>
        )
      }
    </ReportResult>
  )
}

function Occupancy() {
  const [params, setParams] = useSearchParams()
  const [today] = useState(() => dayKey(new Date()))
  const date = params.get('date') ?? today
  const sessionId = Number(params.get('session')) || null
  const sessions = useQuery({
    queryKey: ['sessions', 'day', date],
    queryFn: ({ signal }) => unwrap(api.GET('/sessions', { params: { query: { date } }, signal })),
  })
  const query = useQuery({
    queryKey: ['reports', 'occupancy', sessionId],
    queryFn: sessionId ? ({ signal }) => unwrap(api.GET('/reports/occupancy/{id}', { params: { path: { id: sessionId } }, signal })) : skipToken,
  })
  const items = sessions.data?.items ?? []

  return (
    <>
      <div className="mb-6 flex flex-wrap items-end gap-4">
        <label className="block">
          <span className="mb-1.5 block text-sm text-neutral-300">День</span>
          <input
            type="date"
            value={date}
            required
            onChange={(e) => {
              if (e.target.value) {
                setParams({ date: e.target.value })
              }
            }}
            className={controlClass}
          />
        </label>
        <label className="block min-w-0 flex-1 sm:max-w-md">
          <span className="mb-1.5 block text-sm text-neutral-300">Сеанс</span>
          <select
            value={sessionId ?? ''}
            disabled={items.length === 0}
            onChange={(e) => { setParams({ date, session: e.target.value }) }}
            className={controlClass}
          >
            <option value="" disabled>
              {sessions.isPending ? 'Загружаем…' : items.length === 0 ? 'В этот день сеансов нет' : 'Выберите сеанс'}
            </option>
            {items.map((s) => (
              <option key={s.id} value={s.id}>
                {formatTime(s.starts_at)} · {s.movie.title} · {formatHall(s.hall)}
              </option>
            ))}
          </select>
        </label>
      </div>
      {sessions.isError && <LoadError error={sessions.error} onRetry={() => void sessions.refetch()} />}
      {sessionId && (
        <ReportResult query={query}>
          {({ data }) => (
            <Meter
              label="Продано мест"
              percent={Number(data.occupancy)}
              caption={
                `${data.title} · ${formatDateTime(data.starts_at)} · ${data.hall}. ` +
                `Свободно ${plural(data.free_seats, 'место', 'места', 'мест')}`
              }
            />
          )}
        </ReportResult>
      )}
    </>
  )
}

function CustomerTickets() {
  const [params, setParams] = useSearchParams()
  const email = params.get('email') ?? ''
  const query = useQuery({
    queryKey: ['reports', 'customer-tickets', email],
    queryFn: email ? ({ signal }) => unwrap(api.GET('/reports/customer-tickets', { params: { query: { email } }, signal })) : skipToken,
    placeholderData: keepPreviousData,
  })

  return (
    <>
      <div className="mb-6">
        <SearchBox
          type="email"
          value={email}
          placeholder="Email клиента"
          onSearch={(q) => { setParams(q ? { email: q } : {}) }}
        />
      </div>
      {email && (
        <ReportResult query={query}>
          {({ data }) =>
            data.length === 0 ? (
              <Empty>Действующих билетов нет или клиента с таким email не существует</Empty>
            ) : (
              <>
                <p className="mb-4 text-neutral-300">
                  {data[0]?.full_name}: {plural(data.length, 'билет', 'билета', 'билетов')} на {formatPrice(sumPrices(data.map((t) => t.price)))}
                </p>
                <AdminTable head={['Заказ', 'Билет', 'Сеанс', 'Место', 'Цена']}>
                  {data.map((t) => (
                    <tr key={t.ticket_id}>
                      <td className={money}>№{t.order_id}</td>
                      <td className={money}>№{t.ticket_id}</td>
                      <td className={money}>№{t.session_id}</td>
                      <td className={money}>№{t.seat_id}</td>
                      <td className={money}>{formatPrice(t.price)}</td>
                    </tr>
                  ))}
                </AdminTable>
              </>
            )
          }
        </ReportResult>
      )}
    </>
  )
}

function CustomersWithoutOrders() {
  const query = useQuery({
    queryKey: ['reports', 'customers-without-orders'],
    queryFn: ({ signal }) => unwrap(api.GET('/reports/customers-without-orders', { signal })),
  })
  return (
    <ReportResult query={query}>
      {({ data }) =>
        data.length === 0 ? (
          <Empty>У всех клиентов есть оплаченные заказы</Empty>
        ) : (
          <>
            <p className="mb-4 text-neutral-300">{plural(data.length, 'клиент', 'клиента', 'клиентов')}</p>
            <AdminTable head={['Клиент', 'Email']}>
              {data.map((c) => (
                <tr key={c.id}>
                  <td className={`${cell} font-medium`}>{c.full_name}</td>
                  <td className={cell}>{c.email}</td>
                </tr>
              ))}
            </AdminTable>
          </>
        )
      }
    </ReportResult>
  )
}

function PriceLog() {
  const query = useQuery({
    queryKey: ['reports', 'price-log'],
    queryFn: ({ signal }) => unwrap(api.GET('/reports/price-log', { signal })),
  })
  return (
    <ReportResult query={query}>
      {({ data }) =>
        data.length === 0 ? (
          <Empty>Цены сеансов ещё не меняли</Empty>
        ) : (
          <AdminTable head={['Фильм', 'Сеанс', 'Было', 'Стало', 'Изменено']}>
            {data.map((p) => (
              <tr key={p.id}>
                <td className={`${cell} font-medium`}>{p.title}</td>
                <td className={cell}>{formatDateTime(p.starts_at)}</td>
                <td className={money}>{formatPrice(p.old_price)}</td>
                <td className={money}>{formatPrice(p.new_price)}</td>
                <td className={`${cell} text-neutral-400`}>{formatDateTime(p.changed_at)}</td>
              </tr>
            ))}
          </AdminTable>
        )
      }
    </ReportResult>
  )
}
