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
import { OTHERS_SERIES_COLOUR } from '../constants'
import { OTHERS_SERIES } from './history'

/** Stable colour palette for vendors, used in both the share chart and the
 * share bars of the vendor table. Falls back to a neutral palette for
 * unknown vendors so that future additions still render. */
const VENDOR_COLOURS: Record<string, string> = {
  OpenAI: '#10a37f',
  Anthropic: '#d97757',
  Google: '#4285f4',
  DeepSeek: '#7c5cff',
  Alibaba: '#ff9900',
  xAI: '#1f2937',
  Meta: '#1877f2',
  Moonshot: '#ec4899',
  Zhipu: '#06b6d4',
  Mistral: '#ff7000',
  ByteDance: '#3b82f6',
  Tencent: '#22c55e',
  MiniMax: '#a855f7',
  Cohere: '#fb923c',
  Baidu: '#ef4444',
}

/** Brand colours too dark to see on the dark card, with their dark-surface
 * replacements. */
const DARK_VENDOR_COLOURS: Record<string, string> = {
  xAI: '#e5e7eb',
}

const FALLBACK_PALETTE = [
  '#0ea5e9',
  '#22c55e',
  '#a855f7',
  '#f97316',
  '#14b8a6',
  '#eab308',
  '#ec4899',
  '#84cc16',
  '#6366f1',
  '#10b981',
  '#f43f5e',
  '#0891b2',
  '#94a3b8',
]

/**
 * Colour of every named vendor for the given surface: its brand colour, the
 * neutral one for the summed series, or the next fallback for a vendor the
 * palette does not know.
 */
export function buildVendorColourMap(
  names: string[],
  theme: 'light' | 'dark'
): Record<string, string> {
  const result: Record<string, string> = {}
  let fallbackIdx = 0
  for (const name of names) {
    if (name === OTHERS_SERIES) {
      result[name] = OTHERS_SERIES_COLOUR[theme]
    } else if (theme === 'dark' && DARK_VENDOR_COLOURS[name]) {
      result[name] = DARK_VENDOR_COLOURS[name]
    } else if (VENDOR_COLOURS[name]) {
      result[name] = VENDOR_COLOURS[name]
    } else {
      result[name] = FALLBACK_PALETTE[fallbackIdx % FALLBACK_PALETTE.length]
      fallbackIdx += 1
    }
  }
  return result
}
