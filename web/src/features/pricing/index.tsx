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
import { ArrowUpRight, BookOpen, Check } from 'lucide-react'
import { useCallback, useMemo, useState } from 'react'
import { useTranslation } from 'react-i18next'

import { ErrorState as PricingErrorState } from '@/components/error-state'
import { PublicLayout } from '@/components/layout'
import { PageTransition } from '@/components/page-transition'
import { Button } from '@/components/ui/button'
import { ToggleGroup, ToggleGroupItem } from '@/components/ui/toggle-group'
import { cn } from '@/lib/utils'

import {
  LoadingSkeleton,
  EmptyState,
  SearchBar,
  PricingTable,
  PricingToolbar,
  ModelCardGrid,
  ModelDetailsDrawer,
} from './components'
import { EXCLUDED_GROUPS, VIEW_MODES } from './constants'
import { useFilters } from './hooks/use-filters'
import { usePricingData } from './hooks/use-pricing-data'

const creativeTasks = [
  {
    category: 'image',
    title: 'Make product images',
    description: 'Listing images and posters',
    background: 'bg-[#fae6c8]',
  },
  {
    category: 'video',
    title: 'Short product videos',
    description: 'Demos and short ads',
    background: 'bg-[#e2dcf9]',
  },
  {
    category: 'text',
    title: 'Marketing copy',
    description: 'Titles, benefits and scripts',
    background: 'bg-[#e2ecdd]',
  },
] as const

