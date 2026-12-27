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
import { isAxiosError } from 'axios'
import { t } from 'i18next'

import { api, getFreshAuthHeaders } from '@/lib/api'
import {
  getServerErrorMessage,
  translateServerText,
} from '@/lib/server-error-message'

export type Scope = { user: number; token: number }
export type Media = {
  id: string
  url: string
  type: 'video' | 'image'
  expires_at: number
  duration?: number
}
export type Task = {
  id: string
  status: string
  progress?: number | string
  created_at?: number
  completed_at?: number
  quota?: number
  action?: string
  downloadable?: boolean
  idempotency_key?: string
}
type Envelope<T> = { data: T; success?: boolean; message?: string }
export type History = Envelope<Task[]> & { has_more: boolean; page: number }

const base = '/api/wan'
function config(scope: Scope) {
  return {
    headers: {
      'New-Api-User': String(scope.user),
      'X-Wan-Token-Id': String(scope.token),
    },
    disableDuplicate: true,
    timeout: 30000,
  }
}
function check<T>(result: T): T {
  const detail = result as {
    success?: boolean
    message?: string
    error?: { message?: string }
  }
  if (detail?.success === false || detail?.error) {
    throw new Error(
      detail?.error?.message || detail?.message || t('Request failed')
    )
  }
  return result
}
export function problem(error: unknown) {
  return translateServerText(
    t,
    getServerErrorMessage(error, t('Request failed'))
  )
}
export async function keys(user: number) {
  const { data } = await api.get<
    Envelope<{ id: number; name: string; read_only?: boolean }[]>
  >(`${base}/keys`, {
    headers: { 'New-Api-User': String(user) },
    disableDuplicate: true,
  })
  return check(data).data ?? []
}
export async function upload(
  scope: Scope,
  file: File,
  kind: Media['type'],
  signal: AbortSignal,
  progress: (n: number) => void
) {
  await getFreshAuthHeaders()
  const form = new FormData()
  form.append('file', file)
  const response = await api.post<Media>(`${base}/files`, form, {
    ...config(scope),
    skipAuthRefresh: true,
    timeout: 240000,
    signal,
    onUploadProgress: (ev) =>
      progress(Math.min(99, Math.round((ev.progress || 0) * 100))),
  })
  const item = check(response.data)
  if (!item.url || item.type !== kind) {
    throw new Error(t('The uploaded file could not be verified.'))
  }
  if (
    kind === 'video' &&
    !(Number(item.duration) >= 2 && Number(item.duration) <= 45)
  ) {
    throw new Error(t('Use a video between 2 and 45 seconds.'))
  }
  return item
}
export async function submit(scope: Scope, key: string, body: unknown) {
  const settings = config(scope)
  const r = await api.post<Task>(`${base}/videos`, body, {
    ...settings,
    headers: { ...settings.headers, 'Idempotency-Key': key },
    singleUseAuthorization: true,
    skipAuthRefresh: true,
    timeout: 180000,
  })
  return check(r.data)
}
export function definitelyRejected(e: unknown) {
  return (
    isAxiosError(e) &&
    [400, 401, 403, 413, 422].includes(e.response?.status ?? 0)
  )
}
export async function history(scope: Scope, page: number, key?: string) {
  const { data } = await api.get<History>(`${base}/tasks`, {
    ...config(scope),
    params: { page, page_size: 20, idempotency_key: key },
  })
  const response = check(data)
  return { ...response, data: response.data || [] }
}
export async function lookup(scope: Scope, id: string) {
  const { data } = await api.get<Task>(
    `${base}/videos/${encodeURIComponent(id)}`,
    config(scope)
  )
  const item = check(data)
  if (!item.id || !item.status) throw new Error(t('Task unavailable'))
  return item
}
export async function download(scope: Scope, id: string) {
  const { data } = await api.get<Blob>(
    `${base}/videos/${encodeURIComponent(id)}/content`,
    { ...config(scope), responseType: 'blob', timeout: 180000 }
  )
  if (!data.size || !/^video\/|^application\/octet-stream/i.test(data.type)) {
    throw new Error(t('Download unavailable. Refresh the original task.'))
  }
  const url = URL.createObjectURL(data)
  const a = document.createElement('a')
  a.href = url
  a.download = `HappyWan-${id}.mp4`
  a.click()
  window.setTimeout(() => URL.revokeObjectURL(url), 60000)
}
