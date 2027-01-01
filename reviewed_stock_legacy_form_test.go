package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	sdk "github.com/thingspanel/device-connector-sdk-go"
)

// Exact CE v1.4.9 upstream request shape (SVCR), current SDK v1.1.0
// route, and combined provider handler. No actual sockets or platform call.
func TestReviewedStockLegacySVCRForm(t *testing.T) {
	info := sdk.ConnectorInfo{ServiceIdentifier: "energy-data"}
	srv := sdk.NewServer(info, newHandler(info))
	rr := httptest.NewRecorder()
	srv.ServeHTTP(rr, httptest.NewRequest(http.MethodGet, "/api/v1/form/config?protocol_type=energy-data&device_type=&form_type=SVCR", nil))
	if rr.Code != http.StatusOK {
		t.Fatal("SDK response failed")
	}
	var result struct {
		Code int `json:"code"`
		Data []struct {
			DataKey     string `json:"dataKey"`
			Type        string `json:"type"`
			Placeholder string `json:"placeholder"`
			Validate    struct {
				Type     string `json:"type"`
				Required bool   `json:"required"`
			} `json:"validate"`
		} `json:"data"`
	}
	if e := json.Unmarshal(rr.Body.Bytes(), &result); e != nil || result.Code != 200 {
		t.Fatal("SDK returned wrong SVCR dialect", e)
	}
	count := 0
	for _, f := range result.Data {
		if f.DataKey == "energy_config" {
			count++
			if f.Type != "input" || f.Validate.Type != "string" || !f.Validate.Required || !strings.Contains(f.Placeholder, "D014/DE-LU") || !strings.Contains(f.Placeholder, "D008") {
				t.Fatal("required legacy string input and selectors absent")
			}
		}
	}
	if count != 1 {
		t.Fatal("energy_config element missing or duplicated")
	}
	t.Log("exact legacy SVCR response data: one energy_config input; validate.type string; validate.required true; D008 and D014/DE-LU descriptions preserved")
}
