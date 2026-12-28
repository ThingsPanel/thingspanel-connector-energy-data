"""Offline assertions of original P014 profile guard and mapping contracts.
No client credentials, provider access, or platform mutation.
"""
import json
from pathlib import Path
from urllib.parse import urlsplit, parse_qs

root = Path(__file__).resolve().parents[2] / "provider-configs/v1"
for region in ("DK1", "DK2"):
    base = root / "D012-energinet-co2" / region.lower()
    c = json.loads(base.with_suffix(".json").read_text())["energy_config"]
    f = json.loads(base.with_suffix(".fixture.json").read_text())
    u = urlsplit(c["endpoint"])
    q = parse_qs(u.query)
    assert u.scheme == "https" and u.netloc == "api.energidataservice.dk"
    assert u.path == "/dataset/CO2EmisProg"
    assert json.loads(q["filter"][0]) == {"PriceArea": [region]}
    assert c["region"] == region and c["series_type"] == "forecast"
    assert c["duration_seconds"] == 300 and c["input_unit"] == "gCO2/kWh" and c["timezone"] == "UTC"
    assert c["auth"] == {"type": "none"} and c["interval_seconds"] >= 900
    assert c["min_request_gap_seconds"] >= 300 and c["data_license"] == "CC BY 4.0"
    assert c["root_guards"] == [{"path": "/dataset", "equals": "CO2EmisProg"}]
    assert c["record_guards"] == [{"path": "/PriceArea", "equals": region}]
    assert f["synthetic"] is True and all(r["PriceArea"] == region for r in f["response"]["records"])
    print("PASS", region, "offline configuration and synthetic fixture")

base = root / "D014-energy-charts" / "de-lu"
c = json.loads(base.with_suffix(".json").read_text())["energy_config"]
f = json.loads(base.with_suffix(".fixture.json").read_text())
u = urlsplit(c["endpoint"])
assert u.scheme == "https" and u.netloc == "api.energy-charts.info" and u.path == "/price"
assert parse_qs(u.query) == {"bzn": ["DE-LU"]}
assert c["region"] == "DE-LU" and c["record_mode"] == "parallel_arrays"
assert c["duration_seconds"] == 900 and c["input_unit"] == "EUR/MWh"
assert c["market_timezone"] == "Europe/Berlin" and c["interval_seconds"] >= 3600
assert c["min_request_gap_seconds"] >= 60 and "CC BY 4.0" in c["data_license"]
assert {tuple(sorted(g.items())) for g in c["root_guards"]} == {
    tuple(sorted({"path": "/unit", "equals": "EUR / MWh"}.items())),
    tuple(sorted({"path": "/deprecated", "equals": False}.items())),
    tuple(sorted({"path": "/license_info", "contains": "CC BY 4.0"}.items())),
    tuple(sorted({"path": "/license_info", "contains": "Bundesnetzagentur | SMARD.de"}.items())),
}
assert f["synthetic"] is True and len(f["response"]["unix_seconds"]) == len(f["response"]["price"])
assert 0 in f["response"]["price"] and min(f["response"]["price"]) < 0
print("PASS DE-LU offline configuration and synthetic fixture")
