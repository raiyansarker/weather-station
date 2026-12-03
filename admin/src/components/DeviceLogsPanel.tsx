import Box from '@mui/material/Box'
import Button from '@mui/material/Button'
import CircularProgress from '@mui/material/CircularProgress'
import Divider from '@mui/material/Divider'
import Drawer from '@mui/material/Drawer'
import IconButton from '@mui/material/IconButton'
import Stack from '@mui/material/Stack'
import Typography from '@mui/material/Typography'
import CloseIcon from '@mui/icons-material/Close'
import { Link as RouterLink } from 'react-router-dom'

import { useLogsQuery } from '../api/hooks'
import { LogLevelChip } from './LogLevelChip'
import { formatTime } from '../data/demo'
import type { LogLevel } from '../data/logs'

type Props = {
  open: boolean
  deviceId: string
  deviceName: string
  title?: string
  onClose: () => void
}

function asLogLevel(level: string): LogLevel {
  if (level === 'debug' || level === 'info' || level === 'warn' || level === 'error') {
    return level
  }
  return 'info'
}

export function DeviceLogsPanel({
  open,
  deviceId,
  deviceName,
  title = 'Device logs',
  onClose,
}: Props) {
  const logsQuery = useLogsQuery(
    { device_id: deviceId || undefined, limit: 40, offset: 0 },
    open && Boolean(deviceId),
  )
  const logs = logsQuery.data?.items ?? []

  return (
    <Drawer
      anchor="right"
      open={open}
      onClose={onClose}
      PaperProps={{
        sx: {
          width: { xs: '100%', sm: 460 },
          maxWidth: '100%',
          display: 'flex',
          flexDirection: 'column',
        },
      }}
    >
      <Stack
        direction="row"
        alignItems="flex-start"
        justifyContent="space-between"
        spacing={2}
        sx={{ px: 2.5, py: 2 }}
      >
        <Box sx={{ minWidth: 0 }}>
          <Typography variant="h6" component="h2">
            {title}
          </Typography>
          <Typography variant="body2" color="text.secondary" noWrap>
            {deviceName}
          </Typography>
        </Box>
        <IconButton aria-label="Close" onClick={onClose} edge="end">
          <CloseIcon />
        </IconButton>
      </Stack>
      <Divider />

      <Box sx={{ flex: 1, overflow: 'auto', px: 2.5, py: 1.5 }}>
        {logsQuery.isLoading ? (
          <Box sx={{ display: 'flex', justifyContent: 'center', py: 4 }}>
            <CircularProgress size={28} />
          </Box>
        ) : logsQuery.isError ? (
          <Typography variant="body2" color="error" sx={{ py: 3 }}>
            {logsQuery.error instanceof Error
              ? logsQuery.error.message
              : 'Failed to load logs'}
          </Typography>
        ) : logs.length === 0 ? (
          <Typography variant="body2" color="text.secondary" sx={{ py: 3 }}>
            No recent logs for this device.
          </Typography>
        ) : (
          <Stack divider={<Divider />}>
            {logs.map((log) => (
              <Box key={log.id} sx={{ py: 1.25 }}>
                <Stack direction="row" spacing={1} alignItems="center" sx={{ mb: 0.5 }}>
                  <LogLevelChip level={asLogLevel(String(log.level))} />
                  <Typography variant="caption" color="text.secondary">
                    {log.source} · {formatTime(log.recorded_at)}
                  </Typography>
                </Stack>
                <Typography variant="body2">{log.message}</Typography>
              </Box>
            ))}
          </Stack>
        )}
      </Box>

      <Divider />
      <Stack direction="row" spacing={1} sx={{ px: 2.5, py: 1.5 }}>
        <Button
          component={RouterLink}
          to={`/logs?device=${deviceId}`}
          variant="outlined"
          fullWidth
          onClick={onClose}
        >
          Open full logs
        </Button>
        <Button variant="contained" fullWidth onClick={onClose}>
          Close
        </Button>
      </Stack>
    </Drawer>
  )
}
