import { observable } from '@legendapp/state'
import { ObservablePersistLocalStorage } from '@legendapp/state/persist-plugins/local-storage'
import { syncObservable } from '@legendapp/state/sync'

export type AuthSettings = {
  apiBaseUrl: string
  apiKey: string
}

export const auth$ = observable<AuthSettings>({
  apiBaseUrl: 'http://localhost:8000',
  apiKey: '',
})

syncObservable(auth$, {
  persist: {
    name: 'weather-admin-auth',
    plugin: ObservablePersistLocalStorage,
  },
})

export function isAuthConfigured(settings: AuthSettings = auth$.get()): boolean {
  return Boolean(settings.apiBaseUrl.trim() && settings.apiKey.trim())
}

export function clearAuth() {
  auth$.apiKey.set('')
}
