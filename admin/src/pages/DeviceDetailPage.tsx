import { useMemo, useState, type ReactNode } from 'react'
import Alert from '@mui/material/Alert'
import Box from '@mui/material/Box'
import Button from '@mui/material/Button'
import ButtonGroup from '@mui/material/ButtonGroup'
import CircularProgress from '@mui/material/CircularProgress'
import Dialog from '@mui/material/Dialog'
import DialogActions from '@mui/material/DialogActions'
import DialogContent from '@mui/material/DialogContent'
import DialogContentText from '@mui/material/DialogContentText'
import DialogTitle from '@mui/material/DialogTitle'
import Grid from '@mui/material/Grid'
import Paper from '@mui/material/Paper'
import Snackbar from '@mui/material/Snackbar'
import Stack from '@mui/material/Stack'
import Typography from '@mui/material/Typography'
import ArrowBackIcon from '@mui/icons-material/ArrowBack'
import { Link as RouterLink, Navigate, useNavigate, useParams } from 'react-router-dom'

import {
  useDeleteDeviceMutation,
  useDeviceQuery,
  useLiveWeatherQuery,
  useSendCommandMutation,
  useWeatherHistoryQuery,
  useWifiHistoryQuery,
} from '../api/hooks'
import { awaitCommandAck } from '../api/devices'
import type { ApiWeatherReading } from '../api/types'
import { ChartPanel } from '../charts/ChartPanel'
import { RssiChart } from '../charts/RssiChart'
import { SingleDeviceClimateChart } from '../charts/TemperatureChart'
import { DeviceLogsPanel } from '../components/DeviceLogsPanel'
import { StatusChip } from '../components/StatusChip'
import { formatBeaconUptime, formatTime } from '../data/demo'
import { useFleet } from '../fleet/FleetContext'

function Fact({ label, value }: { label: string; value: ReactNode }) {
  return (
    <Box sx={{ py: 1, borderBottom: '1px solid', borderColor: 'divider' }}>
      <Typography variant="caption" color="text.secondary" display="block" sx={{ mb: 0.25 }}>
        {label}
      </Typography>
      <Typography variant="body2" sx={{ wordBreak: 'break-all' }}>
        {value}
      </Typography>
    </Box>
  )
}

function Mono({ children }: { children: ReactNode }) {
  return (
    <Box component="span" sx={{ fontFamily: 'ui-monospace, monospace', fontSize: 13 }}>
      {children}
    </Box>
  )
}

function Stat({ label, value, hint }: { label: string; value: string; hint?: string }) {
  return (
    <Paper variant="outlined" sx={{ p: 1.75, height: '100%' }}>
      <Typography variant="caption" color="text.secondary" display="block">
        {label}
      </Typography>
      <Typography variant="h6" component="div" sx={{ mt: 0.25, fontWeight: 600, fontSize: 18 }}>
        {value}
      </Typography>
      {hint ? (
        <Typography variant="caption" color="text.secondary">
          {hint}
        </Typography>
      ) : null}
    </Paper>
  )
}

function firmwareLabel(firmware: string | null | undefined): string {
  if (!firmware) return '—'
  return firmware.startsWith('v') ? firmware : `v${firmware}`
}

function historyWindow() {
  const to = new Date()
  const from = new Date(to.getTime() - 12 * 60 * 60 * 1000)
  return { from: from.toISOString(), to: to.toISOString() }
}

