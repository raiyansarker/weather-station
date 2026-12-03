import { useEffect, useMemo, useState } from 'react'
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
import CellTowerIcon from '@mui/icons-material/CellTower'
import DevicesIcon from '@mui/icons-material/Devices'
import NetworkCheckIcon from '@mui/icons-material/NetworkCheck'
import NotificationImportantIcon from '@mui/icons-material/NotificationImportant'
import { useQueries } from '@tanstack/react-query'
import { Link as RouterLink } from 'react-router-dom'

import { getWeatherHistory } from '../api/devices'
import {
  deviceKeys,
  REFRESH_HISTORY_MS,
  useAckAlertMutation,
  useAlertsQuery,
  useBeaconsQuery,
  useDevicesQuery,
  usePingsQuery,
} from '../api/hooks'
import type { ApiDevice } from '../api/types'
import { ChartPanel } from '../charts/ChartPanel'
import { PingLatencyChart } from '../charts/PingLatencyChart'
import { TemperatureChart } from '../charts/TemperatureChart'
import { AlertSeverityChip } from '../components/AlertSeverityChip'
import { BeaconStatusChip } from '../components/BeaconStatusChip'
import { formatBeaconUptime, formatTime } from '../data/demo'
import type { BeaconStatus, PingSample } from '../data/demo'
import { useFleet } from '../fleet/FleetContext'

const CHART_DEVICE_COUNT = 3
// The dashboard is a pulse view: cap the alert list so a noisy fleet cannot
// push the charts and beacons off screen. The count card still shows the
// full open total.
const DASHBOARD_ALERT_LIMIT = 5
const CHART_RANGE_MS = 12 * 60 * 60 * 1000
const PING_RANGE_MS = 30 * 60 * 1000
// The 30 minute ping window has to move with the clock: a dashboard left
// open would otherwise keep querying the window it mounted with.
const PING_WINDOW_REFRESH_MS = 60 * 1000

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

function ChartEmpty({ height, label }: { height: number; label: string }) {
  return (
    <Stack alignItems="center" justifyContent="center" sx={{ height, px: 2 }}>
      <Typography variant="body2" color="text.secondary" textAlign="center">
        {label}
      </Typography>
    </Stack>
  )
}

