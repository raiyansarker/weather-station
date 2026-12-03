import { useDeferredValue, useEffect, useMemo, useState } from 'react'
import Alert from '@mui/material/Alert'
import Box from '@mui/material/Box'
import CircularProgress from '@mui/material/CircularProgress'
import FormControl from '@mui/material/FormControl'
import InputLabel from '@mui/material/InputLabel'
import MenuItem from '@mui/material/MenuItem'
import Paper from '@mui/material/Paper'
import Select from '@mui/material/Select'
import Stack from '@mui/material/Stack'
import Table from '@mui/material/Table'
import TableBody from '@mui/material/TableBody'
import TableCell from '@mui/material/TableCell'
import TableHead from '@mui/material/TableHead'
import TablePagination from '@mui/material/TablePagination'
import TableRow from '@mui/material/TableRow'
import TextField from '@mui/material/TextField'
import Typography from '@mui/material/Typography'
import { Link as RouterLink, useSearchParams } from 'react-router-dom'

import { useDevicesQuery, useLogsQuery } from '../api/hooks'
import type { ApiDeviceLog } from '../api/types'
import { LogDetailSheet } from '../components/LogDetailSheet'
import { LogLevelChip } from '../components/LogLevelChip'
import { formatTime } from '../data/demo'
import type { FleetLog, LogLevel, LogSource } from '../data/logs'

const levels: Array<LogLevel | 'all'> = ['all', 'error', 'warn', 'info', 'debug']
const sources: Array<LogSource | 'all'> = ['all', 'device', 'wifi', 'ota', 'auth', 'ingest', 'api']

const PAGE_SIZE_OPTIONS = [25, 50, 100]

function toFleetLog(row: ApiDeviceLog): FleetLog {
  const fields =
    row.fields && typeof row.fields === 'object'
      ? Object.fromEntries(
          Object.entries(row.fields).map(([k, v]) => {
            if (
              v === null ||
              typeof v === 'string' ||
              typeof v === 'number' ||
              typeof v === 'boolean'
            ) {
              return [k, v]
            }
            return [k, JSON.stringify(v)]
          }),
        )
      : undefined

  return {
    id: row.id,
    at: row.recorded_at,
    level: (['debug', 'info', 'warn', 'error'].includes(row.level)
      ? row.level
      : 'info') as LogLevel,
    source: (['api', 'ingest', 'device', 'wifi', 'ota', 'auth'].includes(row.source)
      ? row.source
      : 'device') as LogSource,
    deviceId: row.device_id,
    message: row.message,
    fields,
  }
}

