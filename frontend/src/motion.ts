import { useLayoutEffect } from 'react'
import type { DependencyList, RefObject } from 'react'
import { gsap } from 'gsap'
import { ScrollTrigger } from 'gsap/ScrollTrigger'

gsap.registerPlugin(ScrollTrigger)

// Web fonts change text height after first paint; recalculate scroll positions once they load.
document.fonts?.ready.then(() => ScrollTrigger.refresh())

/**
 * Runs GSAP animations scoped to an element, only for visitors who have not asked their system to
 * reduce motion. Everything is reverted (back to the static layout) on unmount or when deps change.
 */
export function useMotion(scope: RefObject<HTMLElement | null>, setup: (root: HTMLElement) => void, deps: DependencyList) {
  useLayoutEffect(() => {
    const root = scope.current
    if (!root) return
    const media = gsap.matchMedia(root)
    media.add('(prefers-reduced-motion: no-preference)', () => setup(root))
    return () => media.revert()
  }, deps) // the caller lists what should replay the animation
}

/** Fades and lifts elements into place as they scroll into view, in small staggered groups. */
export function revealOnScroll(selector: string, root: HTMLElement) {
  const targets = gsap.utils.toArray<HTMLElement>(selector, root)
  if (!targets.length) return
  gsap.set(targets, { opacity: 0, y: 32 })
  ScrollTrigger.batch(targets, {
    start: 'top 90%',
    once: true,
    onEnter: batch => gsap.to(batch, { opacity: 1, y: 0, duration: 0.8, ease: 'power3.out', stagger: 0.09 }),
  })
}

export { gsap }
