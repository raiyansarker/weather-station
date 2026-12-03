package fleetlog

import (
	"context"
	"encoding/json"
	"log"
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/raiyan/weather-station/api/database"
)

func Entry(ctx context.Context, q *database.Queries, level, source, message string, deviceID *string, fields map[string]any) {
	if q == nil {
		return
	}
	if fields == nil {
		fields = map[string]any{}
	}
	raw, err := json.Marshal(fields)
	if err != nil {
		raw = []byte(`{}`)
	}
	var dev pgtype.Text
	if deviceID != nil {
		dev = pgtype.Text{String: *deviceID, Valid: true}
	}
	_, err = q.InsertDeviceLog(ctx, database.InsertDeviceLogParams{
		RecordedAt: pgtype.Timestamptz{Time: time.Now().UTC(), Valid: true},
		DeviceID:   dev,
		Level:      level,
		Source:     source,
		Message:    message,
		Fields:     string(raw),
	})
	if err != nil {
		log.Printf("fleetlog: insert %s/%s: %v", source, level, err)
	}
}
