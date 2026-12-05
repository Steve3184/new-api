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
/**
 * Names the series of the chart above it. Drawn as plain text below the plot
 * rather than by the chart library, whose legend pages on narrow screens and
 * takes its height out of the plot.
 */
export function ChartLegend(props: {
  items: { name: string; colour: string }[]
}) {
  return (
    <ul className='text-muted-foreground mt-3 flex flex-wrap gap-x-4 gap-y-1.5 text-xs'>
      {props.items.map((item) => (
        <li key={item.name} className='flex min-w-0 items-center gap-1.5'>
          <span
            aria-hidden='true'
            className='size-2.5 shrink-0 rounded-[3px]'
            style={{ backgroundColor: item.colour }}
          />
          <span className='truncate'>{item.name}</span>
        </li>
      ))}
    </ul>
  )
}
