import { useMemo, useState } from 'react'
import Alert from '@mui/material/Alert'
import Box from '@mui/material/Box'
import Button from '@mui/material/Button'
import Chip from '@mui/material/Chip'
import CircularProgress from '@mui/material/CircularProgress'
import FormControl from '@mui/material/FormControl'
import InputLabel from '@mui/material/InputLabel'
import MenuItem from '@mui/material/MenuItem'
import Paper from '@mui/material/Paper'
import Select from '@mui/material/Select'
import Snackbar from '@mui/material/Snackbar'
import Stack from '@mui/material/Stack'
import Table from '@mui/material/Table'
import TableBody from '@mui/material/TableBody'
import TableCell from '@mui/material/TableCell'
import TableHead from '@mui/material/TableHead'
import TablePagination from '@mui/material/TablePagination'
import TableRow from '@mui/material/TableRow'
import Typography from '@mui/material/Typography'
import { Link as RouterLink } from 'react-router-dom'

import { useAckAlertMutation, useAlertsPageQuery, useDevicesQuery } from '../api/hooks'
import type { ApiDevice, ApiFleetAlert } from '../api/types'
import { AlertSeverityChip } from '../components/AlertSeverityChip'
import { formatTime } from '../data/demo'
import type { AlertSeverity } from '../data/demo'

type AckFilter = 'all' | 'open' | 'acknowledged'

const severities: Array<AlertSeverity | 'all'> = ['all', 'info', 'warning', 'critical']
const PAGE_SIZE_OPTIONS = [25, 50, 100]
const EMPTY_ROWS: ApiFleetAlert[] = []
const EMPTY_DEVICES: ApiDevice[] = []

function acknowledgedParam(filter: AckFilter): boolean | undefined {
  if (filter === 'open') return false
  if (filter === 'acknowledged') return true
  return undefined
}

