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
 * Color and slot of each line the diagram can carry. Slots count away from
 * the page content, so the line that turns into the first row is the nearest
 * one and no two lines ever cross.
 */
export const LINE_CLASSES = [
  '[--line:var(--p3-line-1)] [--slot:0]',
  '[--line:var(--p3-line-2)] [--slot:1]',
  '[--line:var(--p3-line-3)] [--slot:2]',
  '[--line:var(--p3-line-4)] [--slot:3]',
  '[--line:var(--p3-line-5)] [--slot:4]',
  '[--line:var(--p3-line-6)] [--slot:5]',
] as const

/** Vendors past this count are summed up in words instead of drawn. */
export const MAX_LINES = LINE_CLASSES.length

/** A vertical stretch of a line in its slot; the caller sets top and bottom. */
export const TRACK_CLASS =
  'absolute left-[calc(var(--p3-x)_-_var(--slot)_*_var(--p3-pitch))] w-(--p3-track) bg-(--line)'

/** The ring a line wears at each of its stops. */
export const STOP_CLASS =
  'bg-background relative block size-[calc(var(--p3-track)_+_8px)] rounded-full border-[length:var(--p3-track)] border-[color:var(--line)]'

/**
 * How long the entrance takes to bring the request down to the endpoint. No
 * line is drawn leaving the endpoint before that.
 */
export const ARRIVAL_MS = 850
