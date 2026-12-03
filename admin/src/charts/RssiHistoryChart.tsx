import { useMemo } from 'react'
import { LineChart } from '@mui/x-charts/LineChart'

import type { ApiWifiReading } from '../api/types'
import { chartColors, seriesColor } from './colors'
import { formatChartTime } from './format'

type Props = {
  readings: ApiWifiReading[]
  deviceIds: string[]
  deviceLabel: (id: string) => string
  height?: number
}

export function RssiHistoryChart({ readings, deviceIds, deviceLabel, height = 260 }: Props) {
  const { times, series } = useMemo(() => {
    const byDevice = new Map<string, Map<number, number>>()
    const timeSet = new Set<number>()

    for (const id of deviceIds) byDevice.set(id, new Map())

    for (const r of readings) {
      if (!byDevice.has(r.device_id)) continue
      const t = Date.parse(r.recorded_at)
      timeSet.add(t)
      byDevice.get(r.device_id)!.set(t, r.rssi_dbm)
    }

    const timesSorted = [...timeSet].sort((a, b) => a - b)
    return {
      times: timesSorted.map((t) => new Date(t)),
      series: deviceIds.map((id) => ({
        id,
        label: deviceLabel(id),
        color: seriesColor(deviceIds.indexOf(id)),
        data: timesSorted.map((t) => byDevice.get(id)!.get(t) ?? null),
      })),
    }
  }, [readings, deviceIds, deviceLabel])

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
        connectNulls: false,
        valueFormatter: (v: number | null) => (v == null ? '—' : `${v} dBm`),
      }))}
      xAxis={[
        {
          data: times,
          scaleType: 'time',
          valueFormatter: (v: Date) => formatChartTime(v),
          tickNumber: 6,
        },
      ]}
      yAxis={[
        {
          width: 48,
          label: 'dBm',
          tickNumber: 5,
        },
      ]}
      grid={{ horizontal: true }}
      margin={{ left: 8, right: 12, top: 16, bottom: 8 }}
      slotProps={{
        legend: { direction: 'horizontal', position: { vertical: 'top', horizontal: 'end' } },
      }}
      sx={{
        [`& .MuiChartsAxis-line`]: { stroke: chartColors.grid },
        [`& .MuiChartsAxis-tick`]: { stroke: chartColors.grid },
        [`& .MuiChartsGrid-line`]: { stroke: chartColors.grid },
      }}
    />
  )
}
