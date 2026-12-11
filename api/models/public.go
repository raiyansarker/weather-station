package models

import "time"

// Public models back the unauthenticated /api/v1/public routes. Values are
// aggregated across every active station, so no device identifier, name, IP,
// SSID or key ever appears in these payloads.
//
// Plausibility is judged per metric, not per reading: a station whose barometer
// is dead still contributes temperature and humidity, and the broken metric is
// published as an explicit JSON null (or omitted from a bucket) rather than
// dragging the other two down or turning into a zero.

// PublicNetwork is the fixed network-level context returned with public
// payloads. Only Stations and StationsReporting are dynamic; StationsReporting
// counts stations that have at least one plausible live value, so it can be
// non-zero while a metric reads null.
type PublicNetwork struct {
	Name              string   `json:"name" example:"Weather Station Network"`
	Stations          int      `json:"stations" example:"3"`
	StationsReporting int      `json:"stations_reporting" example:"2"`
	Sensors           []string `json:"sensors" example:"AHT20,BMP280"`
	CadenceMinutes    int      `json:"cadence_minutes" example:"60"`
	Timezone          string   `json:"timezone" example:"Asia/Dhaka"`
}

// PublicMetricStat is one metric's live summary across stations: mean/min/max
// over each contributing station's newest valid value for that metric, plus how
// many stations contributed it. Stations may contribute different metrics.
type PublicMetricStat struct {
	Mean     float64 `json:"mean" example:"27.1"`
	Min      float64 `json:"min" example:"26.8"`
	Max      float64 `json:"max" example:"27.4"`
	Stations int     `json:"stations" example:"2"`
}

// PublicCurrent is the live network snapshot. Each metric field is a pointer
// without omitempty on purpose: a metric nobody can currently measure is an
// explicit null, so a consumer never has to guess which sensor is missing.
type PublicCurrent struct {
	// RecordedAt is the newest timestamp among the readings that actually
	// contributed; null when nothing did.
	RecordedAt          *time.Time        `json:"recorded_at" example:"2026-10-10T10:00:00Z"`
	TemperatureC        *PublicMetricStat `json:"temperature_c"`
	RelativeHumidityPct *PublicMetricStat `json:"relative_humidity_pct"`
	PressureHpa         *PublicMetricStat `json:"pressure_hpa"`
}

// PublicCurrentResponse is the body of GET /api/v1/public/current.
type PublicCurrentResponse struct {
	Network        PublicNetwork `json:"network"`
	Current        PublicCurrent `json:"current"`
	ObservingSince *time.Time    `json:"observing_since,omitempty" example:"2026-01-04T06:12:00Z"`
	Stale          bool          `json:"stale" example:"false"`
	GeneratedAt    time.Time     `json:"generated_at"`
}

// PublicBucketStat is one metric inside one bucket. Mean is the mean of the
// per-station means; Min and Max are the extremes over that metric's valid
// readings; Samples counts those readings, Rejected counts the ones dropped for
// this metric alone and Stations counts the stations that contributed it.
type PublicBucketStat struct {
	Mean     float64 `json:"mean" example:"24.4"`
	Min      float64 `json:"min" example:"19.4"`
	Max      float64 `json:"max" example:"27.1"`
	Stations int     `json:"stations" example:"2"`
	Samples  int     `json:"samples" example:"900"`
	Rejected int     `json:"rejected" example:"12"`
}

// PublicBucket is one resolved time bucket. Each metric is independently
// nullable; the bucket itself only disappears when all three are null.
type PublicBucket struct {
	Start       time.Time         `json:"start" example:"2026-12-11T00:00:00+06:00"`
	Temperature *PublicBucketStat `json:"temperature"`
	Humidity    *PublicBucketStat `json:"humidity"`
	Pressure    *PublicBucketStat `json:"pressure"`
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
