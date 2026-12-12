# Viewer — public station display

The page on the wall: what the station network is reading right now, and what it read
over the last month. Mobile-first, app-shaped.

Bun is the only package manager here: `bun.lock` is the lockfile and npm/yarn/pnpm
lockfiles are ignored on purpose.

```bash
bun install     # once
bun run dev     # http://localhost:3000
bun run build   # tsc -b && vite build
bun run lint    # oxlint
```

## What it shows

Only the three quantities the board actually measures:

| Metric | Sensor | Unit | Bands |
| --- | --- | --- | --- |
| Temperature | AHT20 | °C | Cool · Mild · Warm · Hot |
| Humidity | AHT20 | % | Dry · Comfortable · Humid · Very humid |
| Pressure | BMP280 | hPa | Low · Below normal · Normal · High |

No wind, UV, sunrise, cloud cover or "feels like": there is no sensor for them, so
they are not on the screen. Values are network averages, not one station's, and the API
never publishes a device identity. Condition words ("Warm · humid · pressure falling") are
derived from the readings and their bands, nothing else.

## Screens

Real routes, so a screen can be linked, bookmarked and reloaded:

| Route | Screen |
| --- | --- |
| `/` | **Now** — sky hero with the current temperature, a humidity card with a gauge, a pressure card with a 24-hour bar sparkline, the last 24 hours as a temperature curve, three stat chips, and the last eight hours hour by hour |
| `/history` | **History**, defaulting to 7 days |
| `/history/:range` | `day`, `week` or `month` |
| `/:metric` | **Metric** detail, defaulting to 7 days |
| `/:metric/:range` | `temperature`, `humidity` or `pressure`, each with `day`, `week` or `month` |

History lists high and low per day, the day's position in the range's temperature
span, mean humidity and mean pressure; the day range is an hourly table. A metric
screen carries the band chart, the share of the range spent in each band, and
min/max/mean/change. Changing the range swaps the URL, so the view survives a
reload.

## Data

Every number comes from the public, unauthenticated API
(`GET /api/v1/public/current` and `GET /api/v1/public/readings?range=…`), aggregated
across the whole station network. The client lives in `src/data/api.ts` and the feed
in `src/data/NetworkProvider.tsx`:

- TanStack Query owns the timers. `/current` is polled every 10 s so the live
  reading follows the station; each range is polled every 60 s, since hourly and
  daily buckets cannot move faster. The three range payloads are a few KB, so
  switching 24 h / 7 d / 30 d never refetches or flashes a spinner.
- Queries use `retry: false`: the next tick is the retry, and a failed poll keeps
  the last reading on screen (`stalled`) instead of blanking it.
- Base URL: `VITE_PUBLIC_API_BASE` at build time, defaulting to
  `https://api.weather.raiyansarker.com`. The API sends `Access-Control-Allow-Origin: *`,
  so a static host needs no proxy.
- Each metric is its own series. A station whose sensor fails a plausibility check
  contributes nothing to *that* metric and its readings never reach an average, so a
  dead barometer costs you pressure and leaves temperature and humidity intact.

States are explicit rather than faked: a metric no station can measure renders as
"Not reporting" (and an empty metric screen explains why), a network with no live
reading shows `—` with `0 of N stations reporting`, and a failed first read shows an
offline card with a retry. There is no bundled sample series.

## Charts

Hand-rolled SVG (`src/components/MetricChart.tsx`), no charting dependency:

- Under a day it plots the hourly buckets; above a day it plots the daily mean with the
  day's min–max as a whisker, because a week of hourly data is a sawtooth, not a trend.
- The stroke is a vertical gradient keyed to the bands, so the line changes colour as it
  crosses a threshold. The value axis is labelled with round numbers, band thresholds are
  dashed guides, and a baseline closes the plot.
- It is a real plot, not a picture: hovering or dragging snaps a crosshair to the nearest
  bucket and shows a card with the time, the value and (above a day) that bucket's range.
  The keyboard walks the same points with ←/→/Home/End/Escape, and the readout is mirrored
  into an `aria-live` region. Sparklines pass `compact` and stay inert because they sit
  inside links.
- `BandDwell` turns the same bands into the share of time spent in each one.

## Stack

React 19, Vite, Tailwind 4 (design tokens in `src/index.css`), react-router-dom 7,
framer-motion.

- **Type**: Bricolage Grotesque carries the numbers and screen titles, Figtree the
  interface, DM Mono the instrument labels (axes, timestamps, units).
- **Motion**: screens slide in the direction you moved along the tab bar, content
  arrives in a short stagger, charts draw their line, bars grow from the baseline and
  the dwell bar segments extend. `prefers-reduced-motion` turns all of it off.
- **Colour**: one hue per measured quantity (`--color-temp`, `--color-humid`,
  `--color-press`, plus `-ink` variants dark enough for small text on white) follows
  that quantity through cards, chips, charts and the tab bar.

Layout is mobile-first and capped at 30rem. From `lg` the bottom tab bar gives way to
an icon-only rail floating at the left edge, vertically centred, and the page is centred
in the space that is left, up to 70rem: Now splits into a station column beside the
cards, History becomes a table, and a Metric screen becomes a details column beside the
chart. Rail items carry their label as an `aria-label` and a hover `title`.