export function LogsPage() {
  const devicesQuery = useDevicesQuery()
  const devices = devicesQuery.data ?? []
  const [searchParams] = useSearchParams()
  const initialDevice = searchParams.get('device') ?? 'all'

  const [level, setLevel] = useState<LogLevel | 'all'>('all')
  const [source, setSource] = useState<LogSource | 'all'>('all')
  const [deviceId, setDeviceId] = useState(initialDevice)
  const [query, setQuery] = useState('')
  const deferredQuery = useDeferredValue(query.trim())
  const [page, setPage] = useState(0)
  const [rowsPerPage, setRowsPerPage] = useState(25)
  const [selected, setSelected] = useState<FleetLog | null>(null)

  useEffect(() => {
    if (initialDevice !== 'all' && devices.some((d) => d.id === initialDevice)) {
      setDeviceId(initialDevice)
    }
  }, [initialDevice, devices])

  useEffect(() => {
    setPage(0)
  }, [level, source, deviceId, deferredQuery, rowsPerPage])

  const logsQuery = useLogsQuery({
    device_id: deviceId === 'all' ? undefined : deviceId,
    level: level === 'all' ? undefined : level,
    source: source === 'all' ? undefined : source,
    q: deferredQuery || undefined,
    limit: rowsPerPage,
    offset: page * rowsPerPage,
  })

  const deviceName = useMemo(() => {
    const map = new Map(devices.map((d) => [d.id, d.name] as const))
    return (id: string) => map.get(id) ?? id
  }, [devices])

  const pageRows = useMemo(
    () => (logsQuery.data?.items ?? []).map(toFleetLog),
    [logsQuery.data?.items],
  )
  const total = logsQuery.data?.total ?? 0

  return (
    <Stack spacing={2.5}>
      <Box>
        <Typography variant="h5" component="h1" sx={{ mb: 0.75 }}>
          Logs
        </Typography>
        <Typography variant="body2" color="text.secondary">
          Device log stream from the API — refreshes every 10s. Click a row for detail.
        </Typography>
      </Box>

      {logsQuery.isError && (
        <Alert severity="error">
          {logsQuery.error instanceof Error ? logsQuery.error.message : 'Failed to load logs'}
        </Alert>
      )}

      <Stack direction={{ xs: 'column', sm: 'row' }} spacing={1.5}>
        <TextField
          size="small"
          label="Search"
          placeholder="message…"
          value={query}
          onChange={(e) => setQuery(e.target.value)}
          sx={{ minWidth: 220, flex: 1 }}
        />
        <FormControl size="small" sx={{ minWidth: 120 }}>
          <InputLabel>Level</InputLabel>
          <Select
            label="Level"
            value={level}
            onChange={(e) => setLevel(e.target.value as LogLevel | 'all')}
          >
            {levels.map((l) => (
              <MenuItem key={l} value={l}>
                {l === 'all' ? 'All levels' : l}
              </MenuItem>
            ))}
          </Select>
        </FormControl>
        <FormControl size="small" sx={{ minWidth: 130 }}>
          <InputLabel>Source</InputLabel>
          <Select
            label="Source"
            value={source}
            onChange={(e) => setSource(e.target.value as LogSource | 'all')}
          >
            {sources.map((s) => (
              <MenuItem key={s} value={s}>
                {s === 'all' ? 'All sources' : s}
              </MenuItem>
            ))}
          </Select>
        </FormControl>
        <FormControl size="small" sx={{ minWidth: 180 }}>
          <InputLabel>Device</InputLabel>
          <Select label="Device" value={deviceId} onChange={(e) => setDeviceId(e.target.value)}>
            <MenuItem value="all">All devices</MenuItem>
            {devices.map((d) => (
              <MenuItem key={d.id} value={d.id}>
                {d.name}
              </MenuItem>
            ))}
          </Select>
        </FormControl>
      </Stack>

      <Paper variant="outlined" sx={{ overflow: 'hidden' }}>
        <Box sx={{ overflow: 'auto' }}>
          {logsQuery.isLoading ? (
            <Box sx={{ display: 'flex', justifyContent: 'center', py: 6 }}>
              <CircularProgress size={28} />
            </Box>
          ) : (
            <Table size="small">
              <TableHead>
                <TableRow>
                  <TableCell>Time</TableCell>
                  <TableCell>Level</TableCell>
                  <TableCell>Source</TableCell>
                  <TableCell>Device</TableCell>
                  <TableCell>Event</TableCell>
                </TableRow>
              </TableHead>
              <TableBody>
                {pageRows.map((log) => (
                  <TableRow
                    key={log.id}
                    hover
                    onClick={() => setSelected(log)}
                    sx={{ cursor: 'pointer' }}
                  >
                    <TableCell sx={{ whiteSpace: 'nowrap' }}>{formatTime(log.at)}</TableCell>
                    <TableCell>
                      <LogLevelChip level={log.level} />
                    </TableCell>
                    <TableCell>
                      <Typography
                        variant="body2"
                        sx={{
                          fontFamily: 'monospace',
                          fontSize: 12,
                          textTransform: 'uppercase',
                          color: 'text.secondary',
                        }}
                      >
                        {log.source}
                      </Typography>
                    </TableCell>
                    <TableCell onClick={(e) => e.stopPropagation()}>
                      {log.deviceId ? (
                        <Typography
                          component={RouterLink}
                          to={`/devices/${log.deviceId}`}
                          variant="body2"
                          sx={{
                            color: 'text.primary',
                            textDecoration: 'underline',
                            textUnderlineOffset: 2,
                          }}
                        >
                          {deviceName(log.deviceId)}
                        </Typography>
                      ) : (
                        <Typography variant="body2" color="text.secondary">
                          —
                        </Typography>
                      )}
                    </TableCell>
                    <TableCell sx={{ maxWidth: 420 }}>
                      <Typography variant="body2" noWrap title={log.message}>
                        {log.message}
                      </Typography>
                    </TableCell>
                  </TableRow>
                ))}
                {pageRows.length === 0 && (
                  <TableRow>
                    <TableCell colSpan={5}>
                      <Typography
                        variant="body2"
                        color="text.secondary"
                        sx={{ py: 4, textAlign: 'center' }}
                      >
                        No logs match these filters.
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

      <LogDetailSheet
        log={selected}
        deviceName={selected?.deviceId ? deviceName(selected.deviceId) : ''}
        onClose={() => setSelected(null)}
      />
    </Stack>
  )
}
