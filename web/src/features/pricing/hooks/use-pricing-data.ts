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
import { useMemo } from 'react'

import {
  getModelEndpointTypes,
  MODEL_API_ENDPOINTS,
} from '@/features/gmvupup/model-api'
import { getCurrencyLabel } from '@/lib/currency'
import { requireServerSuccess } from '@/lib/server-error-message'
import { statusQueryOptions } from '@/lib/status-query'
import { useSystemConfigStore } from '@/stores/system-config-store'

import { getPricing } from '../api'

export function usePricingData(enabled = true) {
  // Wait for the shared status query, not the possibly stale localStorage
  // placeholder, before displaying monetary values.
  const statusQuery = useQuery(statusQueryOptions)
  const status = statusQuery.data
  useSystemConfigStore((state) => state.config.currency)

  const {
    data,
    isLoading,
    error,
    refetch: refetchPricing,
  } = useQuery({
    queryKey: ['pricing'],
    queryFn: async () => requireServerSuccess(await getPricing()),
    staleTime: 5 * 60 * 1000,
    enabled,
  })

  // Ensure rates never reach zero to prevent division errors
  const priceRate = useMemo(
    () => Math.max((status?.price as number) ?? 1, 0.001),
    [status?.price]
  )
  const usdExchangeRate = useMemo(
    () => Math.max((status?.usd_exchange_rate as number) ?? priceRate, 0.001),
    [status?.usd_exchange_rate, priceRate]
  )

  const models = useMemo(() => {
    if (!data?.data || !data?.vendors) return []

    const vendorMap = new Map(data.vendors.map((v) => [v.id, v]))

    return data.data.map((model) => {
      const vendor = model.vendor_id
        ? vendorMap.get(model.vendor_id)
        : undefined
      const endpoints = getModelEndpointTypes(model)
      return {
        ...model,
        key: model.model_name,
        supported_endpoint_types: endpoints,
        vendor_name: vendor?.name,
        vendor_icon: vendor?.icon,
        vendor_description: vendor?.description,
        group_ratio: data.group_ratio,
      }
    })
  }, [data])

  return {
    models,
    vendors: data?.vendors ?? [],
    groupRatio: data?.group_ratio ?? {},
    usableGroup: data?.usable_group ?? {},
    endpointMap: { ...data?.supported_endpoint, ...MODEL_API_ENDPOINTS },
    autoGroups: data?.auto_groups ?? [],
    modelOrder: data?.model_order,
    isLoading: isLoading || statusQuery.isLoading,
    error: error || statusQuery.error,
    refetch: () => Promise.all([refetchPricing(), statusQuery.refetch()]),
    currencyLabel: status ? getCurrencyLabel() : null,
    priceRate,
    usdExchangeRate,
  }
}
