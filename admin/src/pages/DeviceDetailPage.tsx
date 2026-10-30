import { useState, type ReactNode } from 'react'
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
import { use$ } from '@legendapp/state/react'

import {
  useDeleteDeviceMutation,
  useDeviceQuery,
  useLiveWeatherQuery,
  useSendCommandMutation,
} from '../api/hooks'
import { StatusChip } from '../components/StatusChip'
import { formatTime } from '../data/demo'
import { useFleet } from '../fleet/FleetContext'
import { auth$ } from '../state/auth'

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

export function DeviceDetailPage() {
  const { deviceId = '' } = useParams()
  const navigate = useNavigate()
  const { settings } = useFleet()
  const auth = use$(auth$)
  const deviceQuery = useDeviceQuery(deviceId)
  const liveQuery = useLiveWeatherQuery(deviceId, Boolean(deviceQuery.data))
  const deleteMutation = useDeleteDeviceMutation()
  const commandMutation = useSendCommandMutation()
  const [confirmRemove, setConfirmRemove] = useState(false)
  const [toast, setToast] = useState<string | null>(null)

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
  const reading = liveQuery.data
  const temp =
    reading == null
      ? '—'
      : settings.temperatureUnit === 'f'
        ? `${((reading.temperature_c * 9) / 5 + 32).toFixed(1)} °F`
        : `${reading.temperature_c.toFixed(1)} °C`
  const pressure =
    reading == null
      ? '—'
      : settings.pressureUnit === 'inhg'
        ? `${(reading.pressure_hpa * 0.02953).toFixed(2)} inHg`
        : `${reading.pressure_hpa.toFixed(1)} hPa`

  async function queueCommand(name: 'ping' | 'reboot') {
    try {
      await commandMutation.mutateAsync({ deviceId: device.id, body: { name } })
      setToast(`${name} sent`)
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
          <Box>
            <Stack direction="row" spacing={1.25} alignItems="center" sx={{ mb: 0.5 }}>
              <Typography variant="h5" component="h1">
                {device.name}
              </Typography>
              <StatusChip status={device.online ? 'online' : 'offline'} />
            </Stack>
            <Typography
              variant="body2"
              color="text.secondary"
              sx={{ fontFamily: 'ui-monospace, monospace' }}
            >
              {device.id}
            </Typography>
          </Box>

          <ButtonGroup variant="outlined" size="small">
            <Button disabled={offline || commandMutation.isPending} onClick={() => void queueCommand('ping')}>
              Ping
            </Button>
            <Button
              disabled={offline || commandMutation.isPending}
              onClick={() => void queueCommand('reboot')}
            >
              Reboot
            </Button>
            <Button color="error" onClick={() => setConfirmRemove(true)}>
              Remove
            </Button>
          </ButtonGroup>
        </Stack>
      </Box>

      {liveQuery.isError && (
        <Alert severity="info">No live reading yet for this device.</Alert>
      )}

      <Grid container spacing={1.5}>
        <Grid size={{ xs: 6, sm: 3 }}>
          <Stat label="Temperature" value={temp} />
        </Grid>
        <Grid size={{ xs: 6, sm: 3 }}>
          <Stat
            label="Humidity"
            value={
              reading ? `${reading.relative_humidity_pct.toFixed(0)} %` : '—'
            }
          />
        </Grid>
        <Grid size={{ xs: 6, sm: 3 }}>
          <Stat label="Pressure" value={pressure} />
        </Grid>
        <Grid size={{ xs: 6, sm: 3 }}>
          <Stat
            label="Light"
            value={reading ? String(reading.light_level) : '—'}
            hint={reading ? formatTime(reading.recorded_at) : undefined}
          />
        </Grid>
      </Grid>

      <Paper variant="outlined" sx={{ p: 2.5 }}>
        <Typography variant="subtitle1" sx={{ mb: 1 }}>
          Device
        </Typography>
        <Fact label="Location" value={device.location || '—'} />
        <Fact label="Registry status" value={device.status} />
        <Fact
          label="Last seen"
          value={device.last_seen_at ? formatTime(device.last_seen_at) : '—'}
        />
        <Fact label="Created" value={formatTime(device.created_at)} />
        <Fact label="Admin API" value={<Mono>{auth.apiBaseUrl}</Mono>} />
        <Fact
          label="Public key (SPKI)"
          value={<Mono>{device.public_key_spki.slice(0, 48)}…</Mono>}
        />
      </Paper>

      <Dialog open={confirmRemove} onClose={() => setConfirmRemove(false)}>
        <DialogTitle>Remove device?</DialogTitle>
        <DialogContent>
          <DialogContentText>
            Remove <strong>{device.name}</strong> and its stored readings from the backend.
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
            Remove
          </Button>
        </DialogActions>
      </Dialog>

      <Snackbar
        open={Boolean(toast)}
        autoHideDuration={2500}
        onClose={() => setToast(null)}
        message={toast}
        anchorOrigin={{ vertical: 'bottom', horizontal: 'center' }}
      />
    </Stack>
  )
}
