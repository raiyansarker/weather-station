import { useMemo, useState, type MouseEvent } from 'react'
import Alert from '@mui/material/Alert'
import Box from '@mui/material/Box'
import Button from '@mui/material/Button'
import CircularProgress from '@mui/material/CircularProgress'
import Dialog from '@mui/material/Dialog'
import DialogActions from '@mui/material/DialogActions'
import DialogContent from '@mui/material/DialogContent'
import DialogContentText from '@mui/material/DialogContentText'
import DialogTitle from '@mui/material/DialogTitle'
import FormControl from '@mui/material/FormControl'
import IconButton from '@mui/material/IconButton'
import InputLabel from '@mui/material/InputLabel'
import ListItemIcon from '@mui/material/ListItemIcon'
import ListItemText from '@mui/material/ListItemText'
import Menu from '@mui/material/Menu'
import MenuItem from '@mui/material/MenuItem'
import Paper from '@mui/material/Paper'
import Select from '@mui/material/Select'
import Snackbar from '@mui/material/Snackbar'
import Stack from '@mui/material/Stack'
import Table from '@mui/material/Table'
import TableBody from '@mui/material/TableBody'
import TableCell from '@mui/material/TableCell'
import TableHead from '@mui/material/TableHead'
import TableRow from '@mui/material/TableRow'
import TextField from '@mui/material/TextField'
import Typography from '@mui/material/Typography'
import AddIcon from '@mui/icons-material/Add'
import DeleteOutlineIcon from '@mui/icons-material/DeleteOutline'
import HistoryIcon from '@mui/icons-material/History'
import MoreHorizIcon from '@mui/icons-material/MoreHoriz'
import OpenInNewIcon from '@mui/icons-material/OpenInNew'
import RestartAltIcon from '@mui/icons-material/RestartAlt'
import NetworkPingIcon from '@mui/icons-material/NetworkPing'
import { Link as RouterLink, useNavigate } from 'react-router-dom'

import {
  useDeleteDeviceMutation,
  useDevicesQuery,
  useSendCommandMutation,
} from '../api/hooks'
import type { ApiDevice } from '../api/types'
import { AddDeviceSheet } from '../components/AddDeviceSheet'
import { StatusChip } from '../components/StatusChip'
import { formatTime, type DeviceStatus } from '../data/demo'

type OnlineFilter = 'all' | DeviceStatus

function deviceStatus(d: ApiDevice): DeviceStatus {
  return d.online ? 'online' : 'offline'
}

