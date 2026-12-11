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

import { requireServerSuccess } from '@/lib/server-error-message'

import { getEnabledModels } from '../api'

const EMPTY_MODELS: string[] = []

/**
 * The enabled models of the groups a group reference channel references,
 * which it serves when its own model list is empty.
 */
export function useReferencedGroupModels(
  groups: string[] | undefined,
  enabled: boolean
): string[] {
  const referencedGroupsKey = useMemo(
    () => [...(groups ?? [])].sort(),
    [groups]
  )
  const query = useQuery({
    queryKey: ['channel', 'reference-group-models', referencedGroupsKey],
    queryFn: async () => {
      const lists = await Promise.all(
        referencedGroupsKey.map(
          async (group) =>
            requireServerSuccess(await getEnabledModels(group)).data ?? []
        )
      )
      return [...new Set(lists.flat())]
    },
    enabled: enabled && referencedGroupsKey.length > 0,
  })
  if (referencedGroupsKey.length === 0) return EMPTY_MODELS
  return query.data ?? EMPTY_MODELS
}
