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
import { useTranslation } from 'react-i18next'

import { Button } from '@/components/ui/button'
import { cn } from '@/lib/utils'

import type { VideoSecondPricing } from '../lib/task-price-display'

export function VideoResolutionPrices(
  props: VideoSecondPricing & {
    tiles?: boolean
    selection?: { value: string; onChange: (resolution: string) => void }
  }
) {
  const { t } = useTranslation()
  const selection = props.selection
  return (
    <div className='col-span-full min-w-0 space-y-2'>
      {selection ? (
        <table className='w-full table-fixed text-start text-xs tabular-nums'>
          <thead>
            <tr className='text-muted-foreground'>
              <th className='w-[26%] text-start font-normal'>
                {t('Resolution')}
              </th>
              <th className='text-end font-normal'>
                {props.estimated ? t('No reference video') : t('Price')}
              </th>
              {props.estimated && (
                <th className='text-end font-normal'>
                  {t('With reference video')}
                </th>
              )}
            </tr>
          </thead>
          <tbody>
            {props.rows.map((row) => (
              <tr key={row.resolution}>
                <th scope='row' className='pt-1.5 text-start font-medium'>
                  <Button
                    type='button'
                    variant='outline'
                    size='sm'
                    className='h-8 w-full min-w-0 rounded-lg px-1 text-xs font-semibold uppercase aria-pressed:border-violet-600 aria-pressed:bg-violet-100 aria-pressed:text-violet-900 dark:aria-pressed:bg-violet-900 dark:aria-pressed:text-violet-100'
                    aria-pressed={selection.value === row.resolution}
                    onClick={() => selection.onChange(row.resolution)}
                  >
                    {row.resolution}
                  </Button>
                </th>
                <td className='pt-1.5 text-end'>
                  <strong className='text-sm'>{row.price}</strong> / {t('s')}
                </td>
                {row.referencePrice && (
                  <td className='pt-1.5 text-end'>
                    <strong className='text-sm'>{row.referencePrice}</strong> /{' '}
                    {t('s')}
                  </td>
                )}
              </tr>
            ))}
          </tbody>
        </table>
      ) : (
        <dl
          className={cn(
            'grid min-w-0 gap-2 text-sm',
            props.tiles &&
              'grid-cols-[repeat(auto-fit,minmax(min(100%,5.5rem),1fr))]'
          )}
        >
          {props.rows.map((row) => (
            <div
              key={row.resolution}
              className={cn(
                'min-w-0',
                props.tiles
                  ? 'border-border/60 bg-card/65 space-y-1.5 rounded-md border px-2.5 py-2'
                  : 'flex flex-wrap items-baseline justify-between gap-x-4 gap-y-1'
              )}
            >
              <dt className='text-muted-foreground'>{row.resolution}</dt>
              <dd className='min-w-0 space-y-1 font-mono tabular-nums'>
                <div>
                  {row.referencePrice && (
                    <span className='text-muted-foreground block font-sans text-xs'>
                      {t('No reference video')}
                    </span>
                  )}
                  <strong>{row.price}</strong>
                  <span className='text-muted-foreground whitespace-nowrap'>
                    {' '}
                    / {t('s')}
                  </span>
                </div>
                {row.referencePrice && (
                  <div>
                    <span className='text-muted-foreground block font-sans text-xs'>
                      {t('With reference video')}
                    </span>
                    <strong>{row.referencePrice}</strong>
                    <span className='text-muted-foreground whitespace-nowrap'>
                      {' '}
                      / {t('s')}
                    </span>
                  </div>
                )}
              </dd>
            </div>
          ))}
        </dl>
      )}
      {props.estimated && (
        <p className='text-muted-foreground text-xs leading-5'>
          {t(
            'Estimated at 16:9, 24 fps. With reference video, count input and output duration subject to a minimum. Final charges use actual video tokens.'
          )}
        </p>
      )}
      {props.extraImagePrice !== undefined && (
        <p className='text-muted-foreground text-xs leading-5'>
          {t(
            'Add the input and output video seconds, then multiply by the output resolution rate. The first 5 input images are free, and each additional image costs {{price}}. Audio has no separate charge.',
            { price: props.extraImagePrice }
          )}
        </p>
      )}
    </div>
  )
}
