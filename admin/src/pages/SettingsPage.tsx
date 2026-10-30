import { useEffect, useState, type ReactNode } from 'react'
import Alert from '@mui/material/Alert'
import Box from '@mui/material/Box'
import Button from '@mui/material/Button'
import MenuItem from '@mui/material/MenuItem'
import Paper from '@mui/material/Paper'
import Snackbar from '@mui/material/Snackbar'
import Stack from '@mui/material/Stack'
import TextField from '@mui/material/TextField'
import Typography from '@mui/material/Typography'
import { use$ } from '@legendapp/state/react'

import { clearAuth, auth$ } from '../state/auth'
import { useFleet } from '../fleet/FleetContext'
import type { AppSettings } from '../data/settings'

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

export function SettingsPage() {
  const auth = use$(auth$)
  const { settings, updateSettings } = useFleet()
  const [apiBaseUrl, setApiBaseUrl] = useState(auth.apiBaseUrl)
  const [apiKey, setApiKey] = useState(auth.apiKey)
  const [draft, setDraft] = useState<AppSettings>(settings)
  const [saved, setSaved] = useState(false)

  useEffect(() => {
    setApiBaseUrl(auth.apiBaseUrl)
    setApiKey(auth.apiKey)
  }, [auth.apiBaseUrl, auth.apiKey])

  useEffect(() => {
    setDraft(settings)
  }, [settings])

  const authDirty =
    apiBaseUrl.trim().replace(/\/$/, '') !== auth.apiBaseUrl.replace(/\/$/, '') ||
    apiKey !== auth.apiKey
  const unitsDirty =
    draft.temperatureUnit !== settings.temperatureUnit ||
    draft.pressureUnit !== settings.pressureUnit
  const dirty = authDirty || unitsDirty

  function handleSave() {
    if (authDirty) {
      auth$.set({
        apiBaseUrl: apiBaseUrl.trim().replace(/\/$/, ''),
        apiKey: apiKey.trim(),
      })
    }
    if (unitsDirty) {
      updateSettings({
        ...settings,
        temperatureUnit: draft.temperatureUnit,
        pressureUnit: draft.pressureUnit,
      })
    }
    setSaved(true)
  }

  function handleReset() {
    setApiBaseUrl(auth.apiBaseUrl)
    setApiKey(auth.apiKey)
    setDraft(settings)
  }

  return (
    <Stack spacing={2.5} maxWidth={560}>
      <Box>
        <Typography variant="h5" component="h1" sx={{ mb: 0.75 }}>
          Settings
        </Typography>
        <Typography variant="body2" color="text.secondary">
          API connection is stored in this browser (Legend State + localStorage).
        </Typography>
      </Box>

      {dirty && (
        <Alert
          severity="info"
          action={
            <Stack direction="row" spacing={1}>
              <Button color="inherit" size="small" onClick={handleReset}>
                Discard
              </Button>
              <Button color="inherit" size="small" variant="outlined" onClick={handleSave}>
                Save
              </Button>
            </Stack>
          }
        >
          You have unsaved settings changes.
        </Alert>
      )}

      <Section
        title="API connection"
        description="Base URL and admin master password used for /api/v1/admin."
      >
        <TextField
          label="API URL"
          fullWidth
          size="small"
          value={apiBaseUrl}
          onChange={(e) => setApiBaseUrl(e.target.value)}
        />
        <TextField
          label="Admin API key"
          type="password"
          fullWidth
          size="small"
          value={apiKey}
          onChange={(e) => setApiKey(e.target.value)}
        />
        <Button
          color="inherit"
          variant="outlined"
          onClick={() => {
            clearAuth()
          }}
        >
          Sign out (clear key)
        </Button>
      </Section>

      <Section title="Units" description="How readings appear in charts and tables.">
        <TextField
          select
          label="Temperature"
          fullWidth
          size="small"
          value={draft.temperatureUnit}
          onChange={(e) =>
            setDraft((prev) => ({
              ...prev,
              temperatureUnit: e.target.value as 'c' | 'f',
            }))
          }
        >
          <MenuItem value="c">Celsius (°C)</MenuItem>
          <MenuItem value="f">Fahrenheit (°F)</MenuItem>
        </TextField>
        <TextField
          select
          label="Pressure"
          fullWidth
          size="small"
          value={draft.pressureUnit}
          onChange={(e) =>
            setDraft((prev) => ({
              ...prev,
              pressureUnit: e.target.value as 'hpa' | 'inhg',
            }))
          }
        >
          <MenuItem value="hpa">hPa</MenuItem>
          <MenuItem value="inhg">inHg</MenuItem>
        </TextField>
      </Section>

      <Stack direction="row" spacing={1.5}>
        <Button variant="contained" disabled={!dirty} onClick={handleSave}>
          Save settings
        </Button>
        <Button disabled={!dirty} onClick={handleReset}>
          Discard
        </Button>
      </Stack>

      <Snackbar
        open={saved}
        autoHideDuration={2500}
        onClose={() => setSaved(false)}
        message="Settings saved"
        anchorOrigin={{ vertical: 'bottom', horizontal: 'center' }}
      />
    </Stack>
  )
}
