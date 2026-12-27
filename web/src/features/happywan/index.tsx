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
import { Link } from '@tanstack/react-router'
import { Clapperboard } from 'lucide-react'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'

import { LoadingState } from '@/components/loading-state'
import { Button } from '@/components/ui/button'
import { NativeSelect, NativeSelectOption } from '@/components/ui/native-select'
import { useAuthStore } from '@/stores/auth-store'

import { keys, problem } from './api'
import { Composer } from './components/Composer'
import { History } from './components/History'

export function HappyWanStudio() {
  const user = useAuthStore((s) => s.auth.user?.id) || 0
  const { t } = useTranslation()
  const storageKey = `wan.token-id.${user}`
  const [choice, setChoice] = useState(() =>
    Number(sessionStorage.getItem(storageKey))
  )
  const query = useQuery({
    queryKey: ['wan-keys', user],
    queryFn: () => keys(user),
    enabled: !!user,
    meta: { errorToast: false },
    retry: false,
  })
  const list = query.data ?? []
  const selected =
    list.find((x) => x.id === choice) ??
    list.find((x) => !x.read_only) ??
    list[0]
  const token = selected?.id
  const scope = { user, token }
  return (
    <main className='mx-auto w-full max-w-7xl shrink-0 space-y-5 px-4 py-5 sm:px-6 lg:px-9 lg:py-8'>
      <div className='flex flex-wrap items-center justify-between gap-4'>
        <div className='flex items-center gap-3'>
          <div className='flex size-12 items-center justify-center rounded-2xl bg-violet-100 text-violet-800 dark:bg-violet-950 dark:text-violet-100'>
            <Clapperboard aria-hidden />
          </div>
          <div>
            <h1 className='text-xl font-bold tracking-tight sm:text-2xl'>
              {t('HappyWan studio')}
            </h1>
            <p className='text-muted-foreground mt-1 text-sm'>
              {t(
                'Upload your own media. Use only files you have permission to share.'
              )}
            </p>
          </div>
        </div>
        {token && (
          <label className='grid max-w-full gap-1.5 text-xs font-medium'>
            {t('Billing key')}
            <NativeSelect
              value={token}
              className='w-full max-w-72'
              onChange={(e) => {
                const id = Number(e.target.value)
                setChoice(id)
                sessionStorage.setItem(storageKey, String(id))
              }}
            >
              {list.map((x) => (
                <NativeSelectOption key={x.id} value={x.id}>
                  {x.name} · #{x.id}
                  {x.read_only ? ` · ${t('Read only')}` : ''}
                </NativeSelectOption>
              ))}
            </NativeSelect>
          </label>
        )}
      </div>
      {query.isPending && <LoadingState />}
      {query.isError && (
        <div role='alert'>
          <p className='text-destructive mb-3'>{problem(query.error)}</p>
          <Button variant='outline' onClick={() => void query.refetch()}>
            {t('Retry')}
          </Button>
        </div>
      )}
      {query.isSuccess && !token && (
        <div className='bg-card rounded-xl border p-6'>
          <p className='mb-4'>
            {t('Create an API key with HappyWan access to get started.')}
          </p>
          <Button render={<Link to='/keys' />}>{t('API Keys')}</Button>
        </div>
      )}
      {token && (
        <div
          key={`${user}-${token}`}
          className='grid min-w-0 items-start gap-5 lg:grid-cols-[minmax(0,1.45fr)_minmax(0,1fr)]'
        >
          {selected.read_only ? (
            <div className='bg-card rounded-xl border p-6'>
              <p className='mb-4'>
                {t(
                  'This key is read only. You can check history and download completed videos. Choose a funded key to generate.'
                )}
              </p>
              <Button render={<Link to='/keys' />}>{t('API Keys')}</Button>
            </div>
          ) : (
            <Composer scope={scope} />
          )}
          <History scope={scope} />
        </div>
      )}
    </main>
  )
}
