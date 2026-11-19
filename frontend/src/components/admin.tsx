import { useState, type ReactNode } from 'react'

import { formText } from '../lib/formData'
import { Button, controlClass } from './form'

export function SearchBox({
  value,
  placeholder,
  type = 'search',
  onSearch,
}: {
  value: string
  placeholder: string
  type?: 'search' | 'email'
  onSearch: (q: string) => void
}) {
  return (
    <form
      role="search"
      onSubmit={(event) => {
        event.preventDefault()
        onSearch(formText(new FormData(event.currentTarget), 'q').trim())
      }}
      className="flex max-w-md gap-2"
    >
      <input key={value} name="q" type={type} defaultValue={value} placeholder={placeholder} maxLength={100} className={controlClass} />
      <Button kind="secondary" type="submit">
        Найти
      </Button>
    </form>
  )
}

export function Pager({ total, offset, limit, onPage }: { total: number; offset: number; limit: number; onPage: (offset: number) => void }) {
  if (total <= limit && offset === 0) {
    return null
  }
  return (
    <div className="mt-4 flex items-center gap-3 text-sm text-neutral-400">
      <span className="tabular-nums">
        {Math.min(offset + 1, total)}–{Math.min(offset + limit, total)} из {total}
      </span>
      <Button kind="secondary" disabled={offset === 0} onClick={() => { onPage(Math.max(0, offset - limit)) }}>
        Назад
      </Button>
      <Button kind="secondary" disabled={offset + limit >= total} onClick={() => { onPage(offset + limit) }}>
        Дальше
      </Button>
    </div>
  )
}

export const cell = 'px-3 py-2.5'

export function AdminTable({ head, children }: { head: string[]; children: ReactNode }) {
  return (
    <div className="-mx-4 overflow-x-auto px-4">
      <table className="w-full min-w-160 text-left text-sm">
        <thead className="border-b border-neutral-800 text-neutral-400">
          <tr>
            {head.map((h, i) => (
              <th key={i} className={`${cell} font-medium`}>
                {h}
              </th>
            ))}
          </tr>
        </thead>
        <tbody className="divide-y divide-neutral-900">{children}</tbody>
      </table>
    </div>
  )
}

export function Panel({ title, onClose, children }: { title: string; onClose: () => void; children: ReactNode }) {
  return (
    <div className="mb-6 rounded-xl border border-neutral-800 bg-neutral-900/60 p-5">
      <div className="mb-4 flex items-center justify-between gap-4">
        <h2 className="text-lg font-semibold">{title}</h2>
        <button type="button" onClick={onClose} aria-label="Закрыть" className="text-neutral-400 transition hover:text-white">
          ✕
        </button>
      </div>
      {children}
    </div>
  )
}

// RowActions — «Изменить» и удаление с подтверждением прямо в строке; без обработчика кнопки нет
export function RowActions({ onEdit, onDelete, deleting }: { onEdit?: () => void; onDelete?: () => void; deleting: boolean }) {
  const [asking, setAsking] = useState(false)
  const link = 'transition disabled:opacity-60'
  return (
    <span className="flex justify-end gap-4 whitespace-nowrap">
      {asking ? (
        <>
          <span className="text-neutral-400">Удалить?</span>
          <button
            type="button"
            disabled={deleting}
            onClick={() => {
              setAsking(false)
              onDelete?.()
            }}
            className={`${link} text-red-400 hover:text-red-300`}
          >
            Да
          </button>
          <button type="button" onClick={() => { setAsking(false) }} className={`${link} text-neutral-300 hover:text-white`}>
            Нет
          </button>
        </>
      ) : (
        <>
          {onEdit && (
            <button type="button" onClick={onEdit} className={`${link} text-neutral-300 hover:text-white`}>
              Изменить
            </button>
          )}
          {onDelete && (
            <button type="button" disabled={deleting} onClick={() => { setAsking(true) }} className={`${link} text-red-400 hover:text-red-300`}>
              Удалить
            </button>
          )}
        </>
      )}
    </span>
  )
}

export function FormButtons({ pending, onCancel }: { pending: boolean; onCancel: () => void }) {
  return (
    <div className="flex gap-3">
      <Button type="submit" disabled={pending}>
        {pending ? 'Сохраняем…' : 'Сохранить'}
      </Button>
      <Button kind="secondary" onClick={onCancel}>
        Отмена
      </Button>
    </div>
  )
}
