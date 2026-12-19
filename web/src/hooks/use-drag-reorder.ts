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
import {
  useEffect,
  useId,
  useLayoutEffect,
  useRef,
  useState,
  type CSSProperties,
  type KeyboardEvent,
  type PointerEvent,
} from 'react'
import { useTranslation } from 'react-i18next'

/**
 * `horizontal` suits chips that wrap onto several lines: the drop side is
 * read from the pointer's x position over the hovered item.
 */
export type ReorderAxis = 'horizontal' | 'vertical'

type DropSide = 'before' | 'after'

type DragView = {
  id: string
  dx: number
  dy: number
  target: { id: string; side: DropSide } | null
}

/** Pointer travel before a press on a handle becomes a drag. */
const DRAG_THRESHOLD_PX = 4

function moveItem(items: string[], from: number, to: number): string[] {
  const next = [...items]
  const [item] = next.splice(from, 1)
  next.splice(to, 0, item)
  return next
}

// Index the dragged item takes once dropped beside `targetId`.
function dropIndex(
  items: string[],
  id: string,
  targetId: string,
  side: DropSide
): number {
  const from = items.indexOf(id)
  let to = items.indexOf(targetId)
  if (from < to) to -= 1
  if (side === 'after') to += 1
  return to
}

/**
 * Reorders a list by dragging a handle with mouse, pen or touch, or by
 * pressing arrow keys (plus Home and End) on the focused handle. Unlike the
 * single-axis `Reorder` of motion, the drop target is hit-tested under the
 * pointer, so items may wrap onto several lines or be table rows.
 *
 * Spread `getItemProps` on each item element and `getHandleProps` on the
 * focusable handle inside it; render `announcement` in a polite live region.
 */