export function DeviceDetailPage() {
  const { deviceId = '' } = useParams()
  const navigate = useNavigate()
  const { settings } = useFleet()
  const [confirmRemove, setConfirmRemove] = useState(false)
  const [rebootLogsOpen, setRebootLogsOpen] = useState(false)
  const [toast, setToast] = useState<string | null>(null)
  const range = useMemo(() => historyWindow(), [])

  const deviceQuery = useDeviceQuery(deviceId)
  const liveQuery = useLiveWeatherQuery(deviceId, Boolean(deviceQuery.data))
  const historyQuery = useWeatherHistoryQuery(
    deviceId,
    range.from,
    range.to,
    Boolean(deviceQuery.data),
  )
  const wifiHistoryQuery = useWifiHistoryQuery(
    deviceId,
    range.from,
    range.to,
    Boolean(deviceQuery.data),
  )
  const deleteMutation = useDeleteDeviceMutation()
  const commandMutation = useSendCommandMutation()

  if (deviceQuery.isLoading) {
    return (
      <Box sx={{ display: 'flex', justifyContent: 'center', py: 8 }}>
        <CircularProgress size={28} />
      </Box>
    )
  }

  if (deviceQuery.isError || !deviceQuery.data) {
    return <Navigate to="/devices" replace />
  }

  const device = deviceQuery.data
  const offline = !device.online
  const live = liveQuery.data
  const history = historyQuery.data ?? []
  const chartReadings =
    live != null
      ? [...history.filter((r) => r.id !== live.id), live]
      : history
  const latest: ApiWeatherReading | null =
    live ??
    (history.length > 0
      ? [...history].sort((a, b) => b.recorded_at.localeCompare(a.recorded_at))[0]
      : null)
  const wifiSamples = (wifiHistoryQuery.data ?? []).map((r) => ({
    at: r.recorded_at,
    rssiDbm: r.rssi_dbm,
  }))

  const tempHint =
    latest == null
      ? 'No readings'
      : settings.temperatureUnit === 'f'
        ? `${((latest.temperature_c * 9) / 5 + 32).toFixed(1)} °F · ${latest.relative_humidity_pct.toFixed(0)} %RH`
        : `${latest.temperature_c.toFixed(1)} °C · ${latest.relative_humidity_pct.toFixed(0)} %RH`

  async function runCommand(name: 'ping' | 'reboot') {
    try {
      const sent = await commandMutation.mutateAsync({ deviceId: device.id, body: { name } })
      setToast(`${name} sent · waiting for ack`)
      if (name === 'reboot') setRebootLogsOpen(true)
      const ack = await awaitCommandAck(device.id, sent.command_id)
      if (!ack) {
        setToast(`${name} · no ack after 10 s`)
      } else if (!ack.ok) {
        setToast(`${name} failed · ${ack.error || 'device error'}`)
      } else {
        const rtt = ack.payload?.rtt_ms
        setToast(typeof rtt === 'number' ? `${name} acked · rtt ${rtt} ms` : `${name} acked`)
      }
    } catch (err) {
      setToast(err instanceof Error ? err.message : `Failed to send ${name}`)
    }
  }

  return (
    <Stack spacing={2.5}>
      <Box>
        <Button
          component={RouterLink}
          to="/devices"
          startIcon={<ArrowBackIcon />}
          size="small"
          sx={{ mb: 1.5, ml: -0.5 }}
        >
          Devices
        </Button>

        <Stack
          direction={{ xs: 'column', md: 'row' }}
          spacing={2}
          alignItems={{ md: 'flex-start' }}
          justifyContent="space-between"
        >
          <Box sx={{ minWidth: 0 }}>
            <Stack direction="row" spacing={1.25} alignItems="center" flexWrap="wrap" useFlexGap>
              <Typography variant="h5" component="h1">
                {device.name}
              </Typography>
              <StatusChip status={device.online ? 'online' : 'offline'} />
            </Stack>
            <Typography variant="body2" color="text.secondary" sx={{ mt: 0.75 }}>
              <Mono>{device.device_id}</Mono>
              {device.location ? (
                <>
                  {' · '}
                  {device.location}
                </>
              ) : null}
            </Typography>
          </Box>

          <Stack spacing={1} alignItems={{ xs: 'stretch', md: 'flex-end' }}>
            <Stack
              direction="row"
              spacing={1}
              flexWrap="wrap"
              useFlexGap
              justifyContent={{ md: 'flex-end' }}
            >
              <ButtonGroup variant="outlined" disabled={offline || commandMutation.isPending}>
                <Button onClick={() => void runCommand('ping')}>Ping</Button>
                <Button onClick={() => void runCommand('reboot')}>Reboot</Button>
              </ButtonGroup>
              <ButtonGroup variant="outlined">
                <Button component={RouterLink} to={`/logs?device=${device.id}`}>
                  Logs
                </Button>
                <Button component={RouterLink} to={`/history?device=${device.id}`}>
                  History
                </Button>
              </ButtonGroup>
              <Button variant="contained" color="error" onClick={() => setConfirmRemove(true)}>
                Remove
              </Button>
            </Stack>
            {offline ? (
              <Typography variant="caption" color="text.secondary">
                Commands disabled while offline
              </Typography>
            ) : null}
          </Stack>
        </Stack>
      </Box>

      {(liveQuery.isError || historyQuery.isError) && (
        <Alert severity="warning">
          {liveQuery.isError && liveQuery.error instanceof Error
            ? liveQuery.error.message
            : historyQuery.error instanceof Error
              ? historyQuery.error.message
              : 'Failed to load readings'}
        </Alert>
      )}

      <Box
        sx={{
          display: 'grid',
          gap: 1.5,
          gridTemplateColumns: {
            xs: 'repeat(2, minmax(0, 1fr))',
            sm: 'repeat(3, minmax(0, 1fr))',
            md: 'repeat(5, minmax(0, 1fr))',
          },
        }}
      >
        <Stat
          label="Latency"
          value={
            offline ? 'timeout' : device.rtt_ms != null ? `${device.rtt_ms} ms` : '—'
          }
        />
        <Stat
          label="Wi‑Fi signal"
          value={device.wifi_rssi_dbm != null ? `${device.wifi_rssi_dbm} dBm` : '—'}
          hint={device.ssid || undefined}
        />
        <Stat
          label="Uptime"
          value={device.uptime_sec != null ? formatBeaconUptime(device.uptime_sec) : '—'}
        />
        <Stat label="Firmware" value={firmwareLabel(device.firmware)} />
        <Stat
          label="Last seen"
          value={device.last_seen_at ? formatTime(device.last_seen_at) : '—'}
          hint={tempHint}
        />
      </Box>

      <Grid container spacing={2}>
        <Grid size={{ xs: 12, md: 7 }}>
          <ChartPanel
            title="Climate"
            subtitle={`Temperature ${settings.temperatureUnit === 'f' ? '°F' : '°C'} and humidity · last 12h`}
            action={
              <Button component={RouterLink} to={`/history?device=${device.id}`} size="small">
                All readings
              </Button>
            }
          >
            {historyQuery.isLoading ? (
              <Box sx={{ display: 'flex', justifyContent: 'center', py: 6 }}>
                <CircularProgress size={28} />
              </Box>
            ) : chartReadings.length > 1 ? (
              <SingleDeviceClimateChart
                readings={chartReadings}
                temperatureUnit={settings.temperatureUnit}
                height={260}
              />
            ) : (
              <Box sx={{ px: 1.5, py: 4 }}>
                <Typography variant="body2" color="text.secondary" textAlign="center">
                  Not enough readings to chart yet.
                </Typography>
              </Box>
            )}
          </ChartPanel>
        </Grid>
        <Grid size={{ xs: 12, md: 5 }}>
          <ChartPanel
            title="Wi‑Fi signal"
            subtitle={device.ssid ? `RSSI · ${device.ssid}` : 'RSSI from status samples · last 12h'}
            action={
              <Button component={RouterLink} to={`/logs?device=${device.id}`} size="small">
                Logs
              </Button>
            }
          >
            {wifiHistoryQuery.isLoading ? (
              <Box sx={{ display: 'flex', justifyContent: 'center', py: 6 }}>
                <CircularProgress size={28} />
              </Box>
            ) : wifiSamples.length > 0 ? (
              <RssiChart samples={wifiSamples} height={260} />
            ) : (
              <Box sx={{ px: 1.5, py: 4 }}>
                <Typography variant="body2" color="text.secondary" textAlign="center">
                  No signal samples for this device yet.
                </Typography>
              </Box>
            )}
          </ChartPanel>
        </Grid>
      </Grid>

      <Grid container spacing={2}>
        <Grid size={{ xs: 12, md: 6 }}>
          <Paper variant="outlined" sx={{ p: 2.5, height: '100%' }}>
            <Typography variant="subtitle1" sx={{ mb: 1 }}>
              Network
            </Typography>
            <Fact label="IP address" value={device.ip ? <Mono>{device.ip}</Mono> : '—'} />
            <Fact label="SSID" value={device.ssid || '—'} />
            <Fact
              label="Wi‑Fi RSSI"
              value={device.wifi_rssi_dbm != null ? `${device.wifi_rssi_dbm} dBm` : '—'}
            />
            <Fact
              label="RTT"
              value={device.rtt_ms != null ? `${device.rtt_ms} ms` : '—'}
            />
          </Paper>
        </Grid>
        <Grid size={{ xs: 12, md: 6 }}>
          <Paper variant="outlined" sx={{ p: 2.5, height: '100%' }}>
            <Typography variant="subtitle1" sx={{ mb: 1 }}>
              Device
            </Typography>
            <Fact label="Firmware" value={firmwareLabel(device.firmware)} />
            <Fact
              label="Uptime"
              value={device.uptime_sec != null ? formatBeaconUptime(device.uptime_sec) : '—'}
            />
            <Fact label="Location" value={device.location || '—'} />
            <Fact label="Registry status" value={device.status} />
            <Fact
              label="Last seen"
              value={device.last_seen_at ? formatTime(device.last_seen_at) : '—'}
            />
            <Fact label="Created" value={formatTime(device.created_at)} />
          </Paper>
        </Grid>
      </Grid>

      <Dialog open={confirmRemove} onClose={() => setConfirmRemove(false)}>
        <DialogTitle>Remove device?</DialogTitle>
        <DialogContent>
          <DialogContentText>
            Remove <strong>{device.name}</strong> ({device.device_id}) and its stored readings from
            the backend.
          </DialogContentText>
        </DialogContent>
        <DialogActions>
          <Button onClick={() => setConfirmRemove(false)} variant="outlined">
            Cancel
          </Button>
          <Button
            color="error"
            variant="contained"
            disabled={deleteMutation.isPending}
            onClick={() => {
              deleteMutation.mutate(device.id, {
                onSuccess: () => navigate('/devices'),
                onError: (err) =>
                  setToast(err instanceof Error ? err.message : 'Failed to remove'),
              })
            }}
          >
            Remove device
          </Button>
        </DialogActions>
      </Dialog>

      <DeviceLogsPanel
        open={rebootLogsOpen}
        deviceId={device.id}
        deviceName={device.name}
        title="Reboot · device logs"
        onClose={() => setRebootLogsOpen(false)}
      />

      <Snackbar
        key={toast}
        open={Boolean(toast)}
        autoHideDuration={4000}
        onClose={() => setToast(null)}
        message={toast}
        anchorOrigin={{ vertical: 'bottom', horizontal: 'center' }}
      />
    </Stack>
  )
}
