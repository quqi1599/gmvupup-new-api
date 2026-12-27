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
import { Download, Hourglass } from 'lucide-react'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'

import { CopyButton } from '@/components/copy-button'
import { Button } from '@/components/ui/button'
import { Progress } from '@/components/ui/progress'
import { toIntlLocale } from '@/i18n/languages'
import { formatQuotaWithCurrency } from '@/lib/currency'
import { formatNumber } from '@/lib/format'
import { cn } from '@/lib/utils'

import { download, problem, type Task, type Scope } from '../api'
import { active, delayed, state } from '../lib/constraints'

export function TaskCard(props: { task: Task; scope: Scope }) {
  const { t, i18n } = useTranslation()
  const locale = toIntlLocale(i18n.resolvedLanguage || i18n.language)
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState('')
  const task = props.task
  const status = state(task)
  const messages = {
    completed: t('Completed'),
    failed: t('Failed'),
    running: t('Generating'),
    queued: t('Queued'),
    unknown: t('Checking submission'),
  }
  const progress = Math.min(
    100,
    Math.max(0, Number.parseFloat(String(task.progress)) || 0)
  )
  async function save() {
    setBusy(true)
    setError('')
    try {
      await download(props.scope, task.id)
    } catch (e) {
      setError(problem(e))
    } finally {
      setBusy(false)
    }
  }
  return (
    <article className='min-w-0 space-y-2 border-t py-4'>
      <div className='flex flex-wrap items-center justify-between gap-2'>
        <span
          className={cn(
            'rounded-full px-2.5 py-1 text-xs font-semibold',
            status === 'completed' &&
              'bg-emerald-50 text-emerald-800 dark:bg-emerald-950 dark:text-emerald-200',
            status === 'failed' && 'bg-destructive/10 text-destructive',
            active(task) &&
              'bg-violet-100 text-violet-800 dark:bg-violet-950 dark:text-violet-100'
          )}
        >
          {messages[status]}
          {active(task) &&
            status !== 'unknown' &&
            ` · ${formatNumber(progress, locale)}%`}
        </span>
        {!!task.created_at && (
          <time className='text-muted-foreground text-xs'>
            {new Date(task.created_at * 1000).toLocaleString(locale, {
              month: 'short',
              day: 'numeric',
              hour: '2-digit',
              minute: '2-digit',
              second: '2-digit',
            })}
          </time>
        )}
      </div>
      {task.id && (
        <div className='flex items-center gap-2'>
          <code className='text-muted-foreground min-w-0 flex-1 font-mono text-xs break-all'>
            {task.id}
          </code>
          <CopyButton size='sm' value={task.id} tooltip={t('Copy task ID')} />
        </div>
      )}
      {active(task) && status !== 'unknown' && (
        <Progress value={progress} aria-label={t('Video progress')} />
      )}
      {delayed(task) && (
        <p className='flex items-start gap-1.5 text-xs leading-5 text-amber-900 dark:text-amber-200'>
          <Hourglass className='mt-0.5 size-4 shrink-0' aria-hidden />
          {t(
            'Over 10 minutes. This task is still tracked. Return later with the same key. Do not submit again.'
          )}
        </p>
      )}
      {status === 'failed' && (
        <p className='text-destructive text-xs'>
          {t(
            'Generation failed. Check the task and billing logs before creating another video.'
          )}
        </p>
      )}
      <div className='flex flex-wrap items-center justify-between gap-2'>
        {status === 'completed' && task.quota != null && (
          <p className='text-muted-foreground text-xs'>
            {t('Billed')}{' '}
            {formatQuotaWithCurrency(task.quota, {
              locale,
              abbreviate: false,
              fixedFractionDigits: 2,
            })}
          </p>
        )}
        {status === 'completed' &&
          task.id &&
          (task.downloadable === false ? (
            <span className='text-muted-foreground text-xs'>
              {t('Download unavailable. Refresh the original task.')}
            </span>
          ) : (
            <Button
              size='sm'
              variant='outline'
              className='ms-auto'
              disabled={busy}
              onClick={save}
            >
              <Download aria-hidden />
              {busy ? t('Downloading…') : t('Download video')}
            </Button>
          ))}
      </div>
      {error && (
        <p role='alert' className='text-destructive text-sm'>
          {error}
        </p>
      )}
    </article>
  )
}
