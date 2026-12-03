import { useEffect, useState, type FormEvent, type ReactNode } from 'react'
import Alert from '@mui/material/Alert'
import Box from '@mui/material/Box'
import Button from '@mui/material/Button'
import Paper from '@mui/material/Paper'
import Snackbar from '@mui/material/Snackbar'
import Stack from '@mui/material/Stack'
import TextField from '@mui/material/TextField'
import Typography from '@mui/material/Typography'
import { use$ } from '@legendapp/state/react'
import { useNavigate } from 'react-router-dom'

import { apiFetch } from '../api/client'
import { auth$, clearAuth, isAuthConfigured } from '../state/auth'

function Section({
  title,
  description,
  children,
}: {
  title: string
  description: string
  children: ReactNode
}) {
  return (
    <Paper variant="outlined" sx={{ p: 2.5 }}>
      <Typography variant="subtitle1" gutterBottom>
        {title}
      </Typography>
      <Typography variant="body2" color="text.secondary" sx={{ mb: 2 }}>
        {description}
      </Typography>
      <Stack spacing={1.75}>{children}</Stack>
    </Paper>
  )
}

export function SetupPage() {
  const auth = use$(auth$)
  const navigate = useNavigate()
  const configured = isAuthConfigured(auth)
  const [apiBaseUrl, setApiBaseUrl] = useState(auth.apiBaseUrl || 'http://localhost:8000')
  const [apiKey, setApiKey] = useState(auth.apiKey)
  const [error, setError] = useState<string | null>(null)
  const [saving, setSaving] = useState(false)
  const [saved, setSaved] = useState(false)

  useEffect(() => {
    setApiBaseUrl(auth.apiBaseUrl || 'http://localhost:8000')
    setApiKey(auth.apiKey)
  }, [auth.apiBaseUrl, auth.apiKey])

  const dirty =
    apiBaseUrl.trim().replace(/\/$/, '') !== (auth.apiBaseUrl || '').replace(/\/$/, '') ||
    apiKey !== auth.apiKey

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
      setSaved(true)
      if (!configured) {
        navigate('/devices', { replace: true })
      }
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

  function handleReset() {
    setApiBaseUrl(auth.apiBaseUrl || 'http://localhost:8000')
    setApiKey(auth.apiKey)
    setError(null)
  }

  return (
    <Stack component="form" onSubmit={(e) => void handleSubmit(e)} spacing={2.5} maxWidth={560}>
      <Box>
        <Typography variant="h5" component="h1" sx={{ mb: 0.75 }}>
          Setup
        </Typography>
        <Typography variant="body2" color="text.secondary">
          {configured
            ? 'Update how Weather Admin reaches the Go backend.'
            : 'Connect Weather Admin to your API before managing devices.'}
        </Typography>
      </Box>

      {error && <Alert severity="error">{error}</Alert>}

      {dirty && !error && (
        <Alert
          severity="info"
          action={
            <Stack direction="row" spacing={1}>
              <Button color="inherit" size="small" onClick={handleReset}>
                Discard
              </Button>
              <Button color="inherit" size="small" variant="outlined" type="submit" disabled={saving}>
                {saving ? 'Saving…' : 'Save'}
              </Button>
            </Stack>
          }
        >
          You have unsaved setup changes.
        </Alert>
      )}

      <Section
        title="API connection"
        description="Base URL and the ADMIN_MASTER_PASSWORD from the server .env."
      >
        <TextField
          label="API URL"
          fullWidth
          size="small"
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
          size="small"
          required
          value={apiKey}
          onChange={(e) => setApiKey(e.target.value)}
          placeholder="master password"
          autoComplete="current-password"
        />
      </Section>

      <Stack direction="row" spacing={1.5} flexWrap="wrap" useFlexGap>
        <Button type="submit" variant="contained" disabled={saving || (!dirty && configured)}>
          {saving ? 'Connecting…' : configured ? 'Save connection' : 'Connect'}
        </Button>
        {configured && dirty && (
          <Button variant="outlined" onClick={handleReset}>
            Discard
          </Button>
        )}
        {configured && (
          <Button
            color="error"
            variant="outlined"
            onClick={() => {
              clearAuth()
              setApiKey('')
              setError(null)
            }}
          >
            Clear key
          </Button>
        )}
      </Stack>

      <Snackbar
        open={saved}
        autoHideDuration={2500}
        onClose={() => setSaved(false)}
        message="Connection saved"
        anchorOrigin={{ vertical: 'bottom', horizontal: 'center' }}
      />
    </Stack>
  )
}
