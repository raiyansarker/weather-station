package models

import "time"

// Public models back the unauthenticated /api/v1/public routes. Values are
// aggregated across every active station, so no device identifier, name, IP,
// SSID or key ever appears in these payloads.

// PublicNetwork is the fixed network-level context returned with public
// payloads. Only Stations and StationsReporting are dynamic; StationsReporting
// counts stations whose live reading passed the plausibility filter.
type PublicNetwork struct {
	Name              string   `json:"name" example:"Weather Station Network"`
	Stations          int      `json:"stations" example:"3"`
	StationsReporting int      `json:"stations_reporting" example:"2"`
	Sensors           []string `json:"sensors" example:"AHT20,BMP280"`
	CadenceMinutes    int      `json:"cadence_minutes" example:"60"`
	Timezone          string   `json:"timezone" example:"Asia/Dhaka"`
}

// PublicStat is a mean/min/max summary across stations.
type PublicStat struct {
	Mean float64 `json:"mean" example:"28.7"`
	Min  float64 `json:"min" example:"28.1"`
	Max  float64 `json:"max" example:"29.4"`
}

// PublicCurrent is the live network snapshot: each reporting station
// contributes exactly one value (its newest reading inside the live window) and
// the stat summarises those per-station values. The three stat fields and
// RecordedAt are omitted when no station is reporting, so a stale response
// never carries misleading zeroes.
type PublicCurrent struct {
	RecordedAt          *time.Time  `json:"recorded_at,omitempty" example:"2026-10-10T10:00:00Z"`
	TemperatureC        *PublicStat `json:"temperature_c,omitempty"`
	RelativeHumidityPct *PublicStat `json:"relative_humidity_pct,omitempty"`
	PressureHpa         *PublicStat `json:"pressure_hpa,omitempty"`
	Stations            int         `json:"stations" example:"2"`
}

// PublicCurrentResponse is the body of GET /api/v1/public/current.
type PublicCurrentResponse struct {
	Network        PublicNetwork `json:"network"`
	Current        PublicCurrent `json:"current"`
	ObservingSince *time.Time    `json:"observing_since,omitempty"`
	Stale          bool          `json:"stale" example:"false"`
	GeneratedAt    time.Time     `json:"generated_at"`
}

// PublicBucketStat is one metric inside one bucket. Mean is the mean of the
// per-station means (each station counts once); Min and Max are the extremes
// over the bucket's raw readings.
type PublicBucketStat struct {
	Mean float64 `json:"mean" example:"27.4"`
	Min  float64 `json:"min" example:"23.8"`
	Max  float64 `json:"max" example:"31.0"`
}

// PublicBucket is one resolved time bucket. Buckets with no valid readings are
// omitted entirely.
type PublicBucket struct {
	Start    time.Time `json:"start" example:"2026-10-04T00:00:00+06:00"`
	Stations int       `json:"stations" example:"2"`
	// Samples counts the readings that were aggregated; Rejected counts the
	// ones dropped as implausible. Both cover only stations that had at least
	// one valid reading in this bucket: a station whose whole bucket is
	// implausible contributes no row, so its readings appear in neither count.
	Samples     int              `json:"samples" example:"47"`
	Rejected    int              `json:"rejected" example:"3"`
	Temperature PublicBucketStat `json:"temperature"`
	Humidity    PublicBucketStat `json:"humidity"`
	Pressure    PublicBucketStat `json:"pressure"`
}

// PublicReadingsResponse is the body of GET /api/v1/public/readings.
type PublicReadingsResponse struct {
	Range       string         `json:"range" example:"week"`
	Resolution  string         `json:"resolution" example:"daily"`
	Timezone    string         `json:"timezone" example:"Asia/Dhaka"`
	From        time.Time      `json:"from"`
	To          time.Time      `json:"to"`
	GeneratedAt time.Time      `json:"generated_at"`
	Buckets     []PublicBucket `json:"buckets"`
}
