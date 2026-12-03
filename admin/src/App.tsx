import { useMemo, type ReactNode } from 'react'
import CssBaseline from '@mui/material/CssBaseline'
import { ThemeProvider } from '@mui/material/styles'
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { use$ } from '@legendapp/state/react'
import { BrowserRouter, Navigate, Route, Routes } from 'react-router-dom'

import { FleetProvider } from './fleet/FleetContext'
import { AppShell } from './layout/AppShell'
import { AlertsPage } from './pages/AlertsPage'
import { DashboardPage } from './pages/DashboardPage'
import { DeviceDetailPage } from './pages/DeviceDetailPage'
import { DevicesPage } from './pages/DevicesPage'
import { HistoryPage } from './pages/HistoryPage'
import { LogsPage } from './pages/LogsPage'
import { SettingsPage } from './pages/SettingsPage'
import { SetupPage } from './pages/SetupPage'
import { isAuthConfigured, auth$ } from './state/auth'
import { theme } from './theme/theme'

function RequireSetup({ children }: { children: ReactNode }) {
  const auth = use$(auth$)
  if (!isAuthConfigured(auth)) {
    return <Navigate to="/setup" replace />
  }
  return children
}

export default function App() {
  const queryClient = useMemo(
    () =>
      new QueryClient({
        defaultOptions: {
          queries: {
            // Per-query refetchInterval overrides this; keep a short default stale window.
            staleTime: 5_000,
            retry: 1,
            refetchOnWindowFocus: true,
          },
        },
      }),
    [],
  )

  return (
    <ThemeProvider theme={theme}>
      <CssBaseline />
      <QueryClientProvider client={queryClient}>
        <FleetProvider>
          <BrowserRouter>
            <Routes>
              <Route element={<AppShell />}>
                <Route path="setup" element={<SetupPage />} />
                <Route
                  index
                  element={
                    <RequireSetup>
                      <DashboardPage />
                    </RequireSetup>
                  }
                />
                <Route
                  path="devices"
                  element={
                    <RequireSetup>
                      <DevicesPage />
                    </RequireSetup>
                  }
                />
                <Route
                  path="devices/:deviceId"
                  element={
                    <RequireSetup>
                      <DeviceDetailPage />
                    </RequireSetup>
                  }
                />
                <Route
                  path="logs"
                  element={
                    <RequireSetup>
                      <LogsPage />
                    </RequireSetup>
                  }
                />
                <Route
                  path="alerts"
                  element={
                    <RequireSetup>
                      <AlertsPage />
                    </RequireSetup>
                  }
                />
                <Route
                  path="history"
                  element={
                    <RequireSetup>
                      <HistoryPage />
                    </RequireSetup>
                  }
                />
                <Route
                  path="settings"
                  element={
                    <RequireSetup>
                      <SettingsPage />
                    </RequireSetup>
                  }
                />
                <Route path="*" element={<Navigate to="/" replace />} />
              </Route>
            </Routes>
          </BrowserRouter>
        </FleetProvider>
      </QueryClientProvider>
    </ThemeProvider>
  )
}
