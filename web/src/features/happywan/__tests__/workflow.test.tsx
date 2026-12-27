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
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { render, screen, waitFor } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import i18next from 'i18next'
import { beforeEach, afterEach, expect, it, vi } from 'vitest'

import en from '@/i18n/locales/en.json'
import { api } from '@/lib/api'
import { useAuthStore } from '@/stores/auth-store'
import {
  DEFAULT_CURRENCY_CONFIG,
  useSystemConfigStore,
} from '@/stores/system-config-store'

import type { Task } from '../api'
import { HappyWanStudio } from '../index'
import { reserve, updateReceipt } from '../lib/receipt'

const defaultAdapter = api.defaults.adapter
let client: QueryClient
let tasks: Task[]
let posts: {
  body: { metadata: { media: { type: string }[] } }
  token: string
  requestKey: string
  skip?: boolean
}[]
let dropped: boolean
let denied: boolean
let downloaded: string[]
const video = () => new File(['mp4'], 'clip.mp4', { type: 'video/mp4' })
beforeEach(async () => {
  await i18next.init({
    lng: 'en',
    fallbackLng: 'en',
    resources: { en: { translation: en.translation } },
    interpolation: { escapeValue: false },
  })
  client = new QueryClient({
    defaultOptions: { queries: { retry: false, gcTime: 0 } },
  })
  tasks = []
  posts = []
  dropped = false
  denied = false
  downloaded = []
  const auth = useAuthStore.getState().auth
  useAuthStore.setState({
    auth: {
      ...auth,
      user: { id: 42, role: 1, username: 'student', group: 'default' },
      accessToken: 'test-session',
      accessExpiresAt: Math.floor(Date.now() / 1000) + 3600,
    },
  })
  useSystemConfigStore.getState().setConfig({
    currency: {
      ...DEFAULT_CURRENCY_CONFIG,
      quotaDisplayType: 'CNY',
      usdExchangeRate: 7.3,
    },
  })
  class TestURL extends URL {
    static createObjectURL() {
      return 'blob:test'
    }
    static revokeObjectURL() {}
  }
  vi.stubGlobal('URL', TestURL)
  vi.spyOn(HTMLAnchorElement.prototype, 'click').mockImplementation(function (
    this: HTMLAnchorElement
  ) {
    downloaded.push(this.download)
  })
  api.defaults.adapter = async (config) => {
    const endpoint = config.url
    let data: unknown
    if (endpoint === '/api/wan/keys') {
      data = { data: [{ id: 17, name: 'student' }] }
    } else if (endpoint === '/api/wan/files') {
      if (denied) throw new Error('Invalid file')
      const file = config.data.get('file') as File
      data = {
        id: 'asset',
        url: `https://example.org/signed/${file.name}`,
        type: file.type.split('/')[0],
        expires_at: Date.now() / 1000 + 3600,
        duration: 3,
      }
    } else if (endpoint === '/api/wan/videos') {
      const requestKey = String(config.headers.get('Idempotency-Key'))
      posts.push({
        body: JSON.parse(config.data),
        token: String(config.headers.get('X-Wan-Token-Id')),
        requestKey,
        skip: config.skipAuthRefresh,
      })
      tasks = [
        {
          id: 'task_student',
          status: 'in_progress',
          idempotency_key: requestKey,
          created_at: Math.floor(Date.now() / 1000) - 620,
        },
      ]
      if (dropped) throw new Error('Network error')
      data = tasks[0]
    } else if (endpoint === '/api/wan/tasks') {
      data = { data: tasks, has_more: false }
    } else if (endpoint === '/api/wan/videos/task_student/content') {
      data = new Blob(['video'], { type: 'video/mp4' })
    } else if (endpoint === '/api/wan/videos/task_student') {
      data = { id: 'task_student', status: 'completed' }
    } else throw new Error('Unexpected URL')
    return { status: 200, statusText: 'OK', headers: {}, config, data }
  }
})
afterEach(() => {
  client.clear()
  api.defaults.adapter = defaultAdapter
  useAuthStore.getState().auth.reset()
  useSystemConfigStore
    .getState()
    .setConfig({ currency: { ...DEFAULT_CURRENCY_CONFIG } })
  localStorage.clear()
  sessionStorage.clear()
  vi.unstubAllGlobals()
  vi.restoreAllMocks()
})
function open() {
  return render(
    <QueryClientProvider client={client}>
      <HappyWanStudio />
    </QueryClientProvider>
  )
}
it('requires both local files for replacement and charges only once after confirmation', async () => {
  const user = userEvent.setup()
  open()
  await user.upload(await screen.findByLabelText('Reference video'), video())
  await user.click(screen.getByRole('button', { name: 'Use example' }))
  expect(screen.getByRole('button', { name: 'Generate video' })).toBeDisabled()
  await user.upload(
    screen.getByLabelText('Product image'),
    new File(['png'], 'bag.png', { type: 'image/png' })
  )
  await screen.findByText('¥1.74')
  await user.click(screen.getByRole('button', { name: 'Generate video' }))
  expect(posts).toHaveLength(0)
  await user.dblClick(
    await screen.findByRole('button', { name: 'Confirm and generate' })
  )
  await screen.findByText(/Over 10 minutes/)
  expect(posts).toHaveLength(1)
  expect(posts[0]).toMatchObject({
    token: '17',
    skip: true,
    body: {
      metadata: {
        duration: 3,
        ratio: '9:16',
        resolution: '480P',
        media: [{ type: 'reference_image' }, { type: 'reference_video' }],
      },
    },
  })
  expect(posts[0].requestKey).toMatch(/^[a-f0-9-]{36}$/)
  expect(JSON.stringify(localStorage)).not.toMatch(
    /test-session|signed|bag.png|clip.mp4/
  )
})
it('recovers a recreation after a lost response and reload without another generation', async () => {
  dropped = true
  const user = userEvent.setup()
  const first = open()
  await user.click(
    await screen.findByRole('button', { name: 'Video recreation' })
  )
  expect(screen.queryByLabelText('Product image')).toBeNull()
  await user.upload(screen.getByLabelText('Reference video'), video())
  await user.type(screen.getByLabelText('Video prompt'), 'desk')
  await user.selectOptions(screen.getByLabelText('Resolution'), '720P')
  await screen.findByText('¥3.48')
  await user.click(screen.getByRole('button', { name: 'Generate video' }))
  await user.click(
    await screen.findByRole('button', { name: 'Confirm and generate' })
  )
  await screen.findByText(/Over 10 minutes/)
  expect(posts[0].body.metadata.media).toHaveLength(1)
  first.unmount()
  tasks[0] = { ...tasks[0], status: 'completed', downloadable: true }
  open()
  await user.click(
    await screen.findByRole('button', { name: 'Download video' })
  )
  await waitFor(() => expect(downloaded).toEqual(['HappyWan-task_student.mp4']))
  expect(posts).toHaveLength(1)
})
it('keeps generation disabled when upload fails and still looks up an old task by id', async () => {
  denied = true
  const user = userEvent.setup()
  open()
  await user.upload(await screen.findByLabelText('Reference video'), video())
  await screen.findByRole('alert')
  expect(screen.getByRole('button', { name: 'Generate video' })).toBeDisabled()
  await user.type(screen.getByLabelText('Task ID'), 'task_student')
  await user.click(screen.getByRole('button', { name: 'Check task' }))
  expect(
    await screen.findByRole('button', { name: 'Download video' })
  ).toBeEnabled()
  expect(posts).toHaveLength(0)
})
it('rejects a concurrent reservation and ignores late receipts for a prior job', async () => {
  const s = { user: 1, token: 11 }
  const key = await reserve(s)
  if (!key) {
    throw new Error('Missing local submission key')
  }
  expect(await reserve(s)).toBeNull()
  updateReceipt(s, key)
  const next = await reserve(s)
  expect(next).not.toBe(key)
  updateReceipt(s, key)
  expect(await reserve(s)).toBeNull()
  expect(await reserve({ ...s, token: 12 })).toBeTruthy()
})