export function DevicesPage() {
  const navigate = useNavigate()
  const devicesQuery = useDevicesQuery()
  const deleteMutation = useDeleteDeviceMutation()
  const commandMutation = useSendCommandMutation()

  const [addOpen, setAddOpen] = useState(false)
  const [toast, setToast] = useState<string | null>(null)
  const [query, setQuery] = useState('')
  const [status, setStatus] = useState<OnlineFilter>('all')
  const [menuAnchor, setMenuAnchor] = useState<null | HTMLElement>(null)
  const [menuDevice, setMenuDevice] = useState<ApiDevice | null>(null)
  const [removeTarget, setRemoveTarget] = useState<ApiDevice | null>(null)

  const devices = devicesQuery.data ?? []

  const rows = useMemo(() => {
    const q = query.trim().toLowerCase()
    return devices.filter((d) => {
      const st = deviceStatus(d)
      if (status !== 'all' && st !== status) return false
      if (!q) return true
      const hay = [d.name, d.id, d.location].join(' ').toLowerCase()
      return hay.includes(q)
    })
  }, [devices, query, status])

  function openMenu(event: MouseEvent<HTMLElement>, device: ApiDevice) {
    event.stopPropagation()
    setMenuAnchor(event.currentTarget)
    setMenuDevice(device)
  }

  function closeMenu() {
    setMenuAnchor(null)
    setMenuDevice(null)
  }

  async function runCommand(name: 'ping' | 'reboot') {
    if (!menuDevice) return
    const id = menuDevice.id
    const label = menuDevice.name
    closeMenu()
    try {
      await commandMutation.mutateAsync({ deviceId: id, body: { name } })
      setToast(`${name} sent · ${label}`)
    } catch (err) {
      setToast(err instanceof Error ? err.message : `Failed to send ${name}`)
    }
  }

  return (
    <Stack spacing={2.5}>
      <Box>
        <Stack
          direction="row"
          alignItems="center"
          justifyContent="space-between"
          spacing={2}
          sx={{ mb: 0.75 }}
        >
          <Typography variant="h5" component="h1">
            Devices
          </Typography>
          <Button variant="contained" startIcon={<AddIcon />} onClick={() => setAddOpen(true)}>
            Add device
          </Button>
        </Stack>
        <Typography variant="body2" color="text.secondary">
          Registered nodes from the admin API — open a device for readings and commands.
        </Typography>
      </Box>

      {devicesQuery.isError && (
        <Alert severity="error">
          {devicesQuery.error instanceof Error
            ? devicesQuery.error.message
            : 'Failed to load devices'}
        </Alert>
      )}

      <Stack direction={{ xs: 'column', sm: 'row' }} spacing={1.5}>
        <TextField
          size="small"
          label="Search"
          placeholder="name, id, location…"
          value={query}
          onChange={(e) => setQuery(e.target.value)}
          sx={{ minWidth: 220, flex: 1 }}
        />
        <FormControl size="small" sx={{ minWidth: 140 }}>
          <InputLabel>Status</InputLabel>
          <Select
            label="Status"
            value={status}
            onChange={(e) => setStatus(e.target.value as OnlineFilter)}
          >
            <MenuItem value="all">All statuses</MenuItem>
            <MenuItem value="online">online</MenuItem>
            <MenuItem value="offline">offline</MenuItem>
          </Select>
        </FormControl>
      </Stack>

      <Paper variant="outlined" sx={{ overflow: 'hidden' }}>
        <Box sx={{ overflow: 'auto' }}>
          {devicesQuery.isLoading ? (
            <Box sx={{ display: 'flex', justifyContent: 'center', py: 6 }}>
              <CircularProgress size={28} />
            </Box>
          ) : (
            <Table size="small">
              <TableHead>
                <TableRow>
                  <TableCell>Device</TableCell>
                  <TableCell>Status</TableCell>
                  <TableCell>Last seen</TableCell>
                  <TableCell>Location</TableCell>
                  <TableCell align="right" sx={{ width: 56 }} />
                </TableRow>
              </TableHead>
              <TableBody>
                {rows.map((d) => (
                  <TableRow
                    key={d.id}
                    hover
                    onClick={() => navigate(`/devices/${d.id}`)}
                    sx={{ cursor: 'pointer' }}
                  >
                    <TableCell sx={{ minWidth: 200 }}>
                      <Typography variant="body2" fontWeight={600}>
                        {d.name}
                      </Typography>
                      <Typography
                        variant="caption"
                        color="text.secondary"
                        display="block"
                        sx={{ fontFamily: 'ui-monospace, monospace' }}
                      >
                        {d.id}
                      </Typography>
                    </TableCell>
                    <TableCell>
                      <StatusChip status={deviceStatus(d)} />
                    </TableCell>
                    <TableCell sx={{ whiteSpace: 'nowrap' }}>
                      {d.last_seen_at ? formatTime(d.last_seen_at) : '—'}
                    </TableCell>
                    <TableCell>{d.location || '—'}</TableCell>
                    <TableCell align="right" onClick={(e) => e.stopPropagation()}>
                      <IconButton
                        size="small"
                        aria-label={`Actions for ${d.name}`}
                        onClick={(e) => openMenu(e, d)}
                      >
                        <MoreHorizIcon fontSize="small" />
                      </IconButton>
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
                        {devices.length === 0
                          ? 'No devices registered yet.'
                          : 'No devices match these filters.'}
                      </Typography>
                    </TableCell>
                  </TableRow>
                )}
              </TableBody>
            </Table>
          )}
        </Box>
      </Paper>

      <Typography variant="caption" color="text.secondary">
        {rows.length} of {devices.length} devices
      </Typography>

      <Menu
        anchorEl={menuAnchor}
        open={Boolean(menuAnchor)}
        onClose={closeMenu}
        anchorOrigin={{ vertical: 'bottom', horizontal: 'right' }}
        transformOrigin={{ vertical: 'top', horizontal: 'right' }}
      >
        <MenuItem
          onClick={() => {
            const id = menuDevice?.id
            closeMenu()
            if (id) navigate(`/devices/${id}`)
          }}
        >
          <ListItemIcon>
            <OpenInNewIcon fontSize="small" />
          </ListItemIcon>
          <ListItemText>Open</ListItemText>
        </MenuItem>
        <MenuItem
          component={RouterLink}
          to={menuDevice ? `/history?device=${menuDevice.id}` : '/history'}
          onClick={closeMenu}
        >
          <ListItemIcon>
            <HistoryIcon fontSize="small" />
          </ListItemIcon>
          <ListItemText>View history</ListItemText>
        </MenuItem>
        <MenuItem disabled={!menuDevice?.online} onClick={() => void runCommand('ping')}>
          <ListItemIcon>
            <NetworkPingIcon fontSize="small" />
          </ListItemIcon>
          <ListItemText>Ping now</ListItemText>
        </MenuItem>
        <MenuItem disabled={!menuDevice?.online} onClick={() => void runCommand('reboot')}>
          <ListItemIcon>
            <RestartAltIcon fontSize="small" />
          </ListItemIcon>
          <ListItemText>Reboot</ListItemText>
        </MenuItem>
        <MenuItem
          onClick={() => {
            const target = menuDevice
            closeMenu()
            if (target) setRemoveTarget(target)
          }}
          sx={{ color: 'error.main' }}
        >
          <ListItemIcon>
            <DeleteOutlineIcon fontSize="small" color="error" />
          </ListItemIcon>
          <ListItemText>Remove</ListItemText>
        </MenuItem>
      </Menu>

      <Dialog open={Boolean(removeTarget)} onClose={() => setRemoveTarget(null)}>
        <DialogTitle>Remove device?</DialogTitle>
        <DialogContent>
          <DialogContentText>
            Remove <strong>{removeTarget?.name}</strong> ({removeTarget?.id}) from the backend.
            Weather readings for this device will be deleted.
          </DialogContentText>
        </DialogContent>
        <DialogActions>
          <Button onClick={() => setRemoveTarget(null)} variant="outlined">
            Cancel
          </Button>
          <Button
            color="error"
            variant="contained"
            disabled={deleteMutation.isPending}
            onClick={() => {
              if (!removeTarget) return
              const target = removeTarget
              deleteMutation.mutate(target.id, {
                onSuccess: () => {
                  setToast(`Removed ${target.name}`)
                  setRemoveTarget(null)
                },
                onError: (err) => {
                  setToast(err instanceof Error ? err.message : 'Failed to remove device')
                },
              })
            }}
          >
            Remove device
          </Button>
        </DialogActions>
      </Dialog>

      <AddDeviceSheet
        open={addOpen}
        onClose={() => setAddOpen(false)}
        onAdded={(id) => {
          setToast(`Added ${id}`)
          navigate(`/devices/${id}`)
        }}
      />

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
