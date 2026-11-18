export function formatDuration(minutes: number): string {
  const h = Math.floor(minutes / 60)
  const m = minutes % 60
  if (h === 0) {
    return `${String(m)} мин`
  }
  return m === 0 ? `${String(h)} ч` : `${String(h)} ч ${String(m)} мин`
}