export function AlertsPage() {
  const devicesQuery = useDevicesQuery()
  const devices = devicesQuery.data ?? EMPTY_DEVICES
  const [severity, setSeverity] = useState<AlertSeverity | 'all'>('all')
  const [ackFilter, setAckFilter] = useState<AckFilter>('open')
  const [page, setPage] = useState(0)
  const [rowsPerPage, setRowsPerPage] = useState(25)
  const [toast, setToast] = useState<string | null>(null)

  const ackMutation = useAckAlertMutation()

  const alertsQuery = useAlertsPageQuery({
    acknowledged: acknowledgedParam(ackFilter),
    severity: severity === 'all' ? undefined : severity,
    limit: rowsPerPage,
    offset: page * rowsPerPage,
  })

  const rows = alertsQuery.data?.items ?? EMPTY_ROWS
  const total = alertsQuery.data?.total ?? 0
  const openCount = alertsQuery.data?.open_count ?? 0

  const deviceName = useMemo(() => {
    const map = new Map(devices.map((d) => [d.id, d.name] as const))
    return (id: string) => map.get(id) ?? id
  }, [devices])

  function ack(alert: ApiFleetAlert) {
    ackMutation.mutate(alert.id, {
      onSuccess: () => setToast(`Acknowledged · ${alert.title}`),
      onError: (err) =>
        setToast(err instanceof Error ? `Ack failed · ${err.message}` : 'Ack failed'),
    })
  }

  return (
    <Stack spacing={2.5}>
      <Box>
        <Typography variant="h5" component="h1" sx={{ mb: 0.75 }}>
          Alerts
        </Typography>
        <Typography variant="body2" color="text.secondary">
          Fleet alerts from the API — newest first, refreshes every 10s. A reconnect resolves a
          device&apos;s open offline alert automatically.
        </Typography>
      </Box>

      {alertsQuery.isError && (
        <Alert severity="error">
          {alertsQuery.error instanceof Error
            ? alertsQuery.error.message
            : 'Failed to load alerts'}
        </Alert>
      )}

      <Stack direction={{ xs: 'column', sm: 'row' }} spacing={1.5} alignItems={{ sm: 'center' }}>
        <FormControl size="small" sx={{ minWidth: 150 }}>
          <InputLabel>Status</InputLabel>
          <Select
            label="Status"
            value={ackFilter}
            onChange={(e) => {
              setAckFilter(e.target.value as AckFilter)
              setPage(0)
            }}
          >
            <MenuItem value="open">Open</MenuItem>
            <MenuItem value="acknowledged">Acknowledged</MenuItem>
            <MenuItem value="all">All statuses</MenuItem>
          </Select>
        </FormControl>
        <FormControl size="small" sx={{ minWidth: 150 }}>
          <InputLabel>Severity</InputLabel>
          <Select
            label="Severity"
            value={severity}
            onChange={(e) => {
              setSeverity(e.target.value as AlertSeverity | 'all')
              setPage(0)
            }}
          >
            {severities.map((s) => (
              <MenuItem key={s} value={s}>
                {s === 'all' ? 'All severities' : s}
              </MenuItem>
            ))}
          </Select>
        </FormControl>
        <Chip
          size="small"
          variant="outlined"
          color={openCount > 0 ? 'warning' : 'default'}
          label={`${openCount} open fleet-wide`}
        />
      </Stack>

      <Paper variant="outlined" sx={{ overflow: 'hidden' }}>
        <Box sx={{ overflow: 'auto' }}>
          {alertsQuery.isLoading ? (
            <Box sx={{ display: 'flex', justifyContent: 'center', py: 6 }}>
              <CircularProgress size={28} />
            </Box>
          ) : (
            <Table size="small">
              <TableHead>
                <TableRow>
                  <TableCell>Time</TableCell>
                  <TableCell>Severity</TableCell>
                  <TableCell>Alert</TableCell>
                  <TableCell>Device</TableCell>
                  <TableCell align="right">State</TableCell>
                </TableRow>
              </TableHead>
              <TableBody>
                {rows.map((a) => (
                  <TableRow key={a.id} hover>
                    <TableCell sx={{ whiteSpace: 'nowrap' }}>{formatTime(a.created_at)}</TableCell>
                    <TableCell>
                      <AlertSeverityChip severity={a.severity as AlertSeverity} />
                    </TableCell>
                    <TableCell sx={{ maxWidth: 460 }}>
                      <Typography variant="body2" fontWeight={600}>
                        {a.title}
                      </Typography>
                      {a.detail ? (
                        <Typography variant="caption" color="text.secondary">
                          {a.detail}
                        </Typography>
                      ) : null}
                    </TableCell>
                    <TableCell>
                      {a.device_id ? (
                        <Typography
                          component={RouterLink}
                          to={`/devices/${a.device_id}`}
                          variant="body2"
                          sx={{
                            color: 'text.primary',
                            textDecoration: 'underline',
                            textUnderlineOffset: 2,
                          }}
                        >
                          {deviceName(a.device_id)}
                        </Typography>
                      ) : (
                        <Typography variant="body2" color="text.secondary">
                          fleet
                        </Typography>
                      )}
                    </TableCell>
                    <TableCell align="right">
                      {a.acknowledged ? (
                        <Chip size="small" variant="outlined" label="acknowledged" />
                      ) : (
                        <Button
                          size="small"
                          disabled={ackMutation.isPending}
                          onClick={() => ack(a)}
                        >
                          Ack
                        </Button>
                      )}
                    </TableCell>
                  </TableRow>
                ))}
                {rows.length === 0 && (
                  <TableRow>
                    <TableCell colSpan={5}>
                      <Typography
                        variant="body2"
                        color="text.secondary"
                        sx={{ py: 4, textAlign: 'center' }}
                      >
                        No alerts match these filters.
                      </Typography>
                    </TableCell>
                  </TableRow>
                )}
              </TableBody>
            </Table>
          )}
        </Box>
        <TablePagination
          component="div"
          count={total}
          page={page}
          onPageChange={(_e, next) => setPage(next)}
          rowsPerPage={rowsPerPage}
          onRowsPerPageChange={(e) => {
            setRowsPerPage(Number(e.target.value))
            setPage(0)
          }}
          rowsPerPageOptions={PAGE_SIZE_OPTIONS}
        />
      </Paper>

      <Snackbar
        open={toast != null}
        autoHideDuration={4000}
        onClose={() => setToast(null)}
        message={toast ?? ''}
      />
    </Stack>
  )
}