export function Pricing() {
  const { t } = useTranslation()
  const [budget, setBudget] = useState({ image: 10, video: 10 })
  const [selectedModelName, setSelectedModelName] = useState<string | null>(
    null
  )

  const {
    models,
    vendors,
    groupRatio,
    usableGroup,
    endpointMap,
    autoGroups,
    modelOrder,
    isLoading,
    error,
    refetch,
    priceRate,
    usdExchangeRate,
  } = usePricingData()

  const {
    category,
    setCategory,
    searchInput,
    sortBy,
    vendorFilter,
    groupFilter,
    quotaTypeFilter,
    endpointTypeFilter,
    tagFilter,
    tokenUnit,
    viewMode,
    showRechargePrice,
    setSearchInput,
    setSortBy,
    setVendorFilter,
    setGroupFilter,
    setQuotaTypeFilter,
    setEndpointTypeFilter,
    setTagFilter,
    setTokenUnit,
    setViewMode,
    setShowRechargePrice,
    customerModels,
    filteredModels,
    hasActiveFilters,
    activeFilterCount,
    availableTags,
    clearFilters,
    clearSearch,
  } = useFilters(models || [], modelOrder)

  const handleModelClick = useCallback((modelName: string) => {
    setSelectedModelName(modelName)
  }, [])

  const selectedModel = useMemo(
    () =>
      selectedModelName
        ? (models || []).find(
            (model) => model.model_name === selectedModelName
          ) || null
        : null,
    [models, selectedModelName]
  )

  const availableGroups = useMemo(
    () =>
      Object.keys(usableGroup || {}).filter(
        (g) => !EXCLUDED_GROUPS.includes(g)
      ),
    [usableGroup]
  )

  const handleClearAll = useCallback(() => {
    setCategory(undefined)
    clearFilters()
    clearSearch()
  }, [setCategory, clearFilters, clearSearch])

  const renderPricingContent = () => {
    if (filteredModels.length === 0) {
      return (
        <EmptyState
          searchQuery={searchInput}
          hasActiveFilters={hasActiveFilters || category !== undefined}
          onClearFilters={handleClearAll}
        />
      )
    }

    if (viewMode === VIEW_MODES.CARD) {
      return (
        <ModelCardGrid
          models={filteredModels}
          quantity={
            category === 'video' || category === 'image' ? budget[category] : 10
          }
          onModelClick={handleModelClick}
          priceRate={priceRate}
          usdExchangeRate={usdExchangeRate}
          tokenUnit={tokenUnit}
          showRechargePrice={showRechargePrice}
          selectedGroup={groupFilter}
        />
      )
    }

    return (
      <PricingTable
        models={filteredModels}
        priceRate={priceRate}
        usdExchangeRate={usdExchangeRate}
        tokenUnit={tokenUnit}
        showRechargePrice={showRechargePrice}
        selectedGroup={groupFilter}
        onModelClick={handleModelClick}
      />
    )
  }

  if (isLoading) {
    return (
      <PublicLayout showMainContainer={false}>
        <div className='mx-auto w-full max-w-[1440px] px-4 pt-16 pb-8 sm:px-6 sm:pt-20 sm:pb-10 xl:px-8'>
          <LoadingSkeleton viewMode={viewMode} />
        </div>
      </PublicLayout>
    )
  }

  if (error) {
    return (
      <PublicLayout showMainContainer={false}>
        <main className='mx-auto w-full max-w-3xl px-3 pt-20'>
          <PricingErrorState
            title={t('Could not load the model catalog')}
            onRetry={() => void refetch()}
          />
        </main>
      </PublicLayout>
    )
  }

  return (
    <PublicLayout showMainContainer={false}>
      <PageTransition className='mx-auto w-full max-w-[1344px] px-4 pt-20 pb-12 sm:px-6 sm:pt-24 xl:px-8'>
        <header className='mb-5 flex flex-wrap items-center gap-3 sm:mb-6 sm:gap-5'>
          <h1 className='text-[26px] leading-tight font-bold tracking-tight sm:text-[32px]'>
            {t('Model Square')}
          </h1>
          <SearchBar
            value={searchInput}
            onChange={setSearchInput}
            onClear={clearSearch}
            placeholder={t('Search by model name or use case')}
            className='order-last w-full sm:order-none sm:ms-auto sm:w-[min(40%,380px)]'
          />
          <Link
            to='/docs'
            className='text-foreground/80 focus-visible:ring-ring bg-background hover:bg-muted ms-auto inline-flex items-center gap-2 rounded-lg border px-3 py-2 text-sm font-medium focus-visible:ring-2 focus-visible:outline-none sm:ms-0'
          >
            <BookOpen aria-hidden='true' className='size-4' />
            {t('Read the integration guide')}
          </Link>
        </header>

        <section
          aria-label={t('What are you making?')}
          className='grid grid-cols-3 gap-2.5 sm:gap-4'
        >
          {creativeTasks.map((task) => {
            const active = category === task.category
            return (
              <Button
                key={task.category}
                type='button'
                variant='ghost'
                aria-pressed={active}
                onClick={() => setCategory(active ? undefined : task.category)}
                className={cn(
                  'group/task relative isolate h-auto min-w-0 flex-col justify-end gap-0 overflow-hidden rounded-2xl border-0 px-1 pt-20 pb-2.5 text-center whitespace-normal text-[#191820] shadow-none transition-shadow hover:text-[#191820] sm:aspect-[2.45] sm:min-h-[130px] sm:items-start sm:justify-center sm:px-5 sm:py-4 sm:text-start lg:px-6',
                  task.background,
                  active
                    ? 'ring-2 ring-violet-600 ring-offset-2 ring-offset-background dark:ring-violet-300'
                    : 'hover:shadow-md'
                )}
              >
                <img
                  src={`/gmvupup/catalog-${task.category}.jpg`}
                  alt=''
                  width={1000}
                  height={400}
                  className='absolute inset-x-0 top-0 -z-10 h-20 w-full [mask-image:linear-gradient(black_85%,transparent)] object-cover object-[97%_50%] motion-safe:transition-transform motion-safe:duration-500 motion-safe:group-hover/task:scale-[1.035] sm:h-full sm:[mask-image:none] sm:object-[44%_50%]'
                />
                <span className='text-[13px] leading-snug font-bold tracking-tight sm:max-w-[54%] sm:text-lg lg:text-[22px]'>
                  {t(task.title)}
                </span>
                <span className='mt-1.5 hidden max-w-[55%] text-[13px] leading-5 font-normal text-black/70 lg:block'>
                  {t(task.description)}
                </span>
                <span
                  className={cn(
                    'mt-4 hidden size-7 items-center justify-center rounded-full bg-white/80 sm:inline-flex',
                    active &&
                      'absolute top-1.5 right-1.5 mt-0 inline-flex size-5 bg-violet-700 text-white sm:static sm:mt-4 sm:size-7'
                  )}
                >
                  {active ? (
                    <Check className='size-3.5' aria-hidden />
                  ) : (
                    <ArrowUpRight className='size-4' aria-hidden />
                  )}
                </span>
              </Button>
            )
          })}
        </section>
        <main className='mt-6 min-w-0 space-y-4 sm:mt-8 sm:space-y-5'>
          <div className='flex flex-wrap items-center justify-between gap-x-3 gap-y-2'>
            <div className='flex items-center gap-2.5'>
              <h2 className='text-lg font-semibold tracking-tight sm:text-xl'>
                {t(
                  creativeTasks.find((task) => task.category === category)
                    ?.title ?? 'All models'
                )}
              </h2>
              <span
                className='text-muted-foreground text-sm tabular-nums'
                aria-live='polite'
              >
                {filteredModels.length}
              </span>
              {category && (
                <Button
                  type='button'
                  variant='link'
                  size='sm'
                  className='h-8 px-1 text-violet-700 dark:text-violet-300'
                  onClick={() => setCategory(undefined)}
                >
                  {t('All models')}
                </Button>
              )}
            </div>
            <PricingToolbar
              showTokenUnit={category !== 'image' && category !== 'video'}
              sortBy={sortBy}
              onSortChange={setSortBy}
              tokenUnit={tokenUnit}
              onTokenUnitChange={setTokenUnit}
              showRechargePrice={showRechargePrice}
              onRechargePriceChange={setShowRechargePrice}
              viewMode={viewMode}
              onViewModeChange={setViewMode}
              quotaTypeFilter={quotaTypeFilter}
              endpointTypeFilter={endpointTypeFilter}
              vendorFilter={vendorFilter}
              groupFilter={groupFilter}
              tagFilter={tagFilter}
              onQuotaTypeChange={setQuotaTypeFilter}
              onEndpointTypeChange={setEndpointTypeFilter}
              onVendorChange={setVendorFilter}
              onGroupChange={setGroupFilter}
              onTagChange={setTagFilter}
              vendors={vendors || []}
              groups={availableGroups}
              groupRatios={groupRatio}
              tags={availableTags}
              models={customerModels}
              hasActiveFilters={hasActiveFilters}
              activeFilterCount={activeFilterCount}
              onClearFilters={clearFilters}
            />
          </div>
          {(category === 'video' || category === 'image') &&
            viewMode === VIEW_MODES.CARD &&
            filteredModels.length > 0 && (
              <div className='flex flex-wrap items-center gap-3 text-sm'>
                <span className='font-medium'>{t('Estimated cost')}</span>
                <ToggleGroup
                  aria-label={t('Estimated cost')}
                  variant='outline'
                  value={[String(budget[category])]}
                  onValueChange={(values) => {
                    if (values.length > 0) {
                      setBudget((previous) => ({
                        ...previous,
                        [category]: Number(values[0]),
                      }))
                    }
                  }}
                >
                  {(category === 'video' ? [5, 10, 15] : [1, 10, 100]).map(
                    (amount) => (
                      <ToggleGroupItem
                        key={amount}
                        value={String(amount)}
                        className='min-w-16 px-3 aria-pressed:bg-violet-100 aria-pressed:text-violet-900 dark:aria-pressed:bg-violet-900 dark:aria-pressed:text-violet-100'
                      >
                        {category === 'video' &&
                          t('{{amount}} seconds', { amount })}
                        {category === 'image' &&
                          (amount === 1
                            ? t('1 image')
                            : t('{{amount}} images', { amount }))}
                      </ToggleGroupItem>
                    )
                  )}
                </ToggleGroup>
              </div>
            )}
          {renderPricingContent()}
        </main>

        {selectedModel && (
          <ModelDetailsDrawer
            open={Boolean(selectedModel)}
            onOpenChange={(open) => {
              if (!open) setSelectedModelName(null)
            }}
            model={selectedModel}
            groupRatio={groupRatio || {}}
            usableGroup={usableGroup || {}}
            endpointMap={
              (endpointMap as Record<
                string,
                { path?: string; method?: string }
              >) || {}
            }
            autoGroups={autoGroups || []}
            priceRate={priceRate ?? 1}
            usdExchangeRate={usdExchangeRate ?? 1}
            tokenUnit={tokenUnit}
            showRechargePrice={showRechargePrice}
          />
        )}
      </PageTransition>
    </PublicLayout>
  )
}