export function useDragReorder(props: {
  items: string[]
  axis: ReorderAxis
  onReorder: (items: string[]) => void
  /** Name of an item in announcements; defaults to the item itself. */
  getLabel?: (id: string) => string
  /**
   * Whether the dragged item moves with the pointer (default). Tall items
   * such as table rows read better left in place, marked by `data-dragging`.
   */
  followPointer?: boolean
}) {
  const { t } = useTranslation()
  const scope = useId()
  const [drag, setDrag] = useState<DragView | null>(null)
  const [announcement, setAnnouncement] = useState('')
  const latest = useRef(props)
  const handles = useRef(new Map<string, HTMLElement>())
  const pendingFocus = useRef<string | null>(null)
  const stopDrag = useRef<(() => void) | null>(null)

  useLayoutEffect(() => {
    latest.current = props
  })

  // Moving a keyed node in the DOM can drop its focus, so the moved handle
  // (or the item chosen with focusItem) is focused again after the render.
  useLayoutEffect(() => {
    if (!pendingFocus.current) return
    handles.current.get(pendingFocus.current)?.focus()
    pendingFocus.current = null
  }, [props.items])

  useEffect(() => () => stopDrag.current?.(), [])

  const commit = (next: string[], id: string) => {
    const current = latest.current
    current.onReorder(next)
    setAnnouncement(
      t('Moved {{item}} to position {{position}} of {{count}}', {
        item: current.getLabel?.(id) ?? id,
        position: next.indexOf(id) + 1,
        count: next.length,
      })
    )
  }

  const findItem = (x: number, y: number): HTMLElement | null => {
    let element = document.elementFromPoint?.(x, y) ?? null
    while (element) {
      if (element instanceof HTMLElement && element.dataset.reorderScope) {
        if (element.dataset.reorderScope === scope) return element
      }
      element = element.parentElement
    }
    return null
  }

  const startPointer = (event: PointerEvent<HTMLElement>, id: string) => {
    if (event.button !== 0 || !event.isPrimary) return
    stopDrag.current?.()
    const startX = event.clientX
    const startY = event.clientY
    const body = document.body.style
    const previousBody = { userSelect: body.userSelect, cursor: body.cursor }
    let view: DragView | null = null

    const onMove = (move: globalThis.PointerEvent) => {
      if (move.pointerId !== event.pointerId) return
      const dx = move.clientX - startX
      const dy = move.clientY - startY
      if (!view && Math.hypot(dx, dy) < DRAG_THRESHOLD_PX) return
      if (!view) {
        body.userSelect = 'none'
        body.cursor = 'grabbing'
      }
      let target = view?.target ?? null
      const element = findItem(move.clientX, move.clientY)
      const targetId = element?.dataset.reorderId
      if (element && targetId && targetId !== id) {
        const rect = element.getBoundingClientRect()
        const before =
          latest.current.axis === 'horizontal'
            ? move.clientX < rect.left + rect.width / 2
            : move.clientY < rect.top + rect.height / 2
        const side = before ? 'before' : 'after'
        const items = latest.current.items
        const moves = dropIndex(items, id, targetId, side) !== items.indexOf(id)
        target = moves ? { id: targetId, side } : null
      }
      view = { id, dx, dy, target }
      setDrag(view)
    }

    const finish = (drop: boolean) => {
      window.removeEventListener('pointermove', onMove)
      window.removeEventListener('pointerup', onUp)
      window.removeEventListener('pointercancel', onCancel)
      window.removeEventListener('keydown', onKeyDown, true)
      stopDrag.current = null
      body.userSelect = previousBody.userSelect
      body.cursor = previousBody.cursor
      const target = view?.target
      view = null
      setDrag(null)
      if (!drop || !target) return
      const items = latest.current.items
      if (!items.includes(id) || !items.includes(target.id)) return
      const to = dropIndex(items, id, target.id, target.side)
      commit(moveItem(items, items.indexOf(id), to), id)
    }
    const onUp = (up: globalThis.PointerEvent) => {
      if (up.pointerId === event.pointerId) finish(true)
    }
    const onCancel = (cancel: globalThis.PointerEvent) => {
      if (cancel.pointerId === event.pointerId) finish(false)
    }
    const onKeyDown = (key: globalThis.KeyboardEvent) => {
      if (key.key !== 'Escape' || !view) return
      key.preventDefault()
      key.stopPropagation()
      finish(false)
    }

    window.addEventListener('pointermove', onMove)
    window.addEventListener('pointerup', onUp)
    window.addEventListener('pointercancel', onCancel)
    window.addEventListener('keydown', onKeyDown, true)
    stopDrag.current = () => finish(false)
  }

  const moveWithKey = (event: KeyboardEvent<HTMLElement>, id: string) => {
    const items = latest.current.items
    const from = items.indexOf(id)
    if (from < 0) return
    const horizontal = latest.current.axis === 'horizontal'
    let to = from
    if (event.key === 'ArrowUp' || (horizontal && event.key === 'ArrowLeft')) {
      to = from - 1
    } else if (
      event.key === 'ArrowDown' ||
      (horizontal && event.key === 'ArrowRight')
    ) {
      to = from + 1
    } else if (event.key === 'Home') {
      to = 0
    } else if (event.key === 'End') {
      to = items.length - 1
    } else {
      return
    }
    event.preventDefault()
    if (to < 0 || to >= items.length || to === from) return
    pendingFocus.current = id
    commit(moveItem(items, from, to), id)
  }

  return {
    draggingId: drag?.id ?? null,
    announcement,
    /** Focuses the handle of `id` after the next change of `items`. */
    focusItemAfterChange: (id: string | null) => {
      pendingFocus.current = id
    },
    getItemProps: (id: string) => {
      const dragging = drag?.id === id
      const floats = dragging && props.followPointer !== false
      const style: CSSProperties | undefined = floats
        ? {
            transform: `translate(${drag.dx}px, ${drag.dy}px)`,
            pointerEvents: 'none',
            position: 'relative',
            zIndex: 10,
          }
        : undefined
      return {
        'data-reorder-scope': scope,
        'data-reorder-id': id,
        'data-dragging': dragging ? 'true' : undefined,
        'data-drop': drag?.target?.id === id ? drag.target.side : undefined,
        style,
      }
    },
    getHandleProps: (id: string) => ({
      ref: (element: HTMLElement | null) => {
        if (element) handles.current.set(id, element)
        else handles.current.delete(id)
      },
      onPointerDown: (event: PointerEvent<HTMLElement>) =>
        startPointer(event, id),
      onKeyDown: (event: KeyboardEvent<HTMLElement>) => moveWithKey(event, id),
    }),
  }
}
