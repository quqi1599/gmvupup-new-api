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
import { Link } from '@tanstack/react-router'
import { BookOpenText, ChevronRight, RotateCcw } from 'lucide-react'
import { useState, type ReactNode } from 'react'
import { useTranslation } from 'react-i18next'

import { CopyButton } from '@/components/copy-button'
import { Dialog } from '@/components/dialog'
import { Button } from '@/components/ui/button'
import { Card, CardContent, CardFooter, CardHeader } from '@/components/ui/card'
import { Textarea } from '@/components/ui/textarea'
import { GmvupupModelLogo } from '@/features/gmvupup/components/model-logo'
import {
  getCustomerModelName,
  isNativeSeedanceModel,
} from '@/features/gmvupup/customer-models'

import { compileBillingExpression } from '../lib/billing-expression/parser'
import { evaluateBillingExpression } from '../lib/billing-expression/runtime'
import {
  formatTaskUsageUnitPrice,
  type DynamicPriceOptions,
  type DynamicPricingSummary,
} from '../lib/dynamic-price'
import { getFixedPriceUnit } from '../lib/model-helpers'
import {
  getSeedanceSecondRates,
  type VideoSecondPricing,
} from '../lib/task-price-display'
import type { PricingModel } from '../types'
import { ModelBillingModeBadge } from './model-billing-mode-badge'
import { VideoResolutionPrices } from './video-resolution-prices'

type MerchantCardProps = {
  model: PricingModel
  guide: { title: string; description: string; prompt: string }
  quantity: number
  priceOptions: DynamicPriceOptions
  dynamicSummary: DynamicPricingSummary | null
  videoPricing: VideoSecondPricing | null
  priceSummary: ReactNode
  onClick: (model: string) => void
}

// Use raw billing values to avoid multiplying rounded or localized display prices.
function videoExample(model: PricingModel, seconds: number, selected: string) {
  if (isNativeSeedanceModel(model)) {
    const rate = getSeedanceSecondRates(model)?.find(
      (row) => row.resolution === selected
    )
    if (!rate) return null
    return { resolution: selected.toUpperCase(), cost: rate.price * seconds }
  }

  const variant = model.billing_plugin_variants?.find(
    (item) => item.plugin_key === 'hailuo'
  )
  const schema = variant?.billing_usage_schema ?? model.billing_usage_schema
  const resolution = schema?.resolution?.enum?.find(
    (value) => value.toUpperCase() === selected.toUpperCase()
  )
  if (!resolution) return null
  const expression = compileBillingExpression(
    variant?.billing_expr ?? model.billing_expr ?? ''
  )
  if (expression.status !== 'ready') return null
  const result = evaluateBillingExpression(expression, {
    usage: { seconds, resolution, input_video_seconds: 0, input_images: 0 },
  })
  if (result.status !== 'success') return null
  return { resolution: resolution.toUpperCase(), cost: result.cost }
}

function CostExample(
  props: Pick<
    MerchantCardProps,
    'model' | 'dynamicSummary' | 'priceOptions' | 'quantity'
  > & { resolution?: string; referenceSeconds?: number }
) {
  const { t } = useTranslation()
  const model = props.model
  let label: string
  let cost: number
  if (props.resolution) {
    const input = props.referenceSeconds ?? 0
    const video = videoExample(model, props.quantity + input, props.resolution)
    if (!video) return null
    label =
      input > 0
        ? t('{{input}} s input + {{output}} s output · {{resolution}}', {
            input,
            output: props.quantity,
            resolution: video.resolution,
          })
        : t('{{amount}} s · {{resolution}} · no reference video', {
            amount: props.quantity,
            resolution: video.resolution,
          })
    cost = video.cost
  } else if (
    getFixedPriceUnit(model) === 'image' &&
    model.model_price != null &&
    !props.dynamicSummary
  ) {
    label =
      props.quantity === 1
        ? t('1 image')
        : t('{{amount}} images', { amount: props.quantity })
    cost = model.model_price * props.quantity
  } else {
    const summary = props.dynamicSummary
    if (
      !summary ||
      summary.isMixedBilling ||
      summary.hasRequestRules ||
      summary.isSpecialExpression ||
      summary.providerCount
    ) {
      return null
    }
    const input = summary.primaryEntries.find(
      (entry) => entry.field === 'inputPrice' && entry.unit === 'token'
    )
    const output = summary.primaryEntries.find(
      (entry) => entry.field === 'outputPrice' && entry.unit === 'token'
    )
    if (!input || !output || input.formattedRange || output.formattedRange) {
      return null
    }
    label = t('1K uncached input + 1K output tokens')
    cost = (input.value + output.value) / 1000
  }
  if (!Number.isFinite(cost) || cost < 0) return null
  return (
    <div
      aria-live='polite'
      className='mt-auto flex flex-wrap items-center justify-between gap-x-3 gap-y-1 border-t border-dashed pt-3 text-xs'
    >
      <span className='text-muted-foreground'>{label}</span>
      <span className='text-base font-bold text-violet-800 tabular-nums dark:text-violet-300'>
        <span className='sr-only'>{t('Estimated cost')}</span>≈{' '}
        {formatTaskUsageUnitPrice(
          cost,
          props.priceOptions,
          cost * (props.priceOptions.groupRatioMultiplier ?? 1) >= 0.01
            ? 2
            : undefined
        )}
      </span>
    </div>
  )
}

