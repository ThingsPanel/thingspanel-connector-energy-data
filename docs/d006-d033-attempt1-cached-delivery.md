# P014 exact attempt 1 and bounded cached-delivery review

GitHub Actions run 52308259216 job 161772026825 artifact 18054109981
on e669378f3178ccb86ae3e411985c4caaad94d447: conclusion failure.
Sanitized acceptance.txt SHA256
d5f22ed583fa5e59112532d303dce3a863e188df16099deb367186dad2978203.
Actual official Linux v1.4.10 installation enabled/healthy and all ten real
tenant discovery/bind/bound discovery passed. Seven old profile baseline current
passed. D006 BrightSky and D033 region13 exact initial current/next/provenance/
intervals, corresponding history, online passed. D033 RG41 postcode initial
current/next/provenance/intervals failed. Old recovery and all unbind gates were
not reached; no full-platform, actual-provider, or exact production-image claim.
The fixture TLS test used a separate lab-only CA derivative. Raw private logs
are deliberately withheld, so the specific observed failure cause is unproven.

Independent deterministic local source diagnosis used the exact strict simulator
normal HTTPS private CA and public-name SAN over a private loopback dial target,
never a real provider. Region13 and postcode RG41 discovery identities, distinct
cached bindings and current/next 0/80 vs 10/90 passed; source sample payloads
match the exact acceptance validator. Shared rate group correctly rejected a
second request until simulated clock advance. On e669378, injecting a first
cached MQTT send failure then clearing it demonstrated same-sequence attempts
suppressed until scheduled next poll: lastSeq was advanced BEFORE successful
publish. This could explain new 600s/3600s profile behavior versus the prior
60s fixtures, but does not prove the actual CI incident. Local diagnostic log
SHA256 a82f96f9a95651b7d6a55bd55433aac6775013f442a41844fb1c1087b6d20421.

Proposed small runtime change: only definitive successful telemetry/status
publish advances lastSeq. For the same current cached observation and binding
generation, up to six total attempts no closer than 5 seconds after a failed
attempt, within a 1-minute deadline. Expired observations, canceled context,
replaced/removed binding generations and old sequence snapshots do not authorize
re-delivery. The unchanged provider scheduler still observes its existing
interval and shared limiter. No forced provider GET, no modified payload or
source observed_at on retry. QoS1 broker ACK may be uncertain or a status send
may fail after a telemetry send, so repeat delivery is possible: not exactly
once, no claim that broker ACK equals platform data storage. Definitive success
suppresses further same-sequence retries. Synthetic local tests inject failure,
verify same cached data/no extra upstream reads, bounded attempts/deadline,
stale and revoked/replaced generation suppression. Exact TLS fixture diagnostic
with fix also passed, log SHA256
419699561a65f4d4541c90b1893caa7accefba74e16bc63af76f59b432c1beb0.

Next separately reviewed run must retain all ten profile gates and add fixed
non-secret failure-class diagnostics if new current check fails; no raw values
or secrets exported. Do not blind retry CI or infer real incident cause from
this independent reproduction. Stock and formal exact production image TLS data
chain remain distinct.
