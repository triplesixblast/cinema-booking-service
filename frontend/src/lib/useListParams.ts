import { useSearchParams } from 'react-router'

// useListParams — поиск и страница списка в адресе: их можно обновить и переслать ссылкой
export function useListParams() {
  const [params, setParams] = useSearchParams()
  const q = params.get('q') ?? ''
  const offset = Math.max(0, Number(params.get('offset')) || 0)

  function go(nextQ: string, nextOffset: number) {
    const next = new URLSearchParams()
    if (nextQ) {
      next.set('q', nextQ)
    }
    if (nextOffset > 0) {
      next.set('offset', String(nextOffset))
    }
    setParams(next)
  }

  return {
    q,
    offset,
    search: (nextQ: string) => {
      go(nextQ, 0)
    },
    page: (nextOffset: number) => {
      go(q, nextOffset)
    },
  }
}
