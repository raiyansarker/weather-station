import { useMemo } from 'react'
import type { ReactNode } from 'react'
import Box from '@mui/material/Box'
import Button from '@mui/material/Button'
import Card from '@mui/material/Card'
import CardContent from '@mui/material/CardContent'
import CircularProgress from '@mui/material/CircularProgress'
import Grid from '@mui/material/Grid'
import Paper from '@mui/material/Paper'
import Stack from '@mui/material/Stack'
import Table from '@mui/material/Table'
import TableBody from '@mui/material/TableBody'
import TableCell from '@mui/material/TableCell'
import TableHead from '@mui/material/TableHead'
import TableRow from '@mui/material/TableRow'
import Typography from '@mui/material/Typography'
import DevicesIcon from '@mui/icons-material/Devices'
import NetworkCheckIcon from '@mui/icons-material/NetworkCheck'
import SignalWifi2BarLockIcon from '@mui/icons-material/SignalWifi2BarLock'
import ErrorOutlineIcon from '@mui/icons-material/ErrorOutline'
import { useQueries } from '@tanstack/react-query'
import { Link as RouterLink } from 'react-router-dom'

import { getWeatherHistory, getWifiHistory } from '../api/devices'
import {
  deviceKeys,
  REFRESH_HISTORY_MS,
  useDevicesQuery,
  useLogsQuery,
} from '../api/hooks'
import type { ApiDevice } from '../api/types'
import { ChartPanel } from '../charts/ChartPanel'
import { RssiHistoryChart } from '../charts/RssiHistoryChart'
import { TemperatureChart } from '../charts/TemperatureChart'
import { LogLevelChip } from '../components/LogLevelChip'
import { formatTime } from '../data/demo'
import type { LogLevel } from '../data/logs'
import { useFleet } from '../fleet/FleetContext'

const CHART_DEVICE_COUNT = 3
const CHART_RANGE_MS = 12 * 60 * 60 * 1000

function StatCard({
  title,
  value,
  subtitle,
  icon,
}: {
  title: string
  value: string
  subtitle: string
  icon: ReactNode
}) {
  return (
    <Card variant="outlined" sx={{ height: '100%' }}>
      <CardContent>
        <Stack direction="row" justifyContent="space-between" alignItems="flex-start">
          <Box>
            <Typography variant="body2" color="text.secondary" gutterBottom>
              {title}
            </Typography>
            <Typography variant="h4" component="div">
              {value}
            </Typography>
            <Typography variant="caption" color="text.secondary">
              {subtitle}
            </Typography>
          </Box>
          <Box sx={{ color: 'text.secondary' }}>{icon}</Box>
        </Stack>
      </CardContent>
    </Card>
  )
}

function ChartLoading({ height }: { height: number }) {
  return (
    <Stack alignItems="center" justifyContent="center" sx={{ height }}>
      <CircularProgress size={28} />
    </Stack>
  )
}

