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
import { readFileSync } from 'node:fs'

import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import {
  createMemoryHistory,
  createRootRoute,
  createRoute,
  createRouter,
  Outlet,
  RouterProvider,
} from '@tanstack/react-router'
import { render, screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import i18next from 'i18next'
import { assert, beforeEach, describe, expect, it, vi } from 'vitest'

import type { PricingModel } from '@/features/pricing/types'
import en from '@/i18n/locales/en.json'
import zh from '@/i18n/locales/zh.json'
import { api } from '@/lib/api'
import { STATUS_QUERY_KEY } from '@/lib/status-query'
import {
  DEFAULT_CURRENCY_CONFIG,
  useSystemConfigStore,
} from '@/stores/system-config-store'

import { CodeExamples } from '../components/code-examples'
import { API_BASE_URL, DOC_PAGES, isDocTopic } from '../content'
import { GUIDE_MARKDOWN } from '../guide-content'
import { GmvupupDocs } from '../index'

async function renderDocs(
  topic = 'quick-start',
  cachedCatalog = true,
  models: PricingModel[] = []
) {
  const client = new QueryClient({
    defaultOptions: { queries: { retry: false } },
  })
  client.setQueryData(STATUS_QUERY_KEY, {})
  if (cachedCatalog) {
    client.setQueryData(['pricing'], {
      success: true,
      data: models,
      vendors: [],
      group_ratio: { default: 1 },
      usable_group: {},
      supported_endpoint: {},
      auto_groups: [],
    })
  }
  const root = createRootRoute({ component: Outlet })
  const route = createRoute({
    getParentRoute: () => root,
    path: '/docs/$topic',
    component: () => {
      const params = route.useParams()
      return (
        <GmvupupDocs
          topic={isDocTopic(params.topic) ? params.topic : 'quick-start'}
        />
      )
    },
  })
  const router = createRouter({
    routeTree: root.addChildren([route]),
    history: createMemoryHistory({ initialEntries: [`/docs/${topic}`] }),
  })
  render(
    <QueryClientProvider client={client}>
      <RouterProvider router={router} />
    </QueryClientProvider>
  )
  await screen.findByRole('heading', { level: 1 })
  return router
}

beforeEach(async () => {
  localStorage.clear()
  useSystemConfigStore
    .getState()
    .setConfig({ currency: { ...DEFAULT_CURRENCY_CONFIG } })
  i18next.addResourceBundle('en', 'translation', en.translation, true, true)
  await i18next.changeLanguage('en')
  vi.spyOn(window, 'scrollTo').mockImplementation(() => undefined)
})

describe('GMVUPUP documentation', () => {
  it('offers a plain-text Markdown link and copies the complete source for an agent', async () => {
    const user = userEvent.setup()
    await renderDocs('integration-guide')
    const agent = within(
      screen.getByRole('complementary', {
        name: 'Use this guide with an agent',
      })
    )

    expect(
      agent.getByRole('link', { name: 'Markdown source' })
    ).toHaveAttribute('href', '/gmvupup/docs/guide.md')
    await user.click(agent.getByRole('button', { name: 'Copy Markdown' }))
    expect(await navigator.clipboard.readText()).toBe(GUIDE_MARKDOWN)
  })

  it('opens the full guide from quick start and links to its video section', async () => {
    const user = userEvent.setup()
    await renderDocs()
    const navigation = screen.getByRole('navigation', {
      name: 'Documentation navigation',
    })
    await user.click(
      within(navigation).getByRole('link', { name: 'API integration guide' })
    )
    expect(
      await screen.findByRole('heading', { name: 'API integration guide' })
    ).toBeVisible()
    const link = within(
      screen.getByRole('navigation', { name: 'On this page' })
    ).getByRole('link', { name: '5. 提交视频任务并下载' })
    expect(link).toHaveAttribute('href', '#guide-section-5')
    expect(
      screen.getByRole('heading', { name: 'MiniMax-H3' }).closest('section')
    ).toHaveAttribute('id', 'guide-section-5')
    const downloads = screen.getAllByRole('link', { name: 'Download guide' })
    for (const download of downloads) {
      expect(download).toHaveAttribute('href', '/gmvupup/docs/guide.md')
    }
  })

  it('shows all guide code blocks and copies the Bash model query verbatim', async () => {
    const user = userEvent.setup()
    await renderDocs('integration-guide')
    const guide = screen.getByRole('article')
    const copy = within(guide).getAllByRole('button', { name: 'Copy code' })

    expect(copy).toHaveLength(17)
    expect(GUIDE_MARKDOWN).toContain('https://gmvupup.com/v1/files')
    expect(GUIDE_MARKDOWN).toContain('Idempotency-Key')
    expect(GUIDE_MARKDOWN).toContain('/v1/wan/tasks')
    expect(GUIDE_MARKDOWN).toContain('reference_video')
    expect(GUIDE_MARKDOWN).toContain('gemini-3.8-flash:generateContent')
    expect(GUIDE_MARKDOWN).toContain(
      '/v1/tasks/$TASK_ID/artifacts/video/content'
    )
    await user.click(copy[0])
    const code = await navigator.clipboard.readText()
    expect(code).toContain(
      "curl -sS --fail-with-body --max-time 30 'https://gmvupup.com/v1/models'"
    )
    expect(code).toContain('Authorization: Bearer $GMVUPUP_API_KEY')
  })

  it('copies a universal skill with both video protocols and credential safeguards', async () => {
    const user = userEvent.setup()
    await renderDocs('agent-skills')
    await user.click(screen.getByRole('button', { name: 'Copy prompt' }))
    await waitFor(() =>
      expect(screen.getByRole('button', { name: 'Copied' })).toBeVisible()
    )
    const copied = await navigator.clipboard.readText()
    expect(copied).toContain('https://gmvupup.com/v1/images/generations')
    expect(copied).toContain(
      'https://gmvupup.com/doubao/api/v3/contents/generations/tasks'
    )
    expect(copied).toContain('https://gmvupup.com/ali/api/v1/tasks/{task_id}')
    expect(copied).toContain('content.video_url')
    expect(copied).toContain('x-oneapi-request-id')
    expect(copied).toContain('GET https://gmvupup.com/v1/models')
    expect(copied).toContain('Never ask me to paste a key into chat')
    expect(copied).toContain('Ask me what to create.')
    expect(copied).not.toContain('/v1/v1/')
  })
  it('copies the selected image model and preserves the creative brief as text', async () => {
    const user = userEvent.setup()
    await renderDocs('agent-skills')
    screen.getByRole('tab', { name: 'Universal skill' }).focus()
    await user.keyboard('{ArrowRight}{Enter}')
    expect(
      screen.getByRole('tab', { name: 'Generate an image' })
    ).toHaveAttribute('aria-selected', 'true')
    await user.selectOptions(
      screen.getByRole('combobox', { name: 'Generation model' }),
      'nanobanana-3'
    )
    const brief =
      'A product poster with "hello" and $5 on two lines\nKeep the logo.'
    await user.type(
      screen.getByRole('textbox', { name: 'Your creative brief (optional)' }),
      brief
    )
    await user.click(screen.getByRole('button', { name: 'Copy prompt' }))
    const copied = await navigator.clipboard.readText()
    expect(copied).toContain('"model": "nanobanana-3"')
    expect(copied).toContain(brief)
    expect(copied).not.toContain('gpt-image-2.6')
    expect(copied).not.toContain('/doubao/api/v3/contents/generations/tasks')
  })
  it('switches video models without mixing Seedance and Wan request formats', async () => {
    const user = userEvent.setup()
    await renderDocs('agent-skills')
    await user.click(screen.getByRole('tab', { name: 'Generate a video' }))
    const model = screen.getByRole('combobox', { name: 'Generation model' })
    await user.selectOptions(model, 'doubao-seedance-2.0')
    await user.click(screen.getByRole('button', { name: 'Copy prompt' }))
    const seedance = await navigator.clipboard.readText()
    expect(seedance).toContain('"model": "doubao-seedance-2.0"')
    expect(seedance).toContain('"content"')
    expect(seedance).toContain('"resolution": "480p"')
    expect(seedance).not.toContain('/ali/api/v1')
    await user.selectOptions(model, 'wan3.0-video')
    await user.click(screen.getByRole('button', { name: 'Copy prompt' }))
    const wan = await navigator.clipboard.readText()
    expect(wan).toContain('"model": "wan3.0-video"')
    expect(wan).toContain('"resolution": "480P"')
    expect(wan).toContain('output.task_id')
    expect(wan).not.toContain('userPrompt')
    expect(wan).not.toContain('/doubao/api/v3/contents/generations/tasks')
  })
  it('offers a selectable Chinese prompt when clipboard access fails', async () => {
    const user = userEvent.setup()
    i18next.addResourceBundle('zh', 'translation', zh.translation, true, true)
    await i18next.changeLanguage('zh')
    await renderDocs('agent-skills')
    vi.spyOn(console, 'warn').mockImplementation(() => undefined)
    vi.spyOn(console, 'error').mockImplementation(() => undefined)
    vi.spyOn(navigator.clipboard, 'writeText').mockRejectedValue(
      new Error('denied')
    )
    await user.click(screen.getByRole('button', { name: '复制提示词' }))
    expect(
      screen.queryByRole('button', { name: 'Copied' })
    ).not.toBeInTheDocument()
    await user.click(screen.getByText('查看完整提示词'))
    const preview = screen.getByRole('textbox', { name: '完整 Agent 提示词' })
    expect(preview).toBeVisible()
    expect(preview).toHaveAttribute('readonly')
    expect(preview).toHaveProperty(
      'value',
      expect.stringContaining('从环境变量或 Agent 密钥存储读取 GMVUPUP_API_KEY')
    )
  })

  it('copies the SDK base URL with one v1 prefix', async () => {
    const user = userEvent.setup()
    await renderDocs()
    await user.click(screen.getByRole('button', { name: 'Copy Base URL' }))
    await waitFor(() =>
      expect(screen.getByRole('button', { name: 'Copied' })).toBeVisible()
    )
    expect(await navigator.clipboard.readText()).toBe('https://gmvupup.com/v1')
  })
  it('filters documentation and opens the matching topic with Enter', async () => {
    const user = userEvent.setup()
    const router = await renderDocs()
    const search = screen.getByRole('searchbox', {
      name: 'Search documentation',
    })
    await user.type(search, 'multipart')
    const nav = screen.getByRole('navigation', {
      name: 'Documentation navigation',
    })
    expect(
      within(nav).getByRole('link', { name: /Image editing/ })
    ).toBeVisible()
    await user.keyboard('{Enter}')
    await waitFor(() =>
      expect(router.state.location.pathname).toBe('/docs/image-edits')
    )
    expect(screen.getByRole('heading', { level: 1 })).toHaveTextContent(
      'Image editing'
    )
  })
  it('shows a clear empty search and restores navigation when cleared', async () => {
    const user = userEvent.setup()
    await renderDocs()
    await user.type(
      screen.getByRole('searchbox', { name: 'Search documentation' }),
      'not-a-real-endpoint'
    )
    expect(screen.getByRole('status')).toHaveTextContent(
      'No matching documents'
    )
    await user.click(screen.getByRole('button', { name: 'Clear search' }))
    expect(screen.queryByText('No matching documents')).not.toBeInTheDocument()
    expect(screen.getByRole('searchbox')).toHaveValue('')
  })
  it('copies the selected image model in the selected code language', async () => {
    const user = userEvent.setup()
    const imageExamples = DOC_PAGES.images.examples
    assert(imageExamples)
    render(
      <CodeExamples examples={imageExamples} models={DOC_PAGES.images.models} />
    )
    await user.selectOptions(
      screen.getByRole('combobox', { name: 'Example model' }),
      'nanobanana-3'
    )
    await user.click(screen.getByRole('tab', { name: 'Python' }))
    const panel = screen.getByRole('tabpanel', { name: 'Python' })
    await user.click(within(panel).getByRole('button', { name: 'Copy code' }))
    await waitFor(() =>
      expect(
        within(panel).getByRole('button', { name: 'Copied!' })
      ).toBeVisible()
    )
    const copied = await navigator.clipboard.readText()
    expect(copied).toContain('"model": "nanobanana-3"')
    expect(copied).toContain('https://gmvupup.com/v1/images/generations')
    expect(copied).not.toContain('gpt-image-2.6')
  })
  it('copies the selected Seedance model using the installed JSON protocol', async () => {
    const user = userEvent.setup()
    const video = DOC_PAGES.videos
    assert(video.examples)
    render(<CodeExamples examples={video.examples} models={video.models} />)
    await user.selectOptions(
      screen.getByRole('combobox', { name: 'Example model' }),
      'doubao-seedance-2.0'
    )
    await user.click(screen.getByRole('tab', { name: 'Python' }))
    const panel = screen.getByRole('tabpanel', { name: 'Python' })
    await user.click(within(panel).getByRole('button', { name: 'Copy code' }))
    await waitFor(() =>
      expect(
        within(panel).getByRole('button', { name: 'Copied!' })
      ).toBeVisible()
    )
    const copied = await navigator.clipboard.readText()
    expect(copied).toContain('"model": "doubao-seedance-2.0"')
    expect(copied).toContain('/doubao/api/v3/contents/generations/tasks')
    expect(copied).toContain('"content":')
    expect(copied).toContain('"duration": 4')
    expect(copied).toContain('"resolution": "720p"')
    expect(copied).toContain('"ratio": "16:9"')
    expect(copied).not.toMatch(/"(prompt|seconds|size)":/)
  })
  it('uses live provider prices in the video guide and only documents its video endpoint', async () => {
    useSystemConfigStore.getState().setConfig({
      currency: {
        ...DEFAULT_CURRENCY_CONFIG,
        quotaDisplayType: 'CNY',
        usdExchangeRate: 7.3,
      },
    })
    const model: PricingModel = {
      id: 1,
      completion_ratio: 1,
      model_name: 'doubao-seedance-2.5',
      quota_type: 0,
      model_ratio: 37.5,
      ordinary_pricing: true,
      enable_groups: ['default'],
      supported_endpoint_types: ['openai', 'anthropic', 'openai-video'],
      billing_plugin_variants: [
        {
          plugin_key: 'doubao',
          plugin_name: 'Doubao',
          billing_mode: 'tiered_expr',
          billing_expr:
            'u("resolution") == "480p" ? (u("video_input") == "video" ? tier("480p-video", u("tokens") * 0.000004602739726027397) : tier("480p-none", u("tokens") * 0.000007671232876712329)) : (u("video_input") == "video" ? tier("720p-video", u("tokens") * 0.000004602739726027397) : tier("720p-none", u("tokens") * 0.000007671232876712329))',
          billing_usage_schema: {
            tokens: { type: 'number', unit: 'token' },
            resolution: { enum: ['480p', '720p'] },
            video_input: { enum: ['none', 'video'] },
          },
        },
      ],
    }
    const router = await renderDocs('videos', true, [model])
    const table = screen.getAllByRole('table')[0]
    expect(within(table).getByText('doubao-seedance-2.5')).toBeVisible()
    expect(within(table).getByText('¥0.5')).toBeVisible()
    expect(within(table).getByText('¥1.2')).toBeVisible()
    expect(table).not.toHaveTextContent('¥547.5')
    await router.navigate({ to: '/docs/$topic', params: { topic: 'models' } })
    expect(await screen.findByText('doubao', { exact: true })).toBeVisible()
    expect(screen.queryByText('openai-video')).not.toBeInTheDocument()
    expect(screen.queryByText('anthropic')).not.toBeInTheDocument()
    expect(
      screen.queryByText('openai', { exact: true })
    ).not.toBeInTheDocument()
  })
  it('renders an empty catalog without inventing available models', async () => {
    await renderDocs('models')
    expect(await screen.findByText('No models are displayed yet')).toBeVisible()
    expect(
      screen.queryByRole('button', { name: 'Copy model ID' })
    ).not.toBeInTheDocument()
  })
  it('shows a catalog failure and allows an explicit retry', async () => {
    const user = userEvent.setup()
    const request = vi
      .spyOn(api, 'get')
      .mockRejectedValue(new Error('fixture network failure'))
    await renderDocs('models', false)
    expect(
      await screen.findByText('Could not load the model catalog')
    ).toBeVisible()
    request.mockResolvedValue({
      data: {
        success: true,
        data: [],
        vendors: [],
        group_ratio: {},
        usable_group: {},
        supported_endpoint: {},
        auto_groups: [],
      },
    })
    await user.click(screen.getByRole('button', { name: 'Retry' }))
    expect(await screen.findByText('No models are displayed yet')).toBeVisible()
  })
  it('keeps downloadable API paths on GMVUPUP and excludes upstream-only async routes', () => {
    const spec = JSON.parse(
      readFileSync('public/gmvupup/docs/openapi.json', 'utf8')
    )
    expect(API_BASE_URL).toBe('https://gmvupup.com/v1')
    expect(spec.servers).toEqual([{ url: new URL(API_BASE_URL).origin }])
    expect(JSON.stringify(spec)).not.toMatch(/gmvupup\.top/i)
    expect(Object.keys(spec.paths).sort()).toEqual([
      '/doubao/api/v3/contents/generations/tasks',
      '/doubao/api/v3/contents/generations/tasks/{task_id}',
      '/v1/chat/completions',
      '/v1/images/edits',
      '/v1/images/generations',
      '/v1/models',
      '/v1/tasks/{task_id}/artifacts/video/content',
      '/v1/videos',
      '/v1/videos/{task_id}',
      '/v1beta/models/gemini-3.8-flash:generateContent',
    ])
    const nativeExample =
      spec.paths['/doubao/api/v3/contents/generations/tasks'].post.requestBody
        .content['application/json'].example
    expect(nativeExample).toMatchObject({
      model: 'doubao-seedance-2.5',
      content: [{ type: 'text', text: expect.any(String) }],
      resolution: '480p',
      ratio: '16:9',
    })
    const guide = readFileSync('public/gmvupup/docs/guide.md', 'utf8')
    expect(guide).toContain('/doubao/api/v3/contents/generations/tasks')
    expect(guide).toContain('x-oneapi-request-id')
    expect(guide).toContain(API_BASE_URL)
    expect(guide).not.toMatch(/gmvupup\.top/i)
    expect(guide).not.toContain('固定秒价')
    for (const page of Object.values(DOC_PAGES)) {
      for (const source of Object.values(page.examples ?? {})) {
        expect(source).not.toMatch(/agtoken\.(vip|online)/)
        expect(source).not.toMatch(/gmvupup\.top/i)
        expect(source).not.toContain('/v1/v1/')
      }
    }
    expect(isDocTopic('__proto__')).toBe(false)
    expect(isDocTopic('not-an-article')).toBe(false)
  })
})
