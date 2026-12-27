/*
Copyright (C) 2023-2026 QuantumNous

This program is free software: you can redistribute it and/or modify
it under the terms of the GNU Affero General Public License as
published by the Free Software Foundation, either version 3 of the
License, or (at your option) any later version.

This program is distributed in the hope that it will be useful,
but WITHOUT ANY WARRANTY; without even the implied warranty of
MERCHANTABILITY or FITNESS FOR A PARTICULAR PURPOSE. See the
GNU Affero General Public License for more details.

You should have received a copy of the GNU Affero General Public License
along with this program. If not, see <https://www.gnu.org/licenses/>.

For commercial licensing, please contact support@quantumnous.com
*/
import { useSyncExternalStore } from 'react'

import type { Scope } from '../api'

// Only a random reference and a server task identifier may outlive this page.
// No API key, prompt, original file, or signed media URL is ever persisted.
type Receipt = { key: string; id?: string }
function name(s: Scope) {
  return `gmv.wan.${s.user}.${s.token}`
}
function read(s: Scope) {
  try {
    return localStorage.getItem(name(s))
  } catch {
    return null
  }
}
function subscribe(fn: () => void) {
  window.addEventListener('storage', fn)
  window.addEventListener('gmv-wan-receipt', fn)
  return () => {
    window.removeEventListener('storage', fn)
    window.removeEventListener('gmv-wan-receipt', fn)
  }
}
export function useReceipt(s: Scope): Receipt | null {
  const data = useSyncExternalStore(
    subscribe,
    () => read(s),
    () => null
  )
  if (!data) return null
  try {
    return JSON.parse(data) as Receipt
  } catch {
    return null
  }
}
export function updateReceipt(s: Scope, key: string, id?: string) {
  const current = read(s)
  if (!current || JSON.parse(current).key !== key) return
  if (id) localStorage.setItem(name(s), JSON.stringify({ key, id }))
  else localStorage.removeItem(name(s))
  window.dispatchEvent(new Event('gmv-wan-receipt'))
}
export async function reserve(s: Scope) {
  const claim = () => {
    if (read(s)) return null
    const key = crypto.randomUUID()
    localStorage.setItem(name(s), JSON.stringify({ key }))
    window.dispatchEvent(new Event('gmv-wan-receipt'))
    return key
  }
  if (navigator.locks) return navigator.locks.request(name(s), claim)
  return claim()
}