function PromptExample(props: { title: string; prompt: string }) {
  const { t } = useTranslation()
  const [draft, setDraft] = useState(props.prompt)
  return (
    <Dialog
      initialFocus={false}
      title={props.title}
      description={t(
        'Edit the product details, then copy the prompt to your creation tool.'
      )}
      contentClassName='sm:max-w-lg'
      trigger={
        <Button
          type='button'
          variant='secondary'
          className='h-9 gap-2 rounded-lg bg-violet-50 px-3.5 text-violet-800 hover:bg-violet-100 dark:bg-violet-400/15 dark:text-violet-200'
        >
          <BookOpenText aria-hidden />
          {t('Example prompt')}
        </Button>
      }
      footer={
        <>
          <Button
            variant='outline'
            size='lg'
            disabled={draft === props.prompt}
            onClick={() => setDraft(props.prompt)}
          >
            <RotateCcw aria-hidden />
            {t('Restore example')}
          </Button>
          {draft.trim() ? (
            <CopyButton
              value={draft.trim()}
              size='lg'
              variant='default'
              aria-label={t('Copy prompt')}
              className='bg-violet-700 text-white hover:bg-violet-800'
            >
              {t('Copy prompt')}
            </CopyButton>
          ) : (
            <Button disabled size='lg'>
              {t('Copy prompt')}
            </Button>
          )}
        </>
      }
    >
      <Textarea
        aria-label={t('Example prompt')}
        className='min-h-40 p-3 leading-7'
        value={draft}
        onChange={(event) => setDraft(event.target.value)}
      />
    </Dialog>
  )
}

export function MerchantCard(props: MerchantCardProps) {
  const { t } = useTranslation()
  const name = getCustomerModelName(props.model)
  const [inputSeconds, setInputSeconds] = useState(0)
  const [choice, setChoice] = useState<string>()
  const rows = props.videoPricing?.rows
  const resolution =
    rows?.find((row) => row.resolution === choice)?.resolution ??
    rows?.find((row) => row.resolution.toLowerCase() === '720p')?.resolution ??
    rows?.[0]?.resolution
  return (
    <Card className='min-w-0 gap-3.5 rounded-2xl pt-5 shadow-sm shadow-black/[0.03] transition-shadow hover:shadow-md hover:ring-violet-300 dark:hover:ring-violet-800'>
      <CardHeader className='flex items-center gap-3 px-5'>
        <div className='bg-background flex size-11 shrink-0 items-center justify-center rounded-xl border'>
          <GmvupupModelLogo
            modelName={name}
            icon={props.model.icon || props.model.vendor_icon}
            size={26}
          />
        </div>
        <div className='min-w-0'>
          <h3 className='text-[17px] leading-snug font-semibold tracking-tight'>
            {props.guide.title}
          </h3>
          <div className='mt-0.5 flex min-w-0 items-center gap-1'>
            <span
              title={props.model.model_name}
              className='text-muted-foreground truncate text-[13px]'
            >
              {name}
            </span>
            <CopyButton
              value={props.model.model_name}
              tooltip={t('Copy model name')}
              className='text-muted-foreground size-7'
              iconClassName='size-3'
            />
          </div>
        </div>
      </CardHeader>
      <CardContent className='flex flex-1 flex-col gap-3.5 px-5'>
        <p className='text-foreground/75 text-sm leading-6 md:min-h-12'>
          {props.guide.description}
        </p>
        <div
          role='group'
          aria-label={t('Pricing')}
          className='bg-muted/50 flex flex-1 flex-col gap-2.5 rounded-xl p-3.5'
        >
          {props.videoPricing ? (
            <span className='text-muted-foreground text-xs font-medium'>
              {props.videoPricing.estimated
                ? t('Estimated per-second price')
                : t('Billed per second')}
            </span>
          ) : (
            <ModelBillingModeBadge model={props.model} appearance='caption' />
          )}
          {props.videoPricing && resolution ? (
            <VideoResolutionPrices
              {...props.videoPricing}
              selection={{ value: resolution, onChange: setChoice }}
            />
          ) : (
            <div className='grid grid-cols-[repeat(auto-fit,minmax(min(76px,100%),1fr))] gap-2 text-base'>
              {props.priceSummary}
            </div>
          )}
          {name === 'happywan' && resolution && (
            <label className='text-muted-foreground flex items-center justify-between gap-2 text-xs'>
              {t('Reference video length')}
              <select
                className='bg-background text-foreground h-8 rounded-lg border px-2 tabular-nums'
                value={inputSeconds}
                onChange={(event) =>
                  setInputSeconds(Number(event.target.value))
                }
              >
                <option value={0}>{t('No reference video')}</option>
                {Array.from({ length: 44 }, (_, i) => i + 2).map((seconds) => (
                  <option key={seconds} value={seconds}>
                    {seconds} {t('s')}
                  </option>
                ))}
              </select>
            </label>
          )}
          <CostExample
            referenceSeconds={name === 'happywan' ? inputSeconds : 0}
            quantity={props.quantity}
            model={props.model}
            resolution={resolution}
            dynamicSummary={props.dynamicSummary}
            priceOptions={props.priceOptions}
          />
        </div>
      </CardContent>
      <CardFooter className='flex flex-wrap items-center justify-between gap-2 border-0 bg-transparent px-5 pt-0 pb-5'>
        {name === 'happywan' && (
          <Button
            className='bg-violet-700 text-white hover:bg-violet-800'
            render={<Link to='/happywan' />}
          >
            {t('Open HappyWan studio')}
          </Button>
        )}
        <PromptExample
          key={props.guide.prompt}
          title={props.guide.title}
          prompt={props.guide.prompt}
        />
        <Button
          variant='ghost'
          className='h-9 gap-1.5'
          onClick={() => props.onClick(props.model.model_name)}
        >
          {t('Details')} <ChevronRight aria-hidden className='size-4' />
        </Button>
      </CardFooter>
    </Card>
  )
}
