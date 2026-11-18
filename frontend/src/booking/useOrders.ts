import { useInfiniteQuery, useMutation, useQueryClient, type InfiniteData } from '@tanstack/react-query'

import { api } from '../api/client'
import { unwrap } from '../api/errors'
import type { components } from '../api/schema'
import { useSession } from '../auth/useSession'

type Order = components['schemas']['Order']
type OrderPage = components['schemas']['OrderPage']

const pageSize = 10

function useOrdersKey() {
  const session = useSession()
  return ['orders', session.status === 'signed-in' ? session.customer.id : null] as const
}

// useMyOrders — заказы клиента страницами, новые первыми
export function useMyOrders() {
  const key = useOrdersKey()
  return useInfiniteQuery({
    queryKey: key,
    queryFn: ({ pageParam, signal }) =>
      unwrap(api.GET('/orders/my', { params: { query: { limit: pageSize, offset: pageParam } }, signal })),
    initialPageParam: 0,
    getNextPageParam: (last) => (last.offset + last.items.length < last.total ? last.offset + last.items.length : undefined),
    enabled: key[1] !== null,
  })
}

// useRefund возвращает заказ целиком: правила возврата проверяет процедура refund_order
export function useRefund() {
  const key = useOrdersKey()
  const queryClient = useQueryClient()
  return useMutation({
    mutationFn: (orderId: number) => unwrap(api.POST('/orders/{id}/refund', { params: { path: { id: orderId } } })),
    onSuccess: (order) => {
      queryClient.setQueryData<InfiniteData<OrderPage>>(key, (data) => data && replaceOrder(data, order))
      // места снова свободны, а в топе недели билетов меньше
      void queryClient.invalidateQueries({ queryKey: ['sessions'] })
      void queryClient.invalidateQueries({ queryKey: ['top-movies'] })
    },
    onError: (err) => {
      // флаг refundable устарел: например, до сеанса уже меньше часа
      if (err.code === 'refund_too_late' || err.code === 'order_not_refundable') {
        void queryClient.invalidateQueries({ queryKey: key })
      }
    },
  })
}

function replaceOrder(data: InfiniteData<OrderPage>, order: Order): InfiniteData<OrderPage> {
  return {
    ...data,
    pages: data.pages.map((page) => ({ ...page, items: page.items.map((o) => (o.id === order.id ? order : o)) })),
  }
}
