import { useMemo } from 'react'
import { LineChart } from '@mui/x-charts/LineChart'

import { chartColors } from './colors'
import { formatChartTime } from './format'

export type RssiSample = {
  at: string
  rssiDbm: number
}

type Props = {
  samples: RssiSample[]
  height?: number
}

export function RssiChart({ samples, height = 220 }: Props) {
  const dataset = useMemo(() => {
    return [...samples]
      .sort((a, b) => a.at.localeCompare(b.at))
      .map((s) => ({
        t: new Date(s.at),
        rssi: s.rssiDbm,
      }))
  }, [samples])

  if (dataset.length === 0) {
    return null
  }

  return (
    <LineChart
      height={height}
      dataset={dataset}
      series={[
        {
          id: 'rssi',
          label: 'RSSI dBm',
          dataKey: 'rssi',
          color: chartColors.ink,
          showMark: true,
          curve: 'monotoneX',
          area: true,
          valueFormatter: (v: number | null) => (v == null ? '—' : `${v} dBm`),
        },
      ]}
      xAxis={[
        {
          dataKey: 't',
          scaleType: 'time',
          valueFormatter: (v: Date) => formatChartTime(v),
          tickNumber: 4,
        },
      ]}
      yAxis={[{ width: 48, tickNumber: 4 }]}
      grid={{ horizontal: true }}
      margin={{ left: 8, right: 12, top: 10, bottom: 8 }}
      sx={{
        [`& .MuiAreaElement-root`]: { fillOpacity: 0.08 },
        [`& .MuiChartsAxis-line`]: { stroke: chartColors.grid },
        [`& .MuiChartsAxis-tick`]: { stroke: chartColors.grid },
        [`& .MuiChartsGrid-line`]: { stroke: chartColors.grid },
      }}
    />
  )
}
