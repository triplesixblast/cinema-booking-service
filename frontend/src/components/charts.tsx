import { Bar, BarChart, CartesianGrid, ResponsiveContainer, Tooltip, XAxis, YAxis } from 'recharts'

// цвета под тёмную карточку: столбцы проверены на контраст с её фоном
const color = {
  bar: '#3987e5',
  barHover: '#5598e7',
  track: '#184f95',
  grid: '#262626',
  axis: '#737373',
  name: '#d4d4d4',
}

const rowHeight = 36
const axisHeight = 30
const maxName = 20
const fullNumber = new Intl.NumberFormat('ru-RU', { maximumFractionDigits: 0 })
const compactNumber = new Intl.NumberFormat('ru-RU', { notation: 'compact', maximumFractionDigits: 1 })
const percentNumber = new Intl.NumberFormat('ru-RU', { maximumFractionDigits: 1 })

export type BarRow = { name: string; value: number; display: string }

// RankedBars — горизонтальные столбцы одного цвета; точные числа остаются в таблице под графиком
export function RankedBars({ title, rows }: { title: string; rows: BarRow[] }) {
  // один столбец ничего не сравнивает, хватит таблицы
  if (rows.length < 2) {
    return null
  }
  const max = Math.max(...rows.map((r) => r.value))
  const ticks = max >= 10_000 ? compactNumber : fullNumber
  return (
    <figure className="mb-6 rounded-xl border border-neutral-800 bg-neutral-900/60 p-4">
      <figcaption className="mb-3 text-sm text-neutral-400">{title}</figcaption>
      <ResponsiveContainer width="100%" height={rows.length * rowHeight + axisHeight}>
        <BarChart data={rows} layout="vertical" margin={{ top: 0, right: 16, bottom: 0, left: 0 }}>
          <CartesianGrid horizontal={false} stroke={color.grid} />
          <XAxis
            type="number"
            tickFormatter={(v: number) => ticks.format(v)}
            tickCount={4}
            interval="preserveStartEnd"
            minTickGap={16}
            stroke={color.grid}
            tick={{ fill: color.axis, fontSize: '0.75rem' }}
            tickLine={false}
          />
          <YAxis
            type="category"
            dataKey="name"
            width="auto"
            tickFormatter={(name: string) => (name.length > maxName ? `${name.slice(0, maxName - 1)}…` : name)}
            tick={{ fill: color.name, fontSize: '0.8125rem' }}
            tickLine={false}
            axisLine={false}
          />
          <Tooltip
            cursor={{ fill: 'rgba(255,255,255,0.04)' }}
            content={({ active, payload }) => {
              const row = payload[0]?.payload as BarRow | undefined
              if (!active || !row) {
                return null
              }
              return (
                <div className="rounded-lg border border-neutral-700 bg-neutral-900 px-3 py-2 text-sm shadow-lg">
                  <p className="font-semibold text-white">{row.display}</p>
                  <p className="text-neutral-400">{row.name}</p>
                </div>
              )
            }}
          />
          <Bar dataKey="value" fill={color.bar} activeBar={{ fill: color.barHover }} barSize={20} radius={[0, 4, 4, 0]} isAnimationActive={false} />
        </BarChart>
      </ResponsiveContainer>
    </figure>
  )
}

// Meter — одна доля от целого: крупное число и полоска
export function Meter({ label, percent, caption }: { label: string; percent: number; caption: string }) {
  return (
    <figure className="rounded-xl border border-neutral-800 bg-neutral-900/60 p-5">
      <p className="text-sm text-neutral-400">{label}</p>
      <p className="mt-1 text-5xl font-semibold">{percentNumber.format(percent)} %</p>
      <div
        role="meter"
        aria-label={label}
        aria-valuemin={0}
        aria-valuemax={100}
        aria-valuenow={percent}
        className="mt-4 h-2 overflow-hidden rounded-full"
        style={{ backgroundColor: `${color.track}80` }}
      >
        <div className="h-full rounded-full" style={{ width: `${String(Math.min(percent, 100))}%`, backgroundColor: color.bar }} />
      </div>
      <figcaption className="mt-3 text-sm text-neutral-400">{caption}</figcaption>
    </figure>
  )
}
