import { useMemo } from 'react'
import CssBaseline from '@mui/material/CssBaseline'
import { ThemeProvider } from '@mui/material/styles'
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { use$ } from '@legendapp/state/react'
import { BrowserRouter, Navigate, Route, Routes } from 'react-router-dom'

import { FleetProvider } from './fleet/FleetContext'
import { AppShell } from './layout/AppShell'
import { ConnectionPage } from './pages/ConnectionPage'
import { DashboardPage } from './pages/DashboardPage'
import { DeviceDetailPage } from './pages/DeviceDetailPage'
import { DevicesPage } from './pages/DevicesPage'
import { HistoryPage } from './pages/HistoryPage'
import { LogsPage } from './pages/LogsPage'
import { SettingsPage } from './pages/SettingsPage'
import { isAuthConfigured, auth$ } from './state/auth'
import { theme } from './theme/theme'

export default function App() {
  const auth = use$(auth$)
  const configured = isAuthConfigured(auth)
  const queryClient = useMemo(
    () =>
      new QueryClient({
        defaultOptions: {
          queries: {
            staleTime: 10_000,
            retry: 1,
            refetchOnWindowFocus: false,
          },
        },
      }),
    [],
  )

  return (
    <ThemeProvider theme={theme}>
      <CssBaseline />
      <QueryClientProvider client={queryClient}>
        {!configured ? (
          <ConnectionPage />
        ) : (
          <FleetProvider>
            <BrowserRouter>
              <Routes>
                <Route element={<AppShell />}>
                  <Route index element={<DashboardPage />} />
                  <Route path="devices" element={<DevicesPage />} />
                  <Route path="devices/:deviceId" element={<DeviceDetailPage />} />
                  <Route path="logs" element={<LogsPage />} />
                  <Route path="history" element={<HistoryPage />} />
                  <Route path="settings" element={<SettingsPage />} />
                  <Route path="*" element={<Navigate to="/" replace />} />
                </Route>
              </Routes>
            </BrowserRouter>
          </FleetProvider>
        )}
      </QueryClientProvider>
    </ThemeProvider>
  )
}
