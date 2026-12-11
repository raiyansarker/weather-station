import type { Variants } from 'framer-motion'

export const EASE = [0.22, 1, 0.36, 1] as const

/** Screens slide in from the side the tab bar says you moved towards. */
export function pageMotion(direction: number, reduce: boolean | null) {
  if (reduce) {
    return {
      initial: { opacity: 0 },
      animate: { opacity: 1, transition: { duration: 0.18 } },
      exit: { opacity: 0, transition: { duration: 0.12 } },
    }
  }
  return {
    initial: { opacity: 0, x: direction * 26 },
    animate: { opacity: 1, x: 0, transition: { duration: 0.34, ease: EASE } },
    exit: { opacity: 0, x: direction * -18, transition: { duration: 0.2, ease: EASE } },
  }
}

/** Children of a screen arrive one after another. */
export const stagger: Variants = {
  hidden: {},
  show: { transition: { staggerChildren: 0.055, delayChildren: 0.04 } },
}

export const rise: Variants = {
  hidden: { opacity: 0, y: 14 },
  show: { opacity: 1, y: 0, transition: { duration: 0.45, ease: EASE } },
}

export const riseSmall: Variants = {
  hidden: { opacity: 0, y: 8 },
  show: { opacity: 1, y: 0, transition: { duration: 0.36, ease: EASE } },
}
