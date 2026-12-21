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
import { ArrowUpRight, Clapperboard, Image, Type } from 'lucide-react'
import { useCallback, useMemo, useState } from 'react'
import { useTranslation } from 'react-i18next'

import { ErrorState as PricingErrorState } from '@/components/error-state'
import { PublicLayout } from '@/components/layout'
import { PageTransition } from '@/components/page-transition'
import { Button } from '@/components/ui/button'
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
    icon: Image,
    title: 'Make product images',
    description: 'Main images, scenes and product details',
    iconClass:
      'bg-violet-100 text-violet-800 dark:bg-violet-500/20 dark:text-violet-200',
  },
  {
    category: 'video',
    icon: Clapperboard,
    title: 'Short product videos',
    description: 'Product demos, try-ons and social clips',
    iconClass:
      'bg-orange-100 text-orange-900 dark:bg-orange-500/20 dark:text-orange-200',
  },
  {
    category: 'text',
    icon: Type,
    title: 'Marketing copy',
    description: 'Product titles, selling points and scripts',
    iconClass:
      'bg-emerald-100 text-emerald-900 dark:bg-emerald-500/20 dark:text-emerald-200',
  },
] as const

export function Pricing() {
  const { t } = useTranslation()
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
    currencyLabel,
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
      <PageTransition className='mx-auto w-full max-w-[1440px] px-4 pt-20 pb-10 sm:px-6 sm:pt-24 xl:px-8'>
        <header className='relative isolate overflow-hidden rounded-2xl border border-violet-200/80 bg-[#f4f0fb] dark:border-violet-400/25 dark:bg-[#21192f]'>
          <div className='relative z-10 px-5 py-6 sm:px-8 sm:py-8 md:max-w-[68%]'>
            <h1 className='text-foreground text-3xl leading-tight font-semibold tracking-tight sm:text-4xl'>
              {t('Model Square')}
            </h1>
            <p className='text-foreground/75 mt-2 max-w-xl text-sm leading-relaxed sm:text-base'>
              {t(
                'Find the right model for your product images, short videos and marketing copy.'
              )}
            </p>
            <Link
              to='/docs'
              className='focus-visible:ring-ring mt-3 inline-flex items-center gap-1.5 rounded-sm text-sm font-medium text-violet-800 underline-offset-4 hover:underline focus-visible:ring-2 focus-visible:outline-none dark:text-violet-200'
            >
              {t('Read the integration guide')}
              <ArrowUpRight aria-hidden='true' className='size-3.5' />
            </Link>
          </div>
          <div
            aria-hidden='true'
            className='pointer-events-none absolute inset-y-0 right-0 hidden w-[37%] md:block'
          >
            <img
              src='/gmvupup/creative-sneaker.webp'
              alt=''
              width={1254}
              height={1254}
              className='size-full [mask-image:linear-gradient(to_right,transparent,black_25%)] object-cover object-[50%_46%]'
            />
          </div>
        </header>

        <section
          aria-labelledby='creative-task-title'
          className='mt-5 space-y-2.5 sm:mt-7'
        >
          <h2 id='creative-task-title' className='text-base font-semibold'>
            {t('What are you making?')}
          </h2>
          <div className='grid grid-cols-3 gap-2 sm:gap-3'>
            {creativeTasks.map((task) => {
              const Icon = task.icon
              const active = category === task.category
              return (
                <button
                  key={task.category}
                  type='button'
                  aria-pressed={active}
                  onClick={() =>
                    setCategory(active ? undefined : task.category)
                  }
                  className={cn(
                    'focus-visible:ring-ring flex min-w-0 flex-col items-start gap-2 rounded-xl border p-2.5 text-start transition-colors focus-visible:ring-2 focus-visible:outline-none sm:flex-row sm:items-center sm:gap-3 sm:p-4',
                    active
                      ? 'border-violet-500 bg-violet-50 dark:border-violet-400 dark:bg-violet-400/15'
                      : 'bg-card hover:bg-muted/60'
                  )}
                >
                  <span
                    className={cn(
                      'flex size-8 shrink-0 items-center justify-center rounded-lg sm:size-10',
                      task.iconClass
                    )}
                  >
                    <Icon
                      aria-hidden='true'
                      className='size-[17px] sm:size-5'
                    />
                  </span>
                  <span className='min-w-0'>
                    <span className='block text-xs leading-tight font-semibold break-words sm:text-sm'>
                      {t(task.title)}
                    </span>
                    <span className='text-muted-foreground mt-1 hidden text-xs leading-5 sm:block'>
                      {t(task.description)}
                    </span>
                  </span>
                </button>
              )
            })}
          </div>
        </section>

        <main className='mt-6 min-w-0 space-y-3 sm:mt-8 sm:space-y-4'>
          <div className='flex flex-wrap items-center gap-x-3 gap-y-1'>
            <h2 className='text-xl font-semibold tracking-tight'>
              {t(
                creativeTasks.find((task) => task.category === category)
                  ?.title ?? 'All models'
              )}
            </h2>
            {category && (
              <Button
                type='button'
                variant='ghost'
                size='sm'
                onClick={() => setCategory(undefined)}
              >
                {t('All models')}
              </Button>
            )}
            <p className='text-muted-foreground text-xs sm:ms-auto'>
              {t('All prices are in {{currency}}.', {
                currency:
                  currencyLabel === 'CNY'
                    ? t('Chinese yuan (CNY/RMB)')
                    : currencyLabel,
              })}
            </p>
          </div>
          <SearchBar
            value={searchInput}
            onChange={setSearchInput}
            onClear={clearSearch}
            placeholder={t('Search by model name or use case')}
            className='max-w-2xl'
          />
          <PricingToolbar
            filteredCount={filteredModels.length}
            showTokenUnit={category !== 'image' && category !== 'video'}
            totalCount={customerModels.length}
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
