import { useEffect, useMemo, useState } from 'react'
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
import { useQueries } from '@tanstack/react-query'
import { Link as RouterLink, useSearchParams } from 'react-router-dom'

import { getWeatherHistory } from '../api/devices'
import { deviceKeys, REFRESH_HISTORY_MS, useDevicesQuery } from '../api/hooks'
import type { ApiDevice, ApiWeatherReading } from '../api/types'
import { ChartPanel } from '../charts/ChartPanel'
import { TemperatureChart } from '../charts/TemperatureChart'
import { ReadingDetailSheet } from '../components/ReadingDetailSheet'
import { formatTime } from '../data/demo'
import { useFleet } from '../fleet/FleetContext'

const PAGE_SIZE_OPTIONS = [25, 50, 100]
const ALL_DEVICES_LIMIT = 6

const RANGES: Record<string, { label: string; ms: number }> = {
  '12h': { label: 'Last 12 hours', ms: 12 * 60 * 60 * 1000 },
  '24h': { label: 'Last 24 hours', ms: 24 * 60 * 60 * 1000 },
  '7d': { label: 'Last 7 days', ms: 7 * 24 * 60 * 60 * 1000 },
}

export function HistoryPage() {
  const { settings } = useFleet()
  const devicesQuery = useDevicesQuery()
  const [searchParams] = useSearchParams()
  const initialDevice = searchParams.get('device') ?? 'all'
  const [deviceId, setDeviceId] = useState(initialDevice)
  const [rangeKey, setRangeKey] = useState<keyof typeof RANGES>('24h')
  const [query, setQuery] = useState('')
  const [page, setPage] = useState(0)
  const [rowsPerPage, setRowsPerPage] = useState(25)
  const [selected, setSelected] = useState<ApiWeatherReading | null>(null)

  const devices = devicesQuery.data ?? []
  const deviceName = useMemo(() => {
    const names = new Map(devices.map((d) => [d.id, d.name]))
    return (id: string) => names.get(id) ?? id
  }, [devices])

  const targetDevices = useMemo(() => {
    if (deviceId !== 'all') {
      const d = devices.find((dev) => dev.id === deviceId)
      return d ? [d] : []
    }
    return devices.slice(0, ALL_DEVICES_LIMIT)
  }, [deviceId, devices])

  const range = RANGES[rangeKey]
  const from = useMemo(() => new Date(Date.now() - range.ms).toISOString(), [rangeKey])
  const to = useMemo(() => new Date(Date.now()).toISOString(), [rangeKey])

  const historyQueries = useQueries({
    queries: targetDevices.map((d: ApiDevice) => ({
      queryKey: deviceKeys.history(d.id, from, to),
      queryFn: () => getWeatherHistory(d.id, from, to),
      enabled: targetDevices.length > 0,
      refetchInterval: REFRESH_HISTORY_MS,
      staleTime: REFRESH_HISTORY_MS,
    })),
  })

  const readings = useMemo(
    () => historyQueries.flatMap((q) => q.data ?? []),
    [historyQueries],
  )
  const loading = devicesQuery.isLoading || historyQueries.some((q) => q.isLoading)
  const error = historyQueries.find((q) => q.isError)

  const rows = useMemo(() => {
    const q = query.trim().toLowerCase()
    return [...readings]
      .filter((r) => {
        if (!q) return true
        const hay = [
          r.id,
          r.device_id,
          deviceName(r.device_id),
          String(r.temperature_c),
          String(r.relative_humidity_pct),
          String(r.pressure_hpa),
          String(r.light_level),
        ]
          .join(' ')
          .toLowerCase()
        return hay.includes(q)
      })
      .sort((a, b) => b.recorded_at.localeCompare(a.recorded_at))
  }, [readings, query, deviceName])

  const chartReadings = readings
  const chartDeviceIds = targetDevices.map((d) => d.id)

  useEffect(() => {
    setPage(0)
  }, [deviceId, query, rowsPerPage, rangeKey])

  const pageRows = rows.slice(page * rowsPerPage, page * rowsPerPage + rowsPerPage)

  const tempLabel = settings.temperatureUnit === 'f' ? 'Temp °F' : 'Temp °C'
  const pressureLabel = settings.pressureUnit === 'inhg' ? 'Pressure inHg' : 'Pressure hPa'

  function displayTemp(c: number): string {
    if (settings.temperatureUnit === 'f') return ((c * 9) / 5 + 32).toFixed(1)
    return c.toFixed(1)
  }

  function displayPressure(hpa: number): string {
    if (settings.pressureUnit === 'inhg') return (hpa * 0.02953).toFixed(2)
    return hpa.toFixed(1)
  }

  return (
    <Stack spacing={2.5}>
      <Box>
        <Typography variant="h5" component="h1" sx={{ mb: 0.75 }}>
          History
        </Typography>
        <Typography variant="body2" color="text.secondary">
          Ingested weather readings — temperature, humidity, pressure, and light. Click a row for
          the raw payload.
        </Typography>
      </Box>

      {error && (
        <Alert severity="error">
          Failed to load history from the API.
        </Alert>
      )}

      <ChartPanel
        title="Temperature"
        subtitle={
          deviceId === 'all'
            ? `${range.label} · ${settings.temperatureUnit === 'f' ? '°F' : '°C'}`
            : `${deviceName(deviceId)} · ${settings.temperatureUnit === 'f' ? '°F' : '°C'}`
        }
      >
        {loading ? (
          <Stack alignItems="center" justifyContent="center" sx={{ height: 260 }}>
            <CircularProgress size={28} />
          </Stack>
        ) : (
          <TemperatureChart
            readings={chartReadings}
            deviceIds={chartDeviceIds}
            deviceLabel={deviceName}
            temperatureUnit={settings.temperatureUnit}
            height={260}
          />
        )}
      </ChartPanel>

      <Stack direction={{ xs: 'column', sm: 'row' }} spacing={1.5}>
        <TextField
          size="small"
          label="Search"
          placeholder="reading id, device, value…"
          value={query}
          onChange={(e) => setQuery(e.target.value)}
          sx={{ minWidth: 220, flex: 1 }}
        />
        <FormControl size="small" sx={{ minWidth: 180 }}>
          <InputLabel>Device</InputLabel>
          <Select
            label="Device"
            value={devices.some((d) => d.id === deviceId) || deviceId === 'all' ? deviceId : 'all'}
            onChange={(e) => setDeviceId(e.target.value)}
          >
            <MenuItem value="all">All devices</MenuItem>
            {devices.map((d) => (
              <MenuItem key={d.id} value={d.id}>
                {d.name}
              </MenuItem>
            ))}
          </Select>
        </FormControl>
        <FormControl size="small" sx={{ minWidth: 170 }}>
          <InputLabel>Range</InputLabel>
          <Select
            label="Range"
            value={rangeKey}
            onChange={(e) => setRangeKey(e.target.value as keyof typeof RANGES)}
          >
            {Object.entries(RANGES).map(([key, r]) => (
              <MenuItem key={key} value={key}>
                {r.label}
              </MenuItem>
            ))}
          </Select>
        </FormControl>
      </Stack>

      <Paper variant="outlined" sx={{ overflow: 'hidden' }}>
        <Box sx={{ overflow: 'auto' }}>
          <Table size="small">
            <TableHead>
              <TableRow>
                <TableCell>Recorded</TableCell>
                <TableCell>Device</TableCell>
                <TableCell align="right">{tempLabel}</TableCell>
                <TableCell align="right">Humidity %RH</TableCell>
                <TableCell align="right">{pressureLabel}</TableCell>
                <TableCell align="right">Light lux</TableCell>
                <TableCell>Reading ID</TableCell>
              </TableRow>
            </TableHead>
            <TableBody>
              {loading && (
                <TableRow>
                  <TableCell colSpan={7}>
                    <Stack alignItems="center" sx={{ py: 4 }}>
                      <CircularProgress size={26} />
                    </Stack>
                  </TableCell>
                </TableRow>
              )}
              {!loading &&
                pageRows.map((r) => (
                  <TableRow
                    key={r.id}
                    hover
                    onClick={() => setSelected(r)}
                    sx={{ cursor: 'pointer' }}
                  >
                    <TableCell sx={{ whiteSpace: 'nowrap' }}>
                      {formatTime(r.recorded_at)}
                    </TableCell>
                    <TableCell onClick={(e) => e.stopPropagation()}>
                      <Typography
                        component={RouterLink}
                        to={`/devices/${r.device_id}`}
                        variant="body2"
                        sx={{
                          color: 'text.primary',
                          textDecoration: 'underline',
                          textUnderlineOffset: 2,
                        }}
                      >
                        {deviceName(r.device_id)}
                      </Typography>
                    </TableCell>
                    <TableCell align="right">{displayTemp(r.temperature_c)}</TableCell>
                    <TableCell align="right">{r.relative_humidity_pct.toFixed(1)}</TableCell>
                    <TableCell align="right">{displayPressure(r.pressure_hpa)}</TableCell>
                    <TableCell align="right">{r.light_level}</TableCell>
                    <TableCell>
                      <Typography variant="body2" sx={{ fontFamily: 'monospace', fontSize: 12 }}>
                        {r.id}
                      </Typography>
                    </TableCell>
                  </TableRow>
                ))}
              {!loading && pageRows.length === 0 && (
                <TableRow>
                  <TableCell colSpan={7}>
                    <Typography
                      variant="body2"
                      color="text.secondary"
                      sx={{ py: 4, textAlign: 'center' }}
                    >
                      No readings match these filters.
                    </Typography>
                  </TableCell>
                </TableRow>
              )}
            </TableBody>
          </Table>
        </Box>
        <TablePagination
          component="div"
          count={rows.length}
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

      <ReadingDetailSheet
        reading={selected}
        deviceName={selected ? deviceName(selected.device_id) : ''}
        temperatureUnit={settings.temperatureUnit}
        pressureUnit={settings.pressureUnit}
        onClose={() => setSelected(null)}
      />
    </Stack>
  )
}
