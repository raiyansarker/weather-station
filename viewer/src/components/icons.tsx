import type { SVGProps } from 'react'

import type { Glyph } from '../data/station'

type SvgProps = SVGProps<SVGSVGElement>

const base = {
  viewBox: '0 0 24 24',
  fill: 'none',
  stroke: 'currentColor',
  strokeWidth: 1.7,
  strokeLinecap: 'round' as const,
  strokeLinejoin: 'round' as const,
  'aria-hidden': true,
}

export function Thermometer(props: SvgProps) {
  return (
    <svg {...base} {...props}>
      <path d="M10 13.6V5.2a2 2 0 1 1 4 0v8.4a4.4 4.4 0 1 1-4 0Z" />
      <path d="M12 9.4v6.2" />
    </svg>
  )
}

export function Droplet(props: SvgProps) {
  return (
    <svg {...base} {...props}>
      <path d="M12 3.4c3.1 3.3 5.3 6 5.3 8.8a5.3 5.3 0 1 1-10.6 0c0-2.8 2.2-5.5 5.3-8.8Z" />
    </svg>
  )
}

export function Gauge(props: SvgProps) {
  return (
    <svg {...base} {...props}>
      <path d="M4 17.2a8.2 8.2 0 1 1 16 0" />
      <path d="M12 17.2 15.6 11" />
      <circle cx="12" cy="17.2" r="1.1" fill="currentColor" stroke="none" />
    </svg>
  )
}

export function GlyphIcon({ glyph, ...props }: SvgProps & { glyph: Glyph }) {
  if (glyph === 'thermometer') return <Thermometer {...props} />
  if (glyph === 'droplet') return <Droplet {...props} />
  return <Gauge {...props} />
}

export function StationMark(props: SvgProps) {
  return (
    <svg {...base} {...props}>
      <circle cx="12" cy="12" r="1.9" fill="currentColor" stroke="none" />
      <path d="M8.6 8.6a4.8 4.8 0 0 0 0 6.8M15.4 15.4a4.8 4.8 0 0 0 0-6.8" />
      <path d="M5.9 5.9a8.6 8.6 0 0 0 0 12.2M18.1 18.1a8.6 8.6 0 0 0 0-12.2" />
    </svg>
  )
}

export function ClockBack(props: SvgProps) {
  return (
    <svg {...base} {...props}>
      <path d="M3.9 12.4a8.1 8.1 0 1 0 2.4-5.9" />
      <path d="M3.4 4.6v4.3h4.3" />
      <path d="M12 8.1v4.2l2.9 1.7" />
    </svg>
  )
}

export function MapPin(props: SvgProps) {
  return (
    <svg {...base} {...props}>
      <path d="M12 21c4-4.4 6-7.4 6-10a6 6 0 1 0-12 0c0 2.6 2 5.6 6 10Z" />
      <circle cx="12" cy="11" r="2.1" />
    </svg>
  )
}

export function Menu(props: SvgProps) {
  return (
    <svg {...base} {...props}>
      <path d="M4 7h16M4 12h16M4 17h10" />
    </svg>
  )
}

export function Dots(props: SvgProps) {
  return (
    <svg {...base} {...props}>
      <circle cx="6" cy="12" r="1.2" fill="currentColor" stroke="none" />
      <circle cx="12" cy="12" r="1.2" fill="currentColor" stroke="none" />
      <circle cx="18" cy="12" r="1.2" fill="currentColor" stroke="none" />
    </svg>
  )
}

export function ArrowLeft(props: SvgProps) {
  return (
    <svg {...base} {...props}>
      <path d="M19 12H5M11 5.5 4.5 12l6.5 6.5" />
    </svg>
  )
}

export function ArrowUpRight(props: SvgProps) {
  return (
    <svg {...base} {...props}>
      <path d="M7 17 17 7M9 7h8v8" />
    </svg>
  )
}

export function Close(props: SvgProps) {
  return (
    <svg {...base} {...props}>
      <path d="M6 6l12 12M18 6 6 18" />
    </svg>
  )
}

export function TrendArrow({ up, ...props }: SvgProps & { up: boolean }) {
  return (
    <svg {...base} {...props}>
      {up ? <path d="M12 19V5M6 11l6-6 6 6" /> : <path d="M12 5v14M18 13l-6 6-6-6" />}
    </svg>
  )
}
