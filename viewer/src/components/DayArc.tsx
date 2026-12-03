import { useId, useMemo } from 'react'
import type { HourPoint } from '../data/demo'

type Props = {
  points: HourPoint[]
  nowHour: number
}

export function DayArc({ points, nowHour }: Props) {
  const gid = useId().replace(/:/g, '')
  const { line, area, now, labels } = useMemo(() => {
    const temps = points.map((p) => p.temperatureC)
    const min = Math.min(...temps) - 0.4
    const max = Math.max(...temps) + 0.4
    const w = 640
    const h = 160
    const padX = 8
    const padY = 16

    const xy = (i: number, t: number) => {
      const x = padX + (i / (points.length - 1)) * (w - padX * 2)
      const y = padY + (1 - (t - min) / (max - min)) * (h - padY * 2)
      return [x, y] as const
    }

    const coords = points.map((p, i) => xy(i, p.temperatureC))
    const lineD = coords
      .map(([x, y], i) => `${i === 0 ? 'M' : 'L'}${x.toFixed(1)} ${y.toFixed(1)}`)
      .join(' ')
    const areaD = `${lineD} L${(w - padX).toFixed(1)} ${(h - padY).toFixed(1)} L${padX} ${(h - padY).toFixed(1)} Z`
    const ni = Math.min(Math.max(nowHour, 0), points.length - 1)
    const [nx, ny] = coords[ni]
    const mark = [0, 6, 12, 18, 23]

    return {
      line: lineD,
      area: areaD,
      now: { x: nx, y: ny },
      labels: mark.map((i) => ({ x: coords[i][0], text: points[i].label })),
    }
  }, [points, nowHour])

  return (
    <svg
      viewBox="0 0 640 180"
      className="block h-auto w-full"
      role="img"
      aria-label="Temperature through the day at DIU"
    >
      <defs>
        <linearGradient id={gid} x1="0" y1="0" x2="0" y2="1">
          <stop offset="0%" stopColor="#2f6b4f" stopOpacity="0.22" />
          <stop offset="100%" stopColor="#2f6b4f" stopOpacity="0" />
        </linearGradient>
      </defs>
      <path d={area} fill={`url(#${gid})`} />
      <path
        d={line}
        fill="none"
        stroke="#1c2e28"
        strokeWidth="2.25"
        strokeLinecap="round"
        strokeLinejoin="round"
      />
      <circle cx={now.x} cy={now.y} r="5" fill="#d4893a" />
      {labels.map((l) => (
        <text
          key={l.text}
          x={l.x}
          y="174"
          textAnchor="middle"
          fill="#4d5f57"
          style={{ fontSize: 11, fontFamily: 'DM Sans, sans-serif' }}
        >
          {l.text}
        </text>
      ))}
    </svg>
  )
}
