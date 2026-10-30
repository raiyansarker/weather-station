import { useState, type FormEvent } from 'react'
import Alert from '@mui/material/Alert'
import Box from '@mui/material/Box'
import Button from '@mui/material/Button'
import Stack from '@mui/material/Stack'
import TextField from '@mui/material/TextField'
import Typography from '@mui/material/Typography'
import WbCloudyIcon from '@mui/icons-material/WbCloudy'
import { use$ } from '@legendapp/state/react'

import { apiFetch } from '../api/client'
import { auth$ } from '../state/auth'

type Props = {
  onConnected?: () => void
}

export function ConnectionPage({ onConnected }: Props) {
  const auth = use$(auth$)
  const [apiBaseUrl, setApiBaseUrl] = useState(auth.apiBaseUrl || 'http://localhost:8000')
  const [apiKey, setApiKey] = useState(auth.apiKey)
  const [error, setError] = useState<string | null>(null)
  const [saving, setSaving] = useState(false)

  async function handleSubmit(e: FormEvent) {
    e.preventDefault()
    const url = apiBaseUrl.trim().replace(/\/$/, '')
    const key = apiKey.trim()
    if (!url || !key) {
      setError('API URL and admin key are required.')
      return
    }

    setSaving(true)
    setError(null)

    const previous = auth$.get()
    auth$.set({ apiBaseUrl: url, apiKey: key })

    try {
      await apiFetch('/api/v1/admin/devices')
      onConnected?.()
    } catch (err) {
      auth$.set(previous)
      setError(
        err instanceof Error
          ? err.message
          : 'Could not reach the admin API with these credentials.',
      )
    } finally {
      setSaving(false)
    }
  }

  return (
    <Box
      sx={{
        minHeight: '100vh',
        display: 'flex',
        alignItems: 'center',
        justifyContent: 'center',
        px: 2,
        background:
          'radial-gradient(1200px 600px at 10% -10%, rgba(56, 120, 200, 0.18), transparent), linear-gradient(180deg, #f4f6f8 0%, #e8eef4 100%)',
      }}
    >
      <Box
        component="form"
        onSubmit={(e) => void handleSubmit(e)}
        sx={{
          width: '100%',
          maxWidth: 420,
          p: { xs: 3, sm: 4 },
          bgcolor: '#fff',
          borderRadius: 2,
          border: '1px solid',
          borderColor: 'divider',
        }}
      >
        <Stack spacing={2.5}>
          <Stack direction="row" spacing={1.25} alignItems="center">
            <WbCloudyIcon sx={{ color: 'text.primary' }} />
            <Typography variant="h5" component="h1" fontWeight={600} sx={{ fontSize: 22 }}>
              Weather Admin
            </Typography>
          </Stack>

          <Typography variant="body2" color="text.secondary">
            Connect with the API base URL and the master password from the server{' '}
            <Box component="span" sx={{ fontFamily: 'ui-monospace, monospace' }}>
              config.yaml
            </Box>
            .
          </Typography>

          {error && <Alert severity="error">{error}</Alert>}

          <TextField
            label="API URL"
            fullWidth
            required
            value={apiBaseUrl}
            onChange={(e) => setApiBaseUrl(e.target.value)}
            placeholder="http://localhost:8000"
            autoComplete="url"
          />
          <TextField
            label="Admin API key"
            type="password"
            fullWidth
            required
            value={apiKey}
            onChange={(e) => setApiKey(e.target.value)}
            placeholder="master password"
            autoComplete="current-password"
          />

          <Button type="submit" variant="contained" size="large" disabled={saving}>
            {saving ? 'Connecting…' : 'Connect'}
          </Button>
        </Stack>
      </Box>
    </Box>
  )
}
