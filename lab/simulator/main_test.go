package main

import (
	"encoding/json"
	"net/http/httptest"
	"net/url"
	"testing"
	"time"
)

func TestStrictSyntheticFixture(t *testing.T) {
	loc, e := time.LoadLocation("Europe/Berlin")
	if e != nil {
		t.Fatal(e)
	}
	now := time.Now()
	date := now.In(loc)
	q := url.Values{"lat": {"52.52"}, "lon": {"13.4"}, "max_dist": {"15000"}, "tz": {"Europe/Berlin"}, "units": {"dwd"}, "date": {date.Format("2006-01-02")}, "last_date": {date.AddDate(0, 0, 2).Format("2006-01-02")}}
	h := strictFixture(loc)
	check := func(method, target string, code int) map[string]any {
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest(method, target, nil))
		if w.Code != code {
			t.Fatalf("%s %s: %d want %d", method, target, w.Code, code)
		}
		if code != 200 {
			return nil
		}
		var out map[string]any
		if json.Unmarshal(w.Body.Bytes(), &out) != nil {
			t.Fatal("invalid response")
		}
		return out
	}
	bright := "https://api.brightsky.dev/weather?" + q.Encode()
	body := check("GET", bright, 200)
	rows := body["weather"].([]any)
	sources := body["sources"].([]any)
	if len(rows) != 5 || len(sources) != 2 || rows[0].(map[string]any)["temperature"] != float64(99) || rows[3].(map[string]any)["temperature"] != nil {
		t.Fatal("fixture does not challenge source/null guard")
	}
	check("POST", bright, 400)
	check("GET", bright+"&date=2020-01-01", 400)
	check("GET", "https://wrong.example/weather?"+q.Encode(), 400)
	root := "https://api.carbonintensity.org.uk/regional/intensity/" + now.UTC().Truncate(30*time.Minute).Format("2006-01-02T15:04Z") + "/fw48h/"
	region := check("GET", root+"regionid/13", 200)["data"].(map[string]any)
	postcode := check("GET", root+"postcode/RG41", 200)["data"].(map[string]any)
	if region["regionid"] != float64(13) || postcode["postcode"] != "RG41" || len(region["data"].([]any)) != 3 || len(postcode["data"].([]any)) != 3 {
		t.Fatal("missing independent identity/series")
	}
	if postcode["data"].([]any)[0].(map[string]any)["intensity"].(map[string]any)["forecast"] != float64(10) {
		t.Fatal("independent postcode fixture")
	}
	check("GET", root+"regionid/12", 400)
	check("GET", root+"postcode/RG42", 400)
	check("GET", root+"regionid/13?extra=1", 400)

	for _, area := range []string{"DK1", "DK2"} {
		query := url.Values{"start": {"now"}, "startOffset": {"-PT15M"}, "filter": {`{"PriceArea":["` + area + `"]}`}}
		target := "https://api.energidataservice.dk/dataset/CO2EmisProg?" + query.Encode()
		result := check("GET", target, 200)
		rows := result["records"].([]any)
		if result["total"] != float64(8) || len(rows) != 8 || rows[0].(map[string]any)["PriceArea"] != area {
			t.Fatal("D012 exact area source")
		}
		check("GET", target+"&extra=1", 400)
	}
	priceQ := url.Values{"bzn": {"DE-LU"}, "start": {date.Format("2006-01-02")}, "end": {date.AddDate(0, 0, 1).Format("2006-01-02")}}
	target := "https://api.energy-charts.info/price?" + priceQ.Encode()
	price := check("GET", target, 200)
	if price["license_info"] != "CC BY 4.0 (creativecommons.org/licenses/by/4.0) from Bundesnetzagentur | SMARD.de" || price["price"].([]any)[1] != float64(-50) {
		t.Fatal("D014 exact licensed fixture")
	}
	check("GET", target+"&bzn=IL", 400)
}
