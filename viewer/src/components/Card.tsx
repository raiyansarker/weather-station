import type { ReactNode } from 'react'
import { Link } from 'react-router-dom'

/** The frosted card every panel on the app is cut from. */
export const surface =
  'rounded-[1.4rem] border border-white/80 bg-white/86 shadow-[0_16px_34px_-26px_rgba(14,36,48,0.55)] backdrop-blur-xl'

/** Chips and rows that sit inside or beside a card. */
export const surfaceSm =
  'rounded-[1.1rem] border border-white/80 bg-white/80 shadow-[0_10px_26px_-22px_rgba(14,36,48,0.5)] backdrop-blur-xl'

export function Card({ children, className = '' }: { children: ReactNode; className?: string }) {
  return <div className={`${surface} ${className}`}>{children}</div>
}

type LinkCardProps = {
  children: ReactNode
  to: string
  label: string
  className?: string
}

/** A card that routes to its detail screen. */
export function LinkCard({ children, to, label, className = '' }: LinkCardProps) {
  return (
    <Link
      to={to}
      aria-label={label}
      className={`${surface} group block w-full text-left transition-[background-color,transform] duration-200 hover:bg-white active:scale-[0.995] motion-reduce:transform-none ${className}`}
    >
      {children}
    </Link>
  )
}

/** Small caps label used above a value. */
export function Eyebrow({ children, className = '' }: { children: ReactNode; className?: string }) {
  return <p className={`font-mono text-[10px] tracking-[0.16em] uppercase ${className}`}>{children}</p>
}