export function DashboardPage() {
  const { settings } = useFleet()
  const devicesQuery = useDevicesQuery()
  const recentLogsQuery = useLogsQuery({ limit: 8 })
  const errorLogsQuery = useLogsQuery({ level: 'error', limit: 1 })

  const devices = devicesQuery.data ?? []

  const chartDevices = useMemo(() => devices.slice(0, CHART_DEVICE_COUNT), [devices])

  const deviceName = useMemo(() => {
    const names = new Map(devices.map((d) => [d.id, d.name]))
    return (id: string) => names.get(id) ?? id
  }, [devices])

  const from = useMemo(
    () => new Date(Date.now() - CHART_RANGE_MS).toISOString(),
    [],
  )
  const to = useMemo(() => new Date(Date.now()).toISOString(), [])

  const weatherQueries = useQueries({
    queries: chartDevices.map((d: ApiDevice) => ({
      queryKey: deviceKeys.history(d.id, from, to),
      queryFn: () => getWeatherHistory(d.id, from, to),
      enabled: chartDevices.length > 0,
      refetchInterval: REFRESH_HISTORY_MS,
      staleTime: REFRESH_HISTORY_MS,
    })),
  })
  const wifiQueries = useQueries({
    queries: chartDevices.map((d: ApiDevice) => ({
      queryKey: deviceKeys.wifiHistory(d.id, from, to),
      queryFn: () => getWifiHistory(d.id, from, to),
      enabled: chartDevices.length > 0,
      refetchInterval: REFRESH_HISTORY_MS,
      staleTime: REFRESH_HISTORY_MS,
    })),
  })

  const weatherReadings = useMemo(
    () => weatherQueries.flatMap((q) => q.data ?? []),
    [weatherQueries],
  )
  const wifiReadings = useMemo(
    () => wifiQueries.flatMap((q) => q.data ?? []),
    [wifiQueries],
  )
  const chartsLoading =
    devicesQuery.isLoading || weatherQueries.some((q) => q.isLoading) ||
    wifiQueries.some((q) => q.isLoading)

  const chartDeviceIds = chartDevices.map((d) => d.id)

  const onlineCount = devices.filter((d) => d.online).length
  const rttValues = devices
    .map((d) => d.rtt_ms)
    .filter((v): v is number => typeof v === 'number')
  const avgRtt = rttValues.length
    ? Math.round(rttValues.reduce((a, b) => a + b, 0) / rttValues.length)
    : null
  const weakSignalCount = devices.filter(
    (d) => typeof d.wifi_rssi_dbm === 'number' &&
      d.wifi_rssi_dbm < settings.weakRssiThreshold,
  ).length
  const errorLogCount = errorLogsQuery.data?.total ?? null

  const recentLogs = recentLogsQuery.data?.items ?? []

  return (
    <Stack spacing={2.5}>
      <Box>
        <Typography variant="h5" component="h1" sx={{ mb: 0.75 }}>
          Dashboard
        </Typography>
        <Typography variant="body2" color="text.secondary">
          Fleet pulse — trends, signal health, and recent log events.
        </Typography>
      </Box>

      <Grid container spacing={2}>
        <Grid size={{ xs: 12, sm: 6, md: 3 }}>
          <StatCard
            title="Devices online"
            value={devicesQuery.isLoading ? '—' : `${onlineCount}/${devices.length}`}
            subtitle="Reporting to the API"
            icon={<DevicesIcon />}
          />
        </Grid>
        <Grid size={{ xs: 12, sm: 6, md: 3 }}>
          <StatCard
            title="Avg RTT"
            value={avgRtt == null ? '—' : `${avgRtt} ms`}
            subtitle="App-level ping, devices reporting"
            icon={<NetworkCheckIcon />}
          />
        </Grid>
        <Grid size={{ xs: 12, sm: 6, md: 3 }}>
          <StatCard
            title="Error logs"
            value={errorLogCount == null ? '—' : String(errorLogCount)}
            subtitle="Total logged at error level"
            icon={<ErrorOutlineIcon />}
          />
        </Grid>
        <Grid size={{ xs: 12, sm: 6, md: 3 }}>
          <StatCard
            title="Weak signal"
            value={devicesQuery.isLoading ? '—' : String(weakSignalCount)}
            subtitle={`Below ${settings.weakRssiThreshold} dBm`}
            icon={<SignalWifi2BarLockIcon />}
          />
        </Grid>
      </Grid>

      <Grid container spacing={2}>
        <Grid size={{ xs: 12, md: 7 }}>
          <ChartPanel
            title="Temperature"
            subtitle={`Last 12 hours · ${settings.temperatureUnit === 'f' ? '°F' : '°C'}`}
            action={
              <Button component={RouterLink} to="/history" size="small">
                History
              </Button>
            }
          >
            {chartsLoading ? (
              <ChartLoading height={260} />
            ) : (
              <TemperatureChart
                readings={weatherReadings}
                deviceIds={chartDeviceIds}
                deviceLabel={deviceName}
                temperatureUnit={settings.temperatureUnit}
                height={260}
              />
            )}
          </ChartPanel>
        </Grid>
        <Grid size={{ xs: 12, md: 5 }}>
          <ChartPanel title="Wi-Fi RSSI" subtitle="Last 12 hours">
            {chartsLoading ? (
              <ChartLoading height={260} />
            ) : (
              <RssiHistoryChart
                readings={wifiReadings}
                deviceIds={chartDeviceIds}
                deviceLabel={deviceName}
                height={260}
              />
            )}
          </ChartPanel>
        </Grid>
      </Grid>

      <Paper variant="outlined" sx={{ overflow: 'hidden' }}>
        <Box
          sx={{
            px: 2,
            py: 1.5,
            borderBottom: 1,
            borderColor: 'divider',
            display: 'flex',
            justifyContent: 'space-between',
            alignItems: 'center',
          }}
        >
          <Typography variant="subtitle1">Recent log events</Typography>
          <Button component={RouterLink} to="/logs" size="small">
            View logs
          </Button>
        </Box>
        <Table size="small">
          <TableHead>
            <TableRow>
              <TableCell>Time</TableCell>
              <TableCell>Level</TableCell>
              <TableCell>Device</TableCell>
              <TableCell>Source</TableCell>
              <TableCell>Message</TableCell>
            </TableRow>
          </TableHead>
          <TableBody>
            {recentLogs.map((log) => (
              <TableRow key={log.id} hover>
                <TableCell sx={{ whiteSpace: 'nowrap' }}>
                  {formatTime(log.recorded_at)}
                </TableCell>
                <TableCell>
                  <LogLevelChip level={log.level as LogLevel} />
                </TableCell>
                <TableCell>
                  <Typography
                    component={RouterLink}
                    to={`/devices/${log.device_id}`}
                    variant="body2"
                    sx={{
                      color: 'text.primary',
                      textDecoration: 'underline',
                      textUnderlineOffset: 2,
                    }}
                  >
                    {deviceName(log.device_id)}
                  </Typography>
                </TableCell>
                <TableCell>
                  <Typography
                    variant="body2"
                    sx={{ fontFamily: 'ui-monospace, monospace', fontSize: 12 }}
                  >
                    {log.source}
                  </Typography>
                </TableCell>
                <TableCell>
                  <Typography
                    variant="body2"
                    sx={{
                      maxWidth: 420,
                      overflow: 'hidden',
                      textOverflow: 'ellipsis',
                      whiteSpace: 'nowrap',
                    }}
                  >
                    {log.message}
                  </Typography>
                </TableCell>
              </TableRow>
            ))}
            {recentLogs.length === 0 && !recentLogsQuery.isLoading && (
              <TableRow>
                <TableCell colSpan={5}>
                  <Typography
                    variant="body2"
                    color="text.secondary"
                    sx={{ py: 4, textAlign: 'center' }}
                  >
                    No log events yet.
                  </Typography>
                </TableCell>
              </TableRow>
            )}
          </TableBody>
        </Table>
      </Paper>
    </Stack>
  )
}
