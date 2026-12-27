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
import { ImagePlus, Film, CircleCheck } from 'lucide-react'
import { useEffect, useRef, useState } from 'react'
import { useTranslation } from 'react-i18next'

import { Input } from '@/components/ui/input'
import { Progress } from '@/components/ui/progress'
import { toIntlLocale } from '@/i18n/languages'
import { formatBytes } from '@/lib/format'

import { problem, upload, type Media, type Scope } from '../api'
import { invalidFile } from '../lib/constraints'

export function Source(props: {
  scope: Scope
  kind: Media['type']
  disabled: boolean
  onChange: (m?: Media) => void
}) {
  const { t, i18n } = useTranslation()
  const locale = toIntlLocale(i18n.resolvedLanguage || i18n.language)
  const [file, setFile] = useState<File>()
  const [src, setSrc] = useState('')
  const [error, setError] = useState('')
  const [progress, setProgress] = useState<number>()
  const current = useRef<AbortController | null>(null)
  const image = props.kind === 'image'
  const id = `wan-${props.kind}`
  const label = image ? t('Product image') : t('Reference video')
  const hint = image
    ? t('JPG, PNG or WebP · up to 30 MB')
    : t('MP4 or MOV · 2–45 seconds · up to 200 MB')
  const Icon = image ? ImagePlus : Film
  useEffect(() => () => current.current?.abort(), [])
  useEffect(
    () => () => {
      if (src) URL.revokeObjectURL(src)
    },
    [src]
  )
  async function select(f: File) {
    current.current?.abort()
    const controller = new AbortController()
    current.current = controller
    setError('')
    setProgress(undefined)
    props.onChange(undefined)
    setFile(undefined)
    setSrc('')
    if (invalidFile(f, props.kind)) {
      setError(hint)
      return
    }
    setFile(f)
    setSrc(URL.createObjectURL(f))
    setProgress(0)
    try {
      const item = await upload(
        props.scope,
        f,
        props.kind,
        controller.signal,
        (n) => {
          if (!controller.signal.aborted) setProgress(n)
        }
      )
      if (controller.signal.aborted) return
      setProgress(100)
      props.onChange(item)
    } catch (e) {
      if (controller.signal.aborted) return
      setProgress(undefined)
      setError(problem(e))
    }
  }
  return (
    <div className='min-w-0 space-y-2'>
      <label className='block text-sm font-medium' htmlFor={id}>
        {label}
      </label>
      <div className='relative overflow-hidden rounded-xl border border-dashed border-slate-300 bg-slate-50/80 dark:border-slate-700 dark:bg-slate-950'>
        {src ? (
          <>
            {image ? (
              <img
                src={src}
                alt={label}
                className='h-32 w-full bg-black/90 object-contain'
              />
            ) : (
              <video
                src={src}
                aria-label={t('Video preview')}
                controls
                playsInline
                preload='metadata'
                className='h-32 w-full bg-black/90 object-contain'
              />
            )}
            <div className='flex min-w-0 items-center gap-2 p-2 text-xs'>
              {progress === 100 && (
                <CircleCheck
                  className='size-4 shrink-0 text-emerald-600'
                  aria-label={t('Uploaded')}
                />
              )}
              <span className='truncate'>{file?.name}</span>
              {!!file && (
                <span className='text-muted-foreground shrink-0'>
                  {formatBytes(file.size, locale)}
                </span>
              )}
            </div>
          </>
        ) : (
          <label
            htmlFor={id}
            className='flex min-h-32 cursor-pointer flex-col items-center justify-center gap-2 p-3 text-center hover:bg-violet-50 dark:hover:bg-violet-950'
          >
            <Icon
              className='size-6 text-violet-600 dark:text-violet-300'
              aria-hidden
            />
            <span className='text-sm font-medium'>
              {image ? t('Choose a local image') : t('Choose a local video')}
            </span>
            <span className='text-muted-foreground text-xs'>{hint}</span>
          </label>
        )}
        <Input
          id={id}
          type='file'
          aria-label={label}
          accept={image ? '.jpg,.jpeg,.png,.webp' : '.mp4,.mov'}
          disabled={props.disabled}
          aria-invalid={!!error}
          aria-describedby={error ? `${id}-error` : undefined}
          className={
            src
              ? 'bg-background w-full rounded-t-none border-0 border-t'
              : 'sr-only focus:not-sr-only'
          }
          onChange={(e) => {
            const selected = e.currentTarget.files?.[0]
            e.currentTarget.value = ''
            if (selected) void select(selected)
          }}
        />
        {progress !== undefined && progress < 100 && (
          <div className='space-y-1 px-3 pb-3' role='status'>
            <span className='text-xs'>
              {t('Uploading and checking the file…')}
            </span>
            <Progress value={progress} aria-label={t('Upload progress')} />
          </div>
        )}
      </div>
      {error && (
        <p id={`${id}-error`} className='text-destructive text-sm' role='alert'>
          {error}
        </p>
      )}
    </div>
  )
}
