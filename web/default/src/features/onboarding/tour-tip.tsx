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
import { Dialog } from '@base-ui/react/dialog'
import { ArrowLeft, ArrowRight, Compass } from 'lucide-react'
import { useId, useLayoutEffect, useRef, type ReactNode } from 'react'
import { createPortal } from 'react-dom'
import { useTranslation } from 'react-i18next'

import { Button } from '@/components/ui/button'

type TourTipProps = {
  step: number
  target: string
  title: string
  description: string
  onSkip: () => void
  busy?: boolean
  previous?: () => void
  next?: () => void
  action?: ReactNode
}

// Anchors live in different scroll containers, including a horizontally
// scrollable key table. The guide never triggers an action on their behalf.
export function TourTip(props: TourTipProps) {
  const { t } = useTranslation()
  const id = useId()
  const card = useRef<HTMLDivElement>(null)
  const outline = useRef<HTMLDivElement>(null)
  const hasAction = Boolean(props.action || props.next)
  const { busy, onSkip } = props

  useLayoutEffect(() => {
    const panel = card.current
    const ring = outline.current
    if (!panel || !ring) return
    let anchor: HTMLElement | undefined
    let frame = 0

    const position = () => {
      const width = panel.offsetWidth
      const height = panel.offsetHeight
      const maxTop = window.innerHeight - height - 12
      const maxLeft = window.innerWidth - width - 12
      const rect = anchor?.getBoundingClientRect()
      const visible =
        rect &&
        rect.bottom > 0 &&
        rect.top < window.innerHeight &&
        rect.width > 0
      ring.hidden = !visible
      let left = (window.innerWidth - width) / 2
      let top = maxTop
      if (visible) {
        const margin = 16
        const ringLeft = Math.max(4, rect.left - 4)
        const ringTop = Math.max(4, rect.top - 4)
        Object.assign(ring.style, {
          left: `${ringLeft}px`,
          top: `${ringTop}px`,
          width: `${Math.min(rect.right + 4, window.innerWidth - 4) - ringLeft}px`,
          height: `${Math.min(rect.bottom + 4, window.innerHeight - 4) - ringTop}px`,
        })
        left = rect.left + (rect.width - width) / 2
        if (rect.bottom + margin <= maxTop) {
          top = rect.bottom + margin
        } else if (rect.top - height - margin >= 12) {
          top = rect.top - height - margin
        } else if (rect.right + margin <= maxLeft) {
          left = rect.right + margin
          top = rect.top
        }
      }
      panel.style.left = `${Math.max(12, Math.min(maxLeft, left))}px`
      panel.style.top = `${Math.max(12, Math.min(maxTop, top))}px`
    }

    const resize = new ResizeObserver(position)
    resize.observe(panel)
    const findTarget = () => {
      const next = [
        ...document.querySelectorAll<HTMLElement>(props.target),
      ].find((el) => el.getClientRects().length > 0)
      if (next === anchor) return
      if (anchor) resize.unobserve(anchor)
      anchor = next
      if (anchor) {
        resize.observe(anchor)
        anchor.scrollIntoView({
          block:
            anchor.offsetHeight > window.innerHeight - panel.offsetHeight
              ? 'start'
              : 'nearest',
          inline: 'nearest',
        })
        if (!hasAction) anchor.focus({ preventScroll: true })
      }
      position()
    }
    const update = () => {
      cancelAnimationFrame(frame)
      frame = requestAnimationFrame(() => {
        findTarget()
        position()
      })
    }
    // Route chunks and key rows can mount after this panel.
    const observer = new MutationObserver(update)
    observer.observe(document.body, { childList: true, subtree: true })
    findTarget()
    position()
    if (hasAction) panel.focus({ preventScroll: true })
    window.addEventListener('resize', update)
    document.addEventListener('scroll', update, true)
    return () => {
      observer.disconnect()
      resize.disconnect()
      cancelAnimationFrame(frame)
      window.removeEventListener('resize', update)
      document.removeEventListener('scroll', update, true)
    }
  }, [props.target, hasAction])

  useLayoutEffect(() => {
    function onKey(event: KeyboardEvent) {
      if (event.key === 'Escape' && !event.defaultPrevented && !busy) {
        onSkip()
      }
    }
    document.addEventListener('keydown', onKey)
    return () => document.removeEventListener('keydown', onKey)
  }, [busy, onSkip])

  return createPortal(
    <div className='pointer-events-none fixed inset-0 z-45 overflow-hidden has-[div[hidden]]:bg-black/30'>
      <div
        ref={outline}
        hidden
        className='ring-primary absolute rounded-xl shadow-[0_0_0_150vmax_rgb(0_0_0/0.30)] ring-2'
      />
      <div
        ref={card}
        tabIndex={-1}
        role='dialog'
        aria-labelledby={id}
        aria-describedby={`${id}-details`}
        className='bg-popover text-popover-foreground pointer-events-auto absolute max-h-[calc(100dvh-1.5rem)] w-[min(23rem,calc(100vw-1.5rem))] overflow-auto rounded-2xl border p-4 shadow-xl outline-none'
      >
        <TourHeader step={props.step} />
        <div aria-live='polite'>
          <h3 id={id} className='mt-3 font-semibold'>
            {props.title}
          </h3>
          <p
            id={`${id}-details`}
            className='text-muted-foreground mt-1 text-sm leading-relaxed'
          >
            {props.description}
          </p>
        </div>
        <div className='mt-4 flex flex-wrap items-center gap-2'>
          <Button
            size='sm'
            variant='ghost'
            className='text-muted-foreground -ms-2 me-auto'
            onClick={props.onSkip}
            disabled={props.busy}
          >
            {t('Skip tour')}
          </Button>
          {props.previous && (
            <Button
              variant='outline'
              onClick={props.previous}
              disabled={props.busy}
            >
              <ArrowLeft data-icon='inline-start' aria-hidden='true' />
              {t('Previous step')}
            </Button>
          )}
          {props.action}
          {props.next && (
            <Button onClick={props.next} disabled={props.busy}>
              {t('Next')}
              <ArrowRight data-icon='inline-end' aria-hidden='true' />
            </Button>
          )}
        </div>
      </div>
    </div>,
    document.body
  )
}

