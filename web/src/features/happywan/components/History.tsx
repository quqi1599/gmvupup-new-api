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
import { useQuery } from '@tanstack/react-query'
import { History as HistoryIcon, RefreshCw } from 'lucide-react'
import { useState, useEffect } from 'react'
import { useTranslation } from 'react-i18next'

import { LoadingState } from '@/components/loading-state'
import { Button } from '@/components/ui/button'
import { Card } from '@/components/ui/card'
import { Input } from '@/components/ui/input'

import { history, lookup, problem, type Scope } from '../api'
import { active } from '../lib/constraints'
import { useReceipt, updateReceipt } from '../lib/receipt'
import { TaskCard } from './TaskCard'

export function History(props: { scope: Scope }) {
  const scope = props.scope
  const { t } = useTranslation()
  const [page, setPage] = useState(1)
  const [tracking, setTracking] = useState('')
  const [search, setSearch] = useState('')
  const receipt = useReceipt(scope)
  const tasks = useQuery({
    queryKey: ['wan-history', scope, page],
    queryFn: () => history(scope, page),
    retry: false,
    meta: { errorToast: false },
    refetchInterval: (q) =>
      q.state.error || q.state.data?.data.some(active) ? 12000 : 45000,
    refetchOnReconnect: 'always',
    refetchOnWindowFocus: 'always',
  })
  const single = useQuery({
    queryKey: ['wan-task', scope, tracking],
    enabled: !!tracking,
    queryFn: () => lookup(scope, tracking),
    retry: false,
    meta: { errorToast: false },
    refetchInterval: (q) =>
      q.state.error || !q.state.data || active(q.state.data) ? 12000 : false,
    refetchOnReconnect: 'always',
  })
  const rows = tasks.data?.data || []
  const shown = rows.filter((x) => !tracking || x.id !== single.data?.id)
  const missing =
    receipt?.key &&
    !rows.some(
      (x) =>
        x.idempotency_key === receipt.key ||
        (!!receipt.id && x.id === receipt.id)
    )
  const pending = useQuery({
    queryKey: ['wan-receipt', scope, receipt?.key],
    queryFn: () => history(scope, 1, receipt?.key),
    enabled: !!missing,
    retry: false,
    meta: { errorToast: false },
    refetchInterval: (q) =>
      q.state.error ||
      !q.state.data?.data.length ||
      q.state.data.data.some(active)
        ? 10000
        : false,
    refetchOnReconnect: 'always',
  })
  const recovered =
    missing &&
    pending.data?.data.find(
      (item) =>
        item.idempotency_key === receipt.key ||
        (!!receipt.id && item.id === receipt.id)
    )
  const recoveredId = (
    recovered || rows.find((x) => x.idempotency_key === receipt?.key)
  )?.id
  useEffect(() => {
    if (receipt?.key && !receipt.id && recoveredId) {
      updateReceipt(scope, receipt.key, recoveredId)
    }
  }, [receipt?.key, receipt?.id, scope, recoveredId])
  function refresh() {
    void tasks.refetch()
    if (tracking) void single.refetch()
    if (missing) void pending.refetch()
  }
  return (
    <Card className='min-w-0 gap-4 rounded-2xl p-5 md:p-6'>
      <div className='flex items-center justify-between gap-2'>
        <h2 className='flex items-center gap-2 font-semibold'>
          <HistoryIcon aria-hidden className='size-5' />
          {t('Video history')}
        </h2>
        <Button
          variant='outline'
          size='sm'
          disabled={tasks.isFetching}
          onClick={refresh}
        >
          <RefreshCw aria-hidden />
          {t('Refresh')}
        </Button>
      </div>
      <p className='text-muted-foreground text-xs leading-5'>
        {t(
          'Active tasks refresh automatically. Leave and return with the same key. Rechecking never starts another generation.'
        )}
      </p>
      <form
        className='flex gap-2'
        onSubmit={(e) => {
          e.preventDefault()
          if (!/^[a-zA-Z0-9_-]{1,180}$/.test(search.trim())) return
          if (search.trim() === tracking) void single.refetch()
          else setTracking(search.trim())
        }}
      >
        <Input
          aria-label={t('Task ID')}
          placeholder={t('Find a task by ID')}
          maxLength={180}
          value={search}
          onChange={(e) => setSearch(e.target.value)}
        />
        <Button
          variant='secondary'
          type='submit'
          disabled={!/^[a-zA-Z0-9_-]{1,180}$/.test(search.trim())}
        >
          {t('Check task')}
        </Button>
      </form>
      {tracking && (
        <section className='bg-muted/40 min-w-0 rounded-lg p-3'>
          <div className='flex items-center justify-between text-xs'>
            {t('Tracked task')}
            <Button
              variant='ghost'
              onClick={() => {
                setTracking('')
                setSearch('')
              }}
              size='sm'
            >
              {t('Clear')}
            </Button>
          </div>
          {single.isPending && <LoadingState size='sm' />}
          {single.isError && (
            <p role='alert' className='text-destructive text-xs'>
              {problem(single.error)}
            </p>
          )}
          {single.data && (
            <TaskCard key={single.data.id} scope={scope} task={single.data} />
          )}
        </section>
      )}
      {tasks.isPending && <LoadingState size='sm' />}
      {(tasks.isError || (!!missing && pending.isError)) && (
        <p role='alert' className='text-destructive text-sm'>
          {t(
            'Status unavailable. Reconnecting automatically. Keep the original task ID.'
          )}
        </p>
      )}
      {recovered && recovered.id !== single.data?.id && (
        <TaskCard task={recovered} scope={scope} />
      )}
      {!!missing && !recovered && (
        <p className='text-muted-foreground text-sm break-all' role='status'>
          {t('Looking up your original submission…')}{' '}
          {receipt?.id || receipt?.key}
        </p>
      )}
      {!rows.length && tasks.isSuccess && !receipt && !tracking && (
        <p className='text-muted-foreground rounded-xl border border-dashed px-4 py-9 text-center text-sm'>
          {t('Your videos and downloads will appear here.')}
        </p>
      )}
      <div className='min-w-0'>
        {shown.map((x) => (
          <TaskCard key={x.id || x.idempotency_key} scope={scope} task={x} />
        ))}
      </div>
      {(page > 1 || tasks.data?.has_more) && (
        <div className='flex justify-between gap-3'>
          <Button
            size='sm'
            variant='outline'
            disabled={page === 1}
            onClick={() => setPage(page - 1)}
          >
            {t('Previous')}
          </Button>
          <Button
            size='sm'
            variant='outline'
            disabled={!tasks.data?.has_more}
            onClick={() => setPage(page + 1)}
          >
            {t('Next')}
          </Button>
        </div>
      )}
    </Card>
  )
}
