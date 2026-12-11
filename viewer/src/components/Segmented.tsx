import { motion, useReducedMotion } from 'framer-motion'
import { useId } from 'react'

type Props<T extends string> = {
  options: { key: T; label: string }[]
  value: T
  onChange: (value: T) => void
  label: string
  size?: 'sm' | 'md'
}

export function Segmented<T extends string>({ options, value, onChange, label, size = 'md' }: Props<T>) {
  const id = useId().replace(/[^a-zA-Z0-9]/g, '')
  const reduce = useReducedMotion()

  return (
    <div
      role="tablist"
      aria-label={label}
      className="flex gap-0.5 rounded-full border border-white/70 bg-white/50 p-1 backdrop-blur"
    >
      {options.map((option) => {
        const active = option.key === value
        return (
          <button
            key={option.key}
            type="button"
            role="tab"
            aria-selected={active}
            onClick={() => onChange(option.key)}
            className={`relative flex-1 rounded-full ${size === 'sm' ? 'px-2 py-1.5' : 'px-3 py-2'} text-[0.78rem] font-medium whitespace-nowrap transition-colors ${
              active ? 'text-ink' : 'text-soft hover:text-ink/80'
            }`}
          >
            {active && (
              <motion.span
                layoutId={`pill-${id}`}
                className="absolute inset-0 rounded-full bg-white shadow-[0_2px_10px_-4px_rgba(14,36,48,0.45)]"
                transition={reduce ? { duration: 0 } : { type: 'spring', stiffness: 460, damping: 38 }}
              />
            )}
            <span className="relative">{option.label}</span>
          </button>
        )
      })}
    </div>
  )
}