export function DashboardPage() {
  const { settings } = useFleet()
  const devicesQuery = useDevicesQuery()
  const alertsQuery = useAlertsQuery(false, DASHBOARD_ALERT_LIMIT)
  const beaconsQuery = useBeaconsQuery(30)
  const ackMutation = useAckAlertMutation()

  const devices = devicesQuery.data ?? []
  const alerts = alertsQuery.data?.items ?? []
  const openCount = alertsQuery.data?.open_count ?? 0
  const beacons = beaconsQuery.data ?? []

  const [pingWindowEnd, setPingWindowEnd] = useState(() => Date.now())
  useEffect(() => {
    const id = window.setInterval(() => setPingWindowEnd(Date.now()), PING_WINDOW_REFRESH_MS)
    return () => window.clearInterval(id)
  }, [])
  const pingFrom = useMemo(
    () => new Date(pingWindowEnd - PING_RANGE_MS).toISOString(),
    [pingWindowEnd],
  )
  const pingsQuery = usePingsQuery(pingFrom)
  const pingSamples: PingSample[] = useMemo(
    () =>
      (pingsQuery.data ?? []).map((p) => ({
        deviceId: p.device_id,
        at: p.recorded_at,
        latencyMs: p.latency_ms,
        ok: true,
      })),
    [pingsQuery.data],
  )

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

  const weatherReadings = useMemo(
    () => weatherQueries.flatMap((q) => q.data ?? []),
    [weatherQueries],
  )
  const chartsLoading =
    devicesQuery.isLoading || weatherQueries.some((q) => q.isLoading)

  const chartDeviceIds = chartDevices.map((d) => d.id)
  const pingDeviceIds = devices.map((d) => d.id)

  const openAlerts = alerts.filter((a) => !a.acknowledged)
  // Newest first (the API orders by created_at DESC).
  const visibleAlerts = openAlerts.slice(0, DASHBOARD_ALERT_LIMIT)
  const hiddenAlertCount = Math.max(openCount - visibleAlerts.length, 0)

  const recentBeacons = useMemo(
    () =>
      [...beacons]
        .sort((a, b) => b.recorded_at.localeCompare(a.recorded_at))
        .slice(0, 6),
    [beacons],
  )

  function beaconStatus(rssi: number | null | undefined): BeaconStatus {
    if (rssi == null) return 'ok'
    return rssi < settings.weakRssiThreshold ? 'weak' : 'ok'
  }

  const onlineCount = devices.filter((d) => d.online).length
  const offlineCount = devices.length - onlineCount
  const pingValues = pingSamples.map((p) => p.latencyMs)
  const sampledPing = pingValues.length
    ? Math.round(pingValues.reduce((a, b) => a + b, 0) / pingValues.length)
    : null
  // Fall back to the live snapshot so latency shows up even before the
  // first ping sample lands (or if the history query is still warming up).
  const liveRtt = devices
    .map((d) => d.rtt_ms)
    .filter((v): v is number => typeof v === 'number')
  const avgPing =
    sampledPing ??
    (liveRtt.length
      ? Math.round(liveRtt.reduce((a, b) => a + b, 0) / liveRtt.length)
      : null)
  const avgPingHint =
    sampledPing != null
      ? 'Last 30 minutes, app-level RTT'
      : liveRtt.length
        ? 'Latest probe per device, app-level RTT'
        : 'No measurements yet' 
  const weakBeacons = beacons.filter(
    (b) => b.wifi_rssi_dbm != null && b.wifi_rssi_dbm < settings.weakRssiThreshold,
  ).length

  return (
    <Stack spacing={2.5}>
      <Box>
        <Typography variant="h5" component="h1" sx={{ mb: 0.75 }}>
          Dashboard
        </Typography>
        <Typography variant="body2" color="text.secondary">
          Fleet pulse — trends, alerts, and recent beacons.
        </Typography>
      </Box>

      <Grid container spacing={2}>
        <Grid size={{ xs: 12, sm: 6, md: 3 }}>
          <StatCard
            title="Devices online"
            value={devicesQuery.isLoading ? '—' : `${onlineCount}/${devices.length}`}
            subtitle={`${offlineCount} offline`}
            icon={<DevicesIcon />}
          />
        </Grid>
        <Grid size={{ xs: 12, sm: 6, md: 3 }}>
          <StatCard
            title="Avg ping"
            value={avgPing == null ? '—' : `${avgPing} ms`}
            subtitle={avgPingHint}
            icon={<NetworkCheckIcon />}
          />
        </Grid>
        <Grid size={{ xs: 12, sm: 6, md: 3 }}>
          <StatCard
            title="Open alerts"
            value={alertsQuery.isLoading ? '—' : String(openCount)}
            subtitle="Unacknowledged fleet events"
            icon={<NotificationImportantIcon />}
          />
        </Grid>
        <Grid size={{ xs: 12, sm: 6, md: 3 }}>
          <StatCard
            title="Beacon issues"
            value={beaconsQuery.isLoading ? '—' : `${offlineCount + weakBeacons}`}
            subtitle={`${offlineCount} offline · ${weakBeacons} weak`}
            icon={<CellTowerIcon />}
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
          <ChartPanel title="Ping latency" subtitle="Last 30 minutes">
            {pingsQuery.isLoading ? (
              <ChartLoading height={260} />
            ) : pingSamples.length === 0 ? (
              <ChartEmpty
                height={260}
                label="No ping samples yet. Probes run every 15 s once a device is online."
              />
            ) : (
              <PingLatencyChart
                pings={pingSamples}
                deviceIds={pingDeviceIds}
                deviceLabel={deviceName}
                height={260}
              />
            )}
          </ChartPanel>
        </Grid>
      </Grid>

      <Grid container spacing={2}>
        <Grid size={{ xs: 12, md: 5 }}>
          <Paper variant="outlined" sx={{ overflow: 'hidden', height: '100%' }}>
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
              <Typography variant="subtitle1">Open alerts</Typography>
              <Button component={RouterLink} to="/alerts" size="small">
                View all
              </Button>
            </Box>
            <Stack divider={<Box sx={{ borderBottom: 1, borderColor: 'divider' }} />}>
              {openAlerts.length === 0 && !alertsQuery.isLoading && (
                <Box sx={{ px: 2, py: 3 }}>
                  <Typography variant="body2" color="text.secondary">
                    No open alerts.
                  </Typography>
                </Box>
              )}
              {visibleAlerts.map((a) => (
                <Box key={a.id} sx={{ px: 2, py: 1.5 }}>
                  <Stack
                    direction="row"
                    spacing={1}
                    alignItems="center"
                    justifyContent="space-between"
                    sx={{ mb: 0.5 }}
                  >
                    <Stack direction="row" spacing={1} alignItems="center">
                      <AlertSeverityChip severity={a.severity as never} />
                      <Typography variant="subtitle2">{a.title}</Typography>
                    </Stack>
                    <Button
                      size="small"
                      disabled={ackMutation.isPending}
                      onClick={() => ackMutation.mutate(a.id)}
                    >
                      Ack
                    </Button>
                  </Stack>
                  <Typography variant="body2" color="text.secondary">
                    {a.detail}
                  </Typography>
                  <Typography variant="caption" color="text.secondary">
                    {a.device_id ? (
                      <>
                        <Typography
                          component={RouterLink}
                          to={`/devices/${a.device_id}`}
                          variant="caption"
                          sx={{
                            color: 'text.primary',
                            textDecoration: 'underline',
                            textUnderlineOffset: 2,
                          }}
                        >
                          {deviceName(a.device_id)}
                        </Typography>
                        {' · '}
                      </>
                    ) : null}
                    {formatTime(a.created_at)}
                  </Typography>
                </Box>
              ))}
              {hiddenAlertCount > 0 && (
                <Box sx={{ px: 2, py: 1.25 }}>
                  <Typography variant="caption" color="text.secondary">
                    {hiddenAlertCount} more open {hiddenAlertCount === 1 ? 'alert' : 'alerts'} not
                    shown
                  </Typography>
                </Box>
              )}
            </Stack>
          </Paper>
        </Grid>

        <Grid size={{ xs: 12, md: 7 }}>
          <Paper variant="outlined" sx={{ overflow: 'hidden', height: '100%' }}>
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
              <Typography variant="subtitle1">Recent beacons</Typography>
              <Button component={RouterLink} to="/logs" size="small">
                View logs
              </Button>
            </Box>
            <Table size="small">
              <TableHead>
                <TableRow>
                  <TableCell>Time</TableCell>
                  <TableCell>Device</TableCell>
                  <TableCell>Status</TableCell>
                  <TableCell align="right">RSSI</TableCell>
                  <TableCell align="right">Uptime</TableCell>
                  <TableCell align="right">Free heap</TableCell>
                </TableRow>
              </TableHead>
              <TableBody>
                {recentBeacons.map((b) => (
                  <TableRow key={b.id} hover>
                    <TableCell sx={{ whiteSpace: 'nowrap' }}>
                      {formatTime(b.recorded_at)}
                    </TableCell>
                    <TableCell>
                      <Typography
                        component={RouterLink}
                        to={`/devices/${b.device_id}`}
                        variant="body2"
                        sx={{
                          color: 'text.primary',
                          textDecoration: 'underline',
                          textUnderlineOffset: 2,
                        }}
                      >
                        {deviceName(b.device_id)}
                      </Typography>
                    </TableCell>
                    <TableCell>
                      <BeaconStatusChip status={beaconStatus(b.wifi_rssi_dbm)} />
                    </TableCell>
                    <TableCell align="right">
                      {b.wifi_rssi_dbm != null ? `${b.wifi_rssi_dbm}` : '—'}
                    </TableCell>
                    <TableCell align="right">
                      {b.uptime_sec != null ? formatBeaconUptime(b.uptime_sec) : '—'}
                    </TableCell>
                    <TableCell align="right">
                      {b.free_heap_kb != null ? `${b.free_heap_kb} KB` : '—'}
                    </TableCell>
                  </TableRow>
                ))}
                {recentBeacons.length === 0 && !beaconsQuery.isLoading && (
                  <TableRow>
                    <TableCell colSpan={6}>
                      <Typography
                        variant="body2"
                        color="text.secondary"
                        sx={{ py: 4, textAlign: 'center' }}
                      >
                        No beacons received yet.
                      </Typography>
                    </TableCell>
                  </TableRow>
                )}
              </TableBody>
            </Table>
          </Paper>
        </Grid>
      </Grid>
    </Stack>
  )
}
