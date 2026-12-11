import { handleUnauthorized } from './useAuth'
import { useProducts } from './useProducts'
import { errorText } from './http'

export function useSettingsProducts() {
  const { load } = useProducts()

  // send returns an error message, or null on success (after reloading the
  // shared product list).
  async function send(url: string, method: string, body?: unknown): Promise<string | null> {
    try {
      const res = await fetch(url, {
        method,
        ...(body === undefined ? {} : {
          headers: { 'Content-Type': 'application/json' },
          body: JSON.stringify(body),
        }),
      })
      if (res.status === 401) { handleUnauthorized(); return 'Session expired' }
      if (!res.ok) return await errorText(res)
      await load()
      return null
    } catch {
      return 'Network error'
    }
  }

  const base = (id: string) => `/api/settings/products/${encodeURIComponent(id)}`

  return {
    add: (p: { id: string; label: string; unit_label: string }) =>
      send('/api/settings/products', 'POST', p),
    update: (id: string, label: string, unit_label: string) =>
      send(base(id), 'PUT', { label, unit_label }),
    remove: (id: string) => send(base(id), 'DELETE'),
    move: (id: string, direction: 'up' | 'down') =>
      send(`${base(id)}/move`, 'POST', { direction }),
  }
}
