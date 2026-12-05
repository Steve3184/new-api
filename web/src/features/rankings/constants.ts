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
/** Models the usage chart draws as their own series; the rest are summed. */
export const CHARTED_MODEL_COUNT = 6

/**
 * Series colours of the usage chart in stack order, for light and dark
 * surfaces. Neighbours in this order stay apart under colour-vision
 * deficiency and clear the card surfaces, so keep the order when editing.
 */
export const MODEL_SERIES_COLOURS = {
  light: ['#2a78d6', '#eb6834', '#1baf7a', '#eda100', '#e87ba4', '#008300'],
  dark: ['#3987e5', '#d95926', '#199e70', '#c98500', '#d55181', '#0ca30c'],
}

/** Colour of the summed "Others" series and of anything a chart leaves out. */
export const OTHERS_SERIES_COLOUR = { light: '#b4b3ab', dark: '#62615c' }

// Ranked tables: rank, name, share bar, tokens and change in one line from
// `sm` up. On small screens the bar moves under the name and the change under
// the tokens.
export const RANKED_GRID_CLASS =
  'grid grid-cols-[auto_minmax(0,1fr)_auto] gap-x-3 sm:grid-cols-[auto_minmax(0,1.3fr)_minmax(0,1fr)_auto_auto] sm:gap-x-5'
export const RANKED_ROW_CLASS =
  'col-span-full grid grid-cols-subgrid items-center'
