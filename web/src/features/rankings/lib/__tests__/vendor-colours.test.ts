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
import { describe, expect, it } from 'vitest'

import { buildVendorColourMap } from '../vendor-colours'

describe('buildVendorColourMap', () => {
  it('swaps the near-black xAI colour for a light one on the dark surface', () => {
    const light = buildVendorColourMap(['OpenAI', 'xAI'], 'light')
    const dark = buildVendorColourMap(['OpenAI', 'xAI'], 'dark')

    expect(light.xAI).toBe('#1f2937')
    expect(dark.xAI).toBe('#e5e7eb')
    expect(dark.OpenAI).toBe(light.OpenAI)
  })

  it('gives the summed series the neutral colour of each surface', () => {
    expect(buildVendorColourMap(['Others'], 'light').Others).toBe('#b4b3ab')
    expect(buildVendorColourMap(['Others'], 'dark').Others).toBe('#62615c')
  })

  it('gives vendors without a brand colour distinct fallback colours', () => {
    const colours = buildVendorColourMap(['Acme', 'Globex'], 'light')

    expect(colours.Acme).not.toBe(colours.Globex)
  })
})
