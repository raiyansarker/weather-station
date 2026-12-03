import { useMemo } from 'react'
import { LineChart } from '@mui/x-charts/LineChart'

import type { PingSample } from '../data/demo'
import { chartColors, deviceSeriesColor, seriesColor } from './colors'
import { formatChartTime } from './format'

type Props = {
  pings: PingSample[]
  deviceIds: string[]
  deviceLabel: (id: string) => string
  height?: number
}

export function PingLatencyChart({ pings, deviceIds, deviceLabel, height = 240 }: Props) {
  const { times, series } = useMemo(() => {
    const byDevice = new Map<string, Map<number, number | null>>()
    const timeSet = new Set<number>()
    for (const id of deviceIds) byDevice.set(id, new Map())

    for (const p of pings) {
      const bucket = byDevice.get(p.deviceId)
      if (!bucket) continue
      const t = Date.parse(p.at)
      if (Number.isNaN(t)) continue
      timeSet.add(t)
      bucket.set(t, p.ok ? p.latencyMs : null)
    }

    // Time axes need numeric timestamps; Date objects fall back to an
    // index scale and drop the connecting segments.
    const timesSorted = [...timeSet].sort((a, b) => a - b)
    return {
      times: timesSorted,
      series: deviceIds.map((id, index) => ({
        id,
        label: deviceLabel(id),
        color: deviceSeriesColor[id] ?? seriesColor(index),
        // Devices are probed at different instants, so most points are
        // another device's sample: connect across them, or every series
        // renders as isolated dots.
        data: timesSorted.map((t) => byDevice.get(id)!.get(t) ?? null),
      })),
    }
  }, [pings, deviceIds, deviceLabel])

  return (
    <LineChart
      height={height}
      series={series.map((s) => ({
        id: s.id,
        label: s.label,
        data: s.data,
        color: s.color,
        showMark: false,
        curve: 'monotoneX',
        connectNulls: true,
        valueFormatter: (v: number | null) => (v == null ? 'no sample' : `${v} ms`),
      }))}
      xAxis={[
        {
          data: times,
          scaleType: 'time',
          valueFormatter: (v: number) => formatChartTime(v),
          tickNumber: 5,
        },
      ]}
      yAxis={[{ width: 56, label: 'ms', min: 0, tickNumber: 4 }]}
      grid={{ horizontal: true }}
      margin={{ left: 8, right: 12, top: 16, bottom: 8 }}
      sx={{
        [`& .MuiChartsAxis-line`]: { stroke: chartColors.grid },
        [`& .MuiChartsAxis-tick`]: { stroke: chartColors.grid },
        [`& .MuiChartsGrid-line`]: { stroke: chartColors.grid },
      }}
    />
  )
}
