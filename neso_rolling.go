package main

import (
	"encoding/json"
	"errors"
	"net/url"
	"reflect"
	"strings"
)

const nesoRollingMarker = "/__from_utc__/"

// The previous PR1 capability is deliberately narrower here: exact historical
// NESO national/region13/RG41 opt-ins only. Do not make arbitrary provider
// paths dynamic, accept authentication, or allow downscoping reviewed profiles.
func validateNESORolling(c energyConfig, u *url.URL) error {
	if !c.RollingFromUTC && c.TimestampMode != "iso_minute" {
		if strings.Contains(u.Path, nesoRollingMarker) {
			return errors.New("rolling UTC path marker requires explicit mode")
		}
		return nil
	}
	if !c.RollingFromUTC || c.TimestampMode != "iso_minute" || c.QueryWindow != nil || strings.Count(u.Path, nesoRollingMarker) != 1 || u.RawPath != "" || u.RawQuery != "" || u.ForceQuery {
		return errors.New("NESO requires explicit rolling UTC minute path with no additional query")
	}
	expected := energyConfig{
		RollingFromUTC: true, LockAuth: true, ProviderID: "neso",
		Auth: authConfig{Type: "none"}, IntervalSeconds: c.IntervalSeconds, TimeoutSeconds: c.TimeoutSeconds,
		Timezone: "UTC", MarketTimezone: "Europe/London", TimestampMode: "iso_minute",
		Metric: "carbon_intensity", SeriesType: "forecast", InputUnit: "gCO2/kWh",
		RecordMode: "array", StartPath: "/from", EndPath: "/to", ValuePath: "/intensity/forecast",
		Attribution:   "National Energy System Operator Carbon Intensity API",
		DataLicense:   "CC BY 4.0 + API terms; no resale/endorsement",
		DataSourceURL: "https://carbonintensity.org.uk/", RateGroup: "neso",
		MinRequestGapSeconds: c.MinRequestGapSeconds,
	}
	minPoll := 600
	switch c.SourceID {
	case "neso-gb-national":
		minPoll = 3600
		expected.SourceID = c.SourceID
		expected.Region = "GB"
		expected.Endpoint = "https://api.carbonintensity.org.uk/intensity/__from_utc__/fw48h"
		expected.RecordsPath = "/data"
	case "neso-region-13":
		expected.SourceID = c.SourceID
		expected.Region = "GB-region-13"
		expected.Endpoint = "https://api.carbonintensity.org.uk/regional/intensity/__from_utc__/fw48h/regionid/13"
		expected.RecordsPath = "/data/data"
		expected.RootGuards = []responseGuard{{Path: "/data/regionid", Equals: json.RawMessage("13")}}
	case "neso-postcode-RG41":
		expected.SourceID = c.SourceID
		expected.Region = "GB-postcode-RG41"
		expected.Endpoint = "https://api.carbonintensity.org.uk/regional/intensity/__from_utc__/fw48h/postcode/RG41"
		expected.RecordsPath = "/data/data"
		expected.RootGuards = []responseGuard{{Path: "/data/postcode", Equals: json.RawMessage(`"RG41"`)}}
	default:
		return errors.New("unsupported NESO forecast scope")
	}
	if c.IntervalSeconds < minPoll || c.MinRequestGapSeconds < 60 || !reflect.DeepEqual(c, expected) {
		return errors.New("NESO rolling forecast profile override not permitted")
	}
	return nil
}
