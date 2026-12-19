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
import { getLobeIcon, isLobeIconKey } from '@/lib/lobe-icon'

import { ReactIconByName } from './react-icon-by-name'

/**
 * Renders an icon key that is either a LobeHub key (`OpenAI`,
 * `Claude.Color`) or a react-icons component name (`SiOpenai`). LobeHub keys
 * win, so keys saved before react-icons were accepted look the same; any
 * other key gets the LobeHub placeholder.
 */
export function IconByKey(props: {
  iconKey: string | null | undefined
  size: number
}) {
  const iconKey = props.iconKey?.trim() ?? ''
  const lobeIcon = getLobeIcon(iconKey, props.size)
  if (!iconKey || isLobeIconKey(iconKey)) return lobeIcon
  return (
    <ReactIconByName
      name={iconKey}
      size={props.size}
      aria-hidden='true'
      fallback={lobeIcon}
    />
  )
}