function TourHeader({ step }: { step: number }) {
  const { t } = useTranslation()
  return (
    <>
      <div className='text-primary flex items-center gap-1.5 text-xs font-medium'>
        <Compass className='size-4' aria-hidden='true' />
        {t('Quick tour')}
        <span className='text-muted-foreground ms-auto tabular-nums'>
          {step} / 7
        </span>
      </div>
      <div
        className='bg-muted mt-2.5 h-1 overflow-hidden rounded-full'
        aria-hidden='true'
      >
        <div
          className='bg-primary h-full rounded-full motion-safe:transition-[width]'
          style={{ width: `${(step / 7) * 100}%` }}
        />
      </div>
    </>
  )
}

export function TourComplete({
  finish,
  busy,
}: {
  finish: () => void
  busy: boolean
}) {
  const { t } = useTranslation()
  return (
    <Dialog.Root open onOpenChange={(open) => !open && finish()}>
      <Dialog.Portal>
        <Dialog.Popup className='fixed inset-0 z-60 grid place-items-center bg-black/30 p-3 outline-none'>
          <div className='bg-popover text-popover-foreground w-full max-w-[23rem] rounded-2xl border p-4 shadow-xl'>
            <TourHeader step={7} />
            <Dialog.Title className='mt-3 font-semibold'>
              {t('Tour complete')}
            </Dialog.Title>
            <Dialog.Description className='text-muted-foreground mt-1 text-sm leading-relaxed'>
              {t(
                'Click anywhere to dismiss this message and continue setting up CC Switch.'
              )}
            </Dialog.Description>
          </div>
          <Dialog.Close
            aria-label={t('Close')}
            disabled={busy}
            className='absolute inset-0 cursor-pointer'
          />
        </Dialog.Popup>
      </Dialog.Portal>
    </Dialog.Root>
  )
}
