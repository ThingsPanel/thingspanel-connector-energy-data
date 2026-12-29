# D008 Tempo opt-in local candidate (not merged, not deployed)

Narrow D008-only port of ee1d9e3428802743c67cfd12342e640fcb269857 onto
current public main 00f341ec0cf8a70d6e42e69eb4b0d73fdb11ef7c. Existing
draft P014 PR1/PR2 and signed public 1.0.1 unchanged. No other unshipped
provider modes are incorporated. No vendor call or new remote CI dispatched.
This is first-party scoped implementation reusing the verified previous Kit
PR14 e57ebbb offline interval contract (civil 06/22 Europe/Paris, UTC explicit
intervals, no default real EDF prices). It does not copy external software or
price tables, and does not create another plugin/repo or revive any template PR.

## Native operator form (no default values)

The native energy_config textarea schema accepts an exact JSON object with only
source_id and tempo_contract. Choose a unique nonpersonal source identifier.
tempo_contract has exactly unit (EUR/kWh TTC), valid_from and valid_until
(explicit RFC3339 offset instants, maximum 366 days), prices with exactly
BLEU, BLANC, ROUGE and numeric hp, hc each. All six prices must be explicitly
provided from the operator's actual authorized contract; acceptable numeric
range 0..1000 EUR/kWh TTC is only an input sanity bound, not a suggested or
confirmed price. No supplier defaults. Contract must be currently effective
and completely cover all retained intervals, otherwise no price schedule.
Unknown/conflicting fields, duplicate/case alias fields, auth credentials,
custom endpoint, source/profile, rate, timezone or price-mode overrides
rejected. Both standard textarea string and exact object forms parse. On existing stock frontend v1.4.10 the page overwrites auth_type with manual/auto, which this guarded selector correctly rejects. Use the ordinary authenticated ServiceAccess API with outer auth_type=none only after a release and platform gate; do not claim the current GUI works.
Synthetic test-only fictional voucher with empty standard auth controls is
389 bytes, well below CE 999-byte service-access limit. User must replace all
price and validity placeholders with actual verified contract information:

    {
      "source_id": "tempo-owner-profile",
      "tempo_contract": {
        "unit": "EUR/kWh TTC",
        "valid_from": "your RFC3339 effective instant",
        "valid_until": "your RFC3339 end instant",
        "prices": {
          "BLEU":  {"hp": null, "hc": null},
          "BLANC": {"hp": null, "hc": null},
          "ROUGE": {"hp": null, "hc": null}
        }
      }
    }

Null values intentionally rejected; no private contract prices prefilled.
No export/redelivery of user rates outside the normal tenant bound telemetry.
Source identity distinct per intended contract; operator is responsible for
verified rate changes and validity times. Not a billing engine, actual meter,
fixed fee, tax calculation, cost estimate including consumption or price advice.
The single-GET CLI probe deliberately rejects D008 instead of bypassing its
shared SDK poll/cache. Use native service access discovery/binding only after
separate release approval.

## Fixed provider sources and timing

Source is independent Calendrier Tempo, not an official supplier endpoint:
https://www.calendrier-tempo.fr/api-tempo (anonymous public JSON, CC BY4.0
color/calendar data only, source link and attribution required).
https://www.calendrier-tempo.fr/a-propos notes reasonable use and intensive
use/partnership contact. No data resale or central public proxy use in this
candidate; operator-deployment and cross-process shared quota remain separate.
Use normal HTTPS, existing guarded target CIDRs, no user API key, no plaintext,
no redirect or trust bypass. Three exact hardcoded GET URLs only:
- /api/history?days=2 before 06:00 when previous exact civil-day color not
  already cached fresh from the prior today receipt. Only bounded historical
  rows, no future history inferred, reject duplicate/conflicting dates.
- /api/today exact current Europe/Paris civil date and known colour/code.
- /api/tomorrow only after Paris 11:00, exact next civil date and status ok;
  unavailable/code0 unknown, no new forecast, early pre-signal or future history.

RTE official next-day reference 10:30 D-1:
https://services-rte.com/fr/visualisez-les-donnees-publiees-par-rte/calendrier-des-offres-de-fourniture-de-type-tempo.html
EDF advice official color publication from 11:00 and contract meter indication:
https://particulier.edf.fr/fr/accueil/gestion-contrat/options/tempo.html .
Third-party reported color is never claimed as direct RTE signature or
contractual meter evidence. Source response provider tariff fields ignored,
all six actual rates operator-supplied. Paris local 06:00–22:00 HP and
22:00–next day 06:00 HC; the prior day governs midnight–06:00. Convert each
boundary individually using IANA zone, not fixed 24/8h durations (DST night
7/9h). Unknown/no current color means no current value, not zero/fabricated
future; source conflicts fail closed, missing data omitted; no interpolation.
Attribution field records source (link in data_source_url), TTC user rates
and separate CC BY4.0 color-calendar license. UTC intervals, source/market
timezone both Europe/Paris; fetched_at/observed_at use oldest included
conservative actual fetch-start timestamp, not official issuance time.
Change disclosure includes transformation and omission.

## Shared cache, bounded acquisition, failure rules

Exact provider-only branch; existing generic provider path unchanged.
One per-handler shared anonymous receipt cache (three bounded roles) shared by
distinct contract states; consumer prices not stored in feed, groupKey includes
full contract. At most one real GET per update; no sleep/burst in discovery.
Each role attempted at most one/hour for same target date, and existing
process-wide 60s shared limiter across roles. A previous exact fresh today
receipt may be reused across midnight rather than redundant history GET.
No provider request on cache hit, canceled/expired contract, or rate pause.
Receipt expires strictly at one hour; same source observation not relabeled
fresh while cache valid, no new publish seq if unchanged. On malformed/failed
source role, discard that role and pause further feed calls at least 3600s
from response/failure, honoring longer valid Retry-After; independent other
fresh possible colors retained without invented current. Strict bounded
64KiB response/duplicate JSON rejection; unknown source information fails
closed. Only documented endpoints, no vendor predictor fields used.
The process limiter is not a global cross-process/site policy; reasonable use,
shared owner deployment and supplier terms require separate operation.

## Local evidence and release boundaries

Local race tests include compact selector normal form 389 bytes, case aliases/
unknown overrides/auth/invalid rates/expiry, true shared feed simultaneous
contracts and distinct prices, exact request paths, no extra network on cache,
midnight previous receipt reuse, 7/9h DST, known tomorrow only after 11,
missing/invalid/cross-conflicting data, long valid Retry-After, stale/expired
or canceled no extra GET, and SDK handler discovery→bind→telemetry callback
with distinct source identities. Normal TLS synthetic private fixture using
exact source host and ephemeral CA on loopback passes, untrusted CA rejected;
no real provider call, account, subscription, real data or production TLS
image claim. This is local code/synthetic proof only. Prior 22 published fixture regressions and 13 API examples retained; 17 unshipped compact D012/D014 profile mode and PR1 changes are not imported here. New authorized stock exact-candidate platform/normal supplier TLS
and actual confirmed user contract/data rights, new image signing/release/
market review are separate gates. Do not merge or publish solely from these tests.
