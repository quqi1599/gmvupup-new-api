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
import { zodResolver } from '@hookform/resolvers/zod'
import { useMutation, useQueryClient } from '@tanstack/react-query'
import { Clapperboard, ImagePlus, Video } from 'lucide-react'
import { useRef, useState } from 'react'
import { useForm, useWatch } from 'react-hook-form'
import { useTranslation } from 'react-i18next'

import { ConfirmDialog } from '@/components/confirm-dialog'
import { Button } from '@/components/ui/button'
import { Card } from '@/components/ui/card'
import { Input } from '@/components/ui/input'
import { NativeSelect, NativeSelectOption } from '@/components/ui/native-select'
import { Textarea } from '@/components/ui/textarea'
import { toIntlLocale } from '@/i18n/languages'
import { formatLocalCurrencyAmount } from '@/lib/currency'
import { formatNumber } from '@/lib/format'

import {
  definitelyRejected,
  problem,
  submit,
  type Media,
  type Scope,
} from '../api'
import {
  createRequest,
  estimate,
  settings,
  type Values,
} from '../lib/constraints'
import { reserve, updateReceipt, useReceipt } from '../lib/receipt'
import { Source } from './Source'

export function Composer(props: { scope: Scope }) {
  const { t, i18n } = useTranslation()
  const locale = toIntlLocale(i18n.resolvedLanguage || i18n.language)
  const { scope } = props
  const query = useQueryClient()
  const [replace, setReplace] = useState(true)
  const [video, setVideo] = useState<Media>()
  const [image, setImage] = useState<Media>()
  const [error, setError] = useState('')
  const [confirm, setConfirm] = useState(false)
  const [resetting, setResetting] = useState(false)
  const [revision, setRevision] = useState(0)
  const receipt = useReceipt(scope)
  const lock = useRef(false)
  const form = useForm<Values>({
    resolver: zodResolver(settings),
    mode: 'onChange',
    defaultValues: {
      duration: 3,
      ratio: '9:16',
      resolution: '480P',
      prompt: '',
    },
  })
  const [duration, resolution, prompt, ratio] = useWatch({
    control: form.control,
    name: ['duration', 'resolution', 'prompt', 'ratio'],
  })
  const values: Values = { duration, resolution, prompt, ratio }
  const ready =
    settings.safeParse(values).success && video && (!replace || image)
  const estimateText =
    video?.duration &&
    Number.isInteger(values.duration) &&
    values.duration >= 2 &&
    values.duration <= 45
      ? formatLocalCurrencyAmount(
          estimate(video.duration, values.duration, values.resolution),
          { locale, fixedFractionDigits: 2 }
        )
      : '—'
  const seconds = video?.duration ? formatNumber(video.duration, locale) : '—'
  const mutation = useMutation({
    retry: false,
    networkMode: 'always',
    meta: { errorToast: false },
    mutationFn: async () => {
      if (!ready || !video) return
      if (!navigator.onLine) {
        throw new Error(t('Check your connection before submitting.'))
      }
      if (
        [video, replace ? image : undefined].some(
          (x) => x && x.expires_at <= Date.now() / 1000 + 60
        )
      ) {
        setError(t('An upload expired. Choose the file again.'))
        return
      }
      const key = await reserve(scope)
      if (!key) return
      try {
        const task = await submit(
          scope,
          key,
          createRequest(values, video, replace ? image : undefined)
        )
        if (task.id) updateReceipt(scope, key, task.id)
      } catch (e) {
        if (definitelyRejected(e)) updateReceipt(scope, key)
        throw e
      }
    },
    onError: (e) => setError(problem(e)),
    onSettled: () => {
      lock.current = false
      void query.invalidateQueries({ queryKey: ['wan-history', scope] })
    },
  })
  function start() {
    if (lock.current || receipt || !ready) return
    lock.current = true
    setConfirm(false)
    setError('')
    mutation.mutate()
  }
  function clear() {
    if (!receipt || mutation.isPending) return
    setResetting(false)
    updateReceipt(scope, receipt.key)
    form.reset()
    setVideo(undefined)
    setImage(undefined)
    setError('')
    setRevision((x) => x + 1)
  }
  const locked = !!receipt || mutation.isPending
  return (
    <Card className='min-w-0 gap-4 rounded-2xl p-5 md:p-6'>
      <form
        onSubmit={form.handleSubmit(() => setConfirm(true))}
        className='space-y-5'
      >
        <fieldset className='min-w-0 space-y-4' disabled={locked}>
          <legend className='sr-only'>{t('Choose a workflow')}</legend>
          <div className='bg-muted grid grid-cols-2 gap-1 rounded-xl p-1'>
            <Button
              type='button'
              variant={replace ? 'default' : 'ghost'}
              aria-pressed={replace}
              className='h-10 rounded-lg'
              onClick={() => setReplace(true)}
            >
              <ImagePlus aria-hidden />
              {t('Product replacement')}
            </Button>
            <Button
              type='button'
              variant={!replace ? 'default' : 'ghost'}
              aria-pressed={!replace}
              className='h-10 rounded-lg'
              onClick={() => {
                setImage(undefined)
                setReplace(false)
              }}
            >
              <Video aria-hidden />
              {t('Video recreation')}
            </Button>
          </div>
          <p className='text-muted-foreground text-sm leading-6'>
            {replace
              ? t(
                  'Keep the camera movement and replace the product with your photo.'
                )
              : t(
                  'Recreate the framing and rhythm of a reference clip with a new prompt.'
                )}
          </p>
          <div
            key={revision}
            className={
              replace ? 'grid min-w-0 items-start gap-4 sm:grid-cols-2' : ''
            }
          >
            {replace && (
              <Source
                scope={scope}
                kind='image'
                onChange={setImage}
                disabled={locked}
              />
            )}
            <Source
              scope={scope}
              kind='video'
              onChange={setVideo}
              disabled={locked}
            />
          </div>
          <div className='space-y-1.5'>
            <div className='flex items-center justify-between gap-2'>
              <label className='text-sm font-medium' htmlFor='wan-prompt'>
                {t('Video prompt')}
              </label>
              <Button
                type='button'
                variant='link'
                size='sm'
                onClick={() =>
                  form.setValue(
                    'prompt',
                    replace
                      ? t(
                          'Use the product from the photo. Keep its color, shape and logo. Match the camera movement and timing of the video.'
                        )
                      : t(
                          'Follow the shot order and rhythm of the reference video. Film a blue ceramic cup on a sunlit table.'
                        ),
                    { shouldValidate: true }
                  )
                }
              >
                {t('Use example')}
              </Button>
            </div>
            <Textarea
              id='wan-prompt'
              rows={3}
              maxLength={20000}
              placeholder={t('Describe the scene, product and motion')}
              aria-invalid={!!form.formState.errors.prompt}
              {...form.register('prompt')}
            />
          </div>
          <div className='grid grid-cols-3 items-start gap-3 text-sm'>
            <label className='grid min-w-0 gap-2'>
              {t('Duration (s)')}
              <Input
                id='wan-duration'
                type='number'
                min={2}
                max={45}
                step={1}
                {...form.register('duration', { valueAsNumber: true })}
                aria-invalid={!!form.formState.errors.duration}
              />
            </label>
            <label className='grid min-w-0 gap-2'>
              {t('Resolution')}
              <NativeSelect className='w-full' {...form.register('resolution')}>
                <NativeSelectOption>480P</NativeSelectOption>
                <NativeSelectOption>720P</NativeSelectOption>
              </NativeSelect>
            </label>
            <label className='grid min-w-0 gap-2'>
              {t('Aspect ratio')}
              <NativeSelect className='w-full' {...form.register('ratio')}>
                <NativeSelectOption>9:16</NativeSelectOption>
                <NativeSelectOption>16:9</NativeSelectOption>
              </NativeSelect>
            </label>
          </div>
          {form.formState.errors.duration && (
            <p className='text-destructive text-sm'>
              {t('Enter a whole number from 2 to 45.')}
            </p>
          )}
        </fieldset>
        {!receipt && (
          <div className='space-y-3 rounded-xl bg-violet-50 p-4 dark:bg-violet-950/40'>
            <div className='flex items-center justify-between gap-2 text-sm'>
              <span>{t('Estimated charge')}</span>
              <strong
                className='text-xl text-violet-800 tabular-nums dark:text-violet-200'
                aria-live='polite'
              >
                {estimateText}
              </strong>
            </div>
            <p className='text-muted-foreground text-xs leading-5'>
              {t('{{input}} s input + {{output}} s output · {{resolution}}', {
                input: seconds,
                output: Number.isFinite(values.duration)
                  ? formatNumber(values.duration, locale)
                  : '—',
                resolution: values.resolution,
              })}{' '}
              ·{' '}
              {t(
                'Default group estimate. Final charge depends on measured usage.'
              )}
            </p>
            <Button
              className='h-11 w-full bg-violet-700 text-white hover:bg-violet-800'
              type='submit'
              disabled={!ready || locked}
            >
              <Clapperboard aria-hidden />
              {t('Generate video')}
            </Button>
          </div>
        )}
        {receipt && (
          <div className='bg-muted space-y-3 rounded-xl p-4 text-sm'>
            <p role='status'>
              {receipt.id
                ? t('Submitted. Follow this task in video history.')
                : t(
                    'Checking this submission. Do not submit again, even if the connection drops.'
                  )}
            </p>
            <code className='block text-xs break-all'>
              {receipt.id || receipt.key}
            </code>
            <Button
              type='button'
              disabled={mutation.isPending}
              variant='outline'
              onClick={() => (receipt.id ? clear() : setResetting(true))}
            >
              {t('New task')}
            </Button>
          </div>
        )}
        {error && !receipt?.id && (
          <p className='text-destructive text-sm break-words' role='alert'>
            {error}
          </p>
        )}
      </form>
      <ConfirmDialog
        open={confirm}
        onOpenChange={setConfirm}
        title={t('Confirm generation')}
        desc={t(
          'Estimated charge {{amount}}. Includes the reference clip and output. Only submit once.',
          { amount: estimateText }
        )}
        confirmText={t('Confirm and generate')}
        disabled={locked || !ready}
        handleConfirm={start}
      />
      <ConfirmDialog
        open={resetting}
        onOpenChange={setResetting}
        title={t('Check the original task first')}
        desc={t(
          'This will not cancel an existing task. Check your history before starting a new paid generation.'
        )}
        confirmText={t('Start a separate task')}
        handleConfirm={clear}
      />
    </Card>
  )
}
