/** Single public reading for the DIU campus viewer (demo). */
export type DiuWeather = {
  place: string
  campus: string
  condition: 'Clear' | 'Partly cloudy' | 'Overcast' | 'Mist' | 'Drizzle'
  temperatureC: number
  feelsLikeC: number
  humidityPct: number
  pressureHpa: number
  lightLevel: number
  wind: string
  highC: number
  lowC: number
  updatedAt: string
  note: string
}

export type HourPoint = {
  hour: number
  temperatureC: number
  label: string
}

export const diu: DiuWeather = {
  place: 'DIU',
  campus: 'Daffodil International University · Ashulia',
  condition: 'Partly cloudy',
  temperatureC: 28.4,
  feelsLikeC: 30.1,
  humidityPct: 64,
  pressureHpa: 1009.2,
  lightLevel: 2840,
  wind: 'Light breeze from the southeast',
  highC: 30,
  lowC: 23,
  updatedAt: '2026-10-30T08:12:00Z',
  note: 'Warm air over campus with broken cloud moving in from the open fields.',
}

/** Demo hourly arc for the campus day. */
export const todayHours: HourPoint[] = [
  24.2, 23.8, 23.5, 23.2, 23.0, 23.4, 24.6, 26.1, 27.4, 28.4, 29.1, 29.6, 30.0,
  30.2, 29.8, 29.1, 28.2, 27.4, 26.6, 25.9, 25.3, 24.9, 24.6, 24.3,
].map((temperatureC, hour) => ({
  hour,
  temperatureC,
  label:
    hour === 0
      ? '12a'
      : hour < 12
        ? `${hour}a`
        : hour === 12
          ? '12p'
          : `${hour - 12}p`,
}))

export function formatClock(iso: string): string {
  return new Date(iso).toLocaleString(undefined, {
    weekday: 'long',
    hour: 'numeric',
    minute: '2-digit',
  })
}
