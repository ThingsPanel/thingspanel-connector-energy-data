# P014 independent Linux / ThingsPanel v1.4.10 acceptance

Prepared against the official release, **not yet executed**. A manually dispatched, ephemeral GitHub-hosted Ubuntu x86_64 runner is the only allowed execution environment; no user computer's Docker, no production stack, no registry authentication, no image push and no marketplace submission. The workflow has read-only repository permissions. Source is an independent P014 repo; new P014 material license designation and release remain separate owner-controlled gates. Do not publish a lab image or ephemeral trust root.

Setup derives from P001 first-party CI commit `52aa13546897acd528160031407b09bba4eeceae`, which completed official Linux startup and enabled Agent; P001 end-to-end readback remained incomplete. This P014 test uses that proven setup only:
- Official installer tag **v1.4.10** pinned Git commit `a2c8b50b8caea78b704056494ee2a0445151c03b`; frontend 1.4.10, backend/Encore/broker 1.4.9, exact official image indexes. Root-mode native preparation fixes official Linux private file ownership without loosening permissions.
- Official signed release catalog verified against pinned installer trust; original Agent amd64 asset `plugin-connectors-v1.0.2/tp-agent-linux-amd64` verified SHA256 `baf9c6f92c012e97fe4797d029ffd16b3484ccbbcb097ff580699ccd08473656`.
- Real production Dockerfile built locally; a second **lab-only** derivative adds the ephemeral test CA public certificate to the standard system trust store. A generated short-lived IP SAN HTTPS fixture and its private key exist only inside disposable runner's private directory; no private key in image context. The nonroot fixture container runs with read-only mounts, no host ports, no capabilities. P014 restricts target addresses to the exact fixture /32. Connector image has no OCI Labels/Volumes/OnBuild. Fresh per-run catalog signed using a separate lab signing key. No production trust root or identity bypass.
- Actual API reports installed state `enabled`, health `ok`, official Agent ledger and same Docker container state checked separately.
- A fresh isolated tenant discovers four virtual sources; bind script requires plugin-produced protocol_config.device_number exactly equals discovery DeviceNumber alongside remote_id (passes it unchanged to API); backend-assigned svc-* identifier is distinct. Creates real service access, read-only device model/config, and device. Official scope sync establishes runtime route. No fabricated MQTT or DB rows.
- Actual tenant telemetry API must read the exact normalized baseline and updated values for tariff (zero then negative price), carbon kg→g, solar kW→W, and past actual carbon (latest completed only). Strict interval boundaries in UTC, unit/source/type, no-gap counts, booleans, fresh observation time, and source/market tz. History must contain both exact values in temporal order; online status must be true. The backend service implementation observed converts epoch seconds to storage milliseconds, so history is queried with seconds. Each device is then deleted by its exact trial-owned ID and rediscovered as unbound.
- Fixture anchor is reset before binding; poll interval remains 60 seconds. No real hardware, real provider connectivity or terms verification. Provider rights guards are covered by local tests, not exercised against any upstream in CI.
- Only fixed stage statements and allowlisted non-secret install identifiers/status in sanitized acceptance.txt are uploaded; no raw logs or credentials/keys/vouchers. Full success requires every actual API gate, not just image health. On failure do not infer success from earlier gates; record evidence. Teardown deletes uniquely named disposable runner project/fixture/Agent, with no access to production.

## D008 narrow Tempo addition (candidate branch only, not yet executed on stock)

The four existing generic acceptance profiles, original installer/image pins,
official Agent hash and actual native API sequence remain intact. The previously
reviewed serial acquisition helper reuses the same 20 active service refs / nine
immutable images, does not retry or substitute, and had actual acquisition
success in prior P014 candidate run 52320720277. No other provider mode from the
open PR1 is incorporated in this branch.

The optional synthetic Tempo fixture listens on HTTPS port 443 in the same
dedicated nonroot 172.31.219.240 container, Docker network alias
www.calendrier-tempo.fr, with an ephemeral certificate including the exact DNS
SAN plus the original fixture IP SAN. The candidate has the unchanged exact /32
egress allowlist; after the real install, the actual Agent-owned container ID,
DNS resolution and its allowlist must be verified before creating Tempo
accesses. No host port, real provider request, TLS bypass, private key in build
context or additional production capability. The normal TLS lab derivative
adds only the ephemeral public fixture CA.

The stock test uses two distinct synthetic owner contracts (ordinary tenant
access API, auth_type=none, no real tariffs). It must pass actual discovery and
binding, current owner-selected value and Europe/Paris 06/22→UTC interval,
source attribution, history, online, unbind and shared color-cache no duplicate
role/day request. The previous four generic current/history/recovery and unbind
gates are still required. No stock run is claimed from local Python/Go tests.
Original 22 provider fixture tests and 13 public API voucher config/hash/group/
identity parity are checked independently; no claim about new real vendors.

### D008 1.0.2 candidate package mode

The separate manually dispatched workflow build-d008-v102-candidate.yml fixes the actual merged production source 1ea8c56896980056382088bc0b9166c49cafad01 and tree 5b2539eff428e6aabb5939fd7d3084395040551b, accepts only root-reviewed main dispatch with exact approved_revision and four nonproduction paths, builds a unique candidate-only image, and verifies both registry child image configs, actual app and all license bytes. The prior build-candidate.yml remains fixed to its historical source; do not use it for this candidate. No production/latest tag or market submission is included.

After explicit review of the actual candidate evidence, dispatch acceptance-v1410.yml with exact approved main revision (approved_revision) and all three exact AMD64 candidate inputs (candidate_ref, candidate_config, candidate_app_sha256) or leave all four empty for source-only development testing. The candidate path pulls the exact immutable child, validates config/architecture/user and original app hash, adds only the public ephemeral fixture CA, verifies byte-identical app, and tests actual stock v1.4.10 Linux installation and both independent D008 synthetic owner tariffs plus four existing profiles. Its isolated test catalog version is 1.0.2 and binding sync 10s. The derivative image is never the production package. This is not vendor, real hardware or formal market acceptance.

For the separate raw-package health gate, set raw_package_install_only=true with the exact approved main revision and the same three package pins. The original immutable image is installed without a CA overlay, simulator or service binding; the actual running container image and app hash are required to match, and stock install/health must pass. Run the separate full fixture mode for actual telemetry validation. Neither mode accesses a real provider.

The earlier candidate c06a0ead191e21af1958a7056401a10b99033c73d4b5b6c4fa2a3871325cd9ce from source c37b60b remains held because it precedes the optional tomorrow contract boundary correction. The retargeted workflow verifies its unique registry tag and immutable index before and after building; it is not overwritten or reused. The approved 1.0.1 index remains unchanged.

The corrected-logic candidate f7d0fa01cdb45dd4df4e4769b69abd178e5500966495c14db492a38a3e440752 also remains held: both actual stock/current archive validators reject its exact original User10001. The new candidate restores prior formal UID/GID 65534:65534 without changing the application source, entrypoint or license inventory. Both prior held unique tags/indexes are preserved; the second held image refs/config cannot pass the stock gate even if the unchanged app hash legitimately matches.
