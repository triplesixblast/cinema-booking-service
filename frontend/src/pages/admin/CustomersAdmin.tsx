import { keepPreviousData, useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { useState, type SubmitEvent } from 'react'
import { useOutletContext } from 'react-router'

import { api } from '../../api/client'
import { unwrap } from '../../api/errors'
import type { components } from '../../api/schema'
import { AdminTable, cell, FormButtons, Pager, Panel, RowActions, SearchBox } from '../../components/admin'
import { Field, FormError, SelectField } from '../../components/form'
import { LoadError } from '../../components/LoadError'
import { formatDateTime } from '../../lib/format'
import { formText } from '../../lib/formData'
import { useListParams } from '../../lib/useListParams'

type Customer = components['schemas']['Customer']
type CustomerUpdate = components['schemas']['CustomerUpdate']
type Role = components['schemas']['Role']

const pageSize = 20
const roleNames: Record<Role, string> = { customer: 'Клиент', admin: 'Администратор', root: 'Главный администратор' }

// те же правила, что на сервере: обычный администратор правит клиентов и себя, главный — всех
function canEdit(me: Customer, c: Customer) {
  return me.role === 'root' || c.role === 'customer' || c.id === me.id
}

export function CustomersAdmin() {
  const me = useOutletContext<Customer>()
  const list = useListParams()
  const queryClient = useQueryClient()
  const [editing, setEditing] = useState<Customer | null>(null)
  const customers = useQuery({
    queryKey: ['customers', list.q, list.offset],
    queryFn: ({ signal }) =>
      unwrap(api.GET('/customers', { params: { query: { q: list.q || undefined, limit: pageSize, offset: list.offset } }, signal })),
    placeholderData: keepPreviousData,
  })
  const remove = useMutation({
    mutationFn: (id: number) => unwrap(api.DELETE('/customers/{id}', { params: { path: { id } } })),
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: ['customers'] })
    },
  })

  return (
    <>
      {/* клиенты регистрируются сами, поэтому кнопки «Добавить» нет */}
      <div className="mb-6">
        <SearchBox value={list.q} placeholder="Имя или email" onSearch={list.search} />
      </div>
      {editing && <CustomerForm key={editing.id} customer={editing} me={me} onClose={() => { setEditing(null) }} />}
      {remove.error && (
        <div className="mb-4">
          <FormError error={remove.error} />
        </div>
      )}
      {!customers.data ? (
        customers.isError ? (
          <LoadError error={customers.error} onRetry={() => void customers.refetch()} />
        ) : (
          <p className="text-neutral-400">Загружаем клиентов…</p>
        )
      ) : (
        <>
          <AdminTable head={['Имя', 'Email', 'Телефон', 'Роль', 'Регистрация', '']}>
            {customers.data.items.map((c) => (
              <tr key={c.id}>
                <td className={`${cell} font-medium`}>{c.full_name}</td>
                <td className={cell}>{c.email}</td>
                <td className={`${cell} tabular-nums`}>{c.phone ?? '—'}</td>
                <td className={c.role === 'customer' ? cell : `${cell} text-amber-400`}>{roleNames[c.role]}</td>
                <td className={`${cell} text-neutral-400`}>{formatDateTime(c.created_at)}</td>
                <td className={cell}>
                  <RowActions
                    deleting={remove.isPending}
                    onEdit={canEdit(me, c) ? () => { setEditing(c) } : undefined}
                    onDelete={canEdit(me, c) && c.id !== me.id ? () => { remove.mutate(c.id) } : undefined}
                  />
                </td>
              </tr>
            ))}
          </AdminTable>
          {customers.data.items.length === 0 && <p className="mt-4 text-neutral-400">Ничего не нашлось</p>}
          <Pager total={customers.data.total} offset={list.offset} limit={pageSize} onPage={list.page} />
        </>
      )}
    </>
  )
}

function CustomerForm({ customer, me, onClose }: { customer: Customer; me: Customer; onClose: () => void }) {
  // роль меняет только главный, а его собственная роль не меняется
  const roleEditable = me.role === 'root' && customer.role !== 'root'
  const queryClient = useQueryClient()
  const save = useMutation({
    mutationFn: (body: CustomerUpdate) => unwrap(api.PUT('/customers/{id}', { params: { path: { id: customer.id } }, body })),
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: ['customers'] })
      onClose()
    },
  })

  function onSubmit(event: SubmitEvent<HTMLFormElement>) {
    event.preventDefault()
    const form = new FormData(event.currentTarget)
    const phone = formText(form, 'phone').trim()
    save.mutate({
      full_name: formText(form, 'full_name'),
      email: formText(form, 'email'),
      role: roleEditable ? (formText(form, 'role') as Role) : customer.role,
      ...(phone && { phone }),
    })
  }

  const fields = save.error?.fields ?? {}
  return (
    <Panel title={customer.full_name} onClose={onClose}>
      <form onSubmit={onSubmit} className="space-y-4">
        <div className="grid gap-4 sm:grid-cols-2">
          <Field label="Имя и фамилия" name="full_name" required maxLength={150} defaultValue={customer.full_name} error={fields.full_name} />
          <Field label="Email" name="email" type="email" required maxLength={150} defaultValue={customer.email} error={fields.email} />
          <Field
            label="Телефон"
            name="phone"
            type="tel"
            placeholder="+79001234567"
            defaultValue={customer.phone}
            hint="Пустое поле удалит телефон"
            error={fields.phone}
          />
          {roleEditable && (
            <SelectField label="Роль" name="role" defaultValue={customer.role} error={fields.role}>
              <option value="customer">{roleNames.customer}</option>
              <option value="admin">{roleNames.admin}</option>
            </SelectField>
          )}
        </div>
        <FormError error={save.error} />
        <FormButtons pending={save.isPending} onCancel={onClose} />
      </form>
    </Panel>
  )
}
