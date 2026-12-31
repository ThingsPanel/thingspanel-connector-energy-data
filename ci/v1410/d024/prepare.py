"""Offline script generator; the generated harness is HOLD until reviewed candidate pins are supplied."""
import hashlib, pathlib, re,sys
BASE_RUN='056a03a2bcd331889258a55c440a9ef5a94b5e6847133a137cd5ff115626105f'
def once(s,a,b):
    assert s.count(a)==1,a
    return s.replace(a,b)
def generate(path):
    raw=path.read_bytes()
    assert hashlib.sha256(raw).hexdigest()==BASE_RUN
    s=raw.decode().split('STAGE=actual-tenant-discovery-bind')[0]
    assert s.endswith('fi\n')
    guard="""[[ "${GITHUB_REPOSITORY:-}" == ThingsPanel/thingspanel-connector-energy-data && "${GITHUB_REF:-}" == refs/heads/tp819/p014-d024-connect-retry-smoke && "${RUNNER_ENVIRONMENT:-}" == github-hosted && "${GITHUB_EVENT_NAME:-}" == workflow_dispatch ]]
[[ "${TP819_D024_RUNTIME:-}" == 694fd9d3b8b1ca2b912a8e6695ade654408e8999 && "${TP819_D024_RUNTIME_TREE:-}" == d27d20db40f436321b56b4d8ecb2f0e125a96402 ]]
[[ "$(git rev-parse HEAD)" == "$GITHUB_SHA" && "$(git rev-parse HEAD^)" == "$TP819_D024_RUNTIME" && "$(git rev-parse HEAD^1^{tree})" == "$TP819_D024_RUNTIME_TREE" ]]
[[ -z "$(git status --porcelain)" && "${TP819_RAW_PACKAGE_ONLY:-false}" == false ]]
[[ -z "${TP819_CANDIDATE_REF:-}${TP819_CANDIDATE_CONFIG:-}${TP819_CANDIDATE_APP_SHA256:-}" ]]
[[ "${TP819_D024_CONFIG_SHA:-}" == 9e061050c80fa2fbee17ee2308292f173d2ca215c5b36e8d886d0f434a955aa2 && "$(sha256sum "$TP819_D024_CONFIG" | awk '{print $1}')" == "$TP819_D024_CONFIG_SHA" ]]
[[ "$TP819_D024_CONFIG" == "$PWD/ci/v1410/d024/config.json" ]]
[[ "$(git diff --name-only "$TP819_D024_RUNTIME" HEAD | LC_ALL=C sort)" == "$(printf '%s\n' .github/workflows/acceptance-v1410.yml ci/v1410/d024/Dockerfile.pinned ci/v1410/d024/README.md ci/v1410/d024/acceptance.py ci/v1410/d024/config.json ci/v1410/d024/fixture.py ci/v1410/d024/prepare.py ci/v1410/install.py lab/d024-simulator/main.go lab/d024-simulator/main_test.go | LC_ALL=C sort)" ]]
"""
    s=once(s,'[[ "$(id -u)" == 0 ]]','[[ "$(id -u)" == 0 ]]\n'+guard)
    s=once(s,'subjectAltName=IP:172.31.219.240,DNS:www.calendrier-tempo.fr','subjectAltName=DNS:data.fingrid.fi')
    start=s.index('PACKAGED=0\n');end=s.index('STAGE=base-app-proof',start)
    s=s[:start]+"""PACKAGED=0
STAGE=runtime-source-archive
[[ "$(sha256sum "$CI/d024/Dockerfile.pinned" | awk '{print $1}')" == PINNED_DOCKERFILE ]]
mkdir -m 700 "$BASE/private/runtime-source"
git -C "$REPO" archive "$TP819_D024_RUNTIME" | tar -xf - -C "$BASE/private/runtime-source"
note "PASS candidate exact source parent $TP819_D024_RUNTIME tree $TP819_D024_RUNTIME_TREE"
step build-production-image docker build --platform linux/amd64 -f "$CI/d024/Dockerfile.pinned" -t "$TP819_PROJECT-p014:base" "$BASE/private/runtime-source"
""".replace('PINNED_DOCKERFILE','59e73c93a867f32035081e2fbd0394c3ebd8aaf3b18f2053ee7fa6e924c36f20')+s[end:]
    s=once(s,"p['version']='1.0.2'","p['version']='1.0.0'")
    s=once(s,'./lab/simulator','./lab/d024-simulator')
    s=once(s,'--network-alias www.calendrier-tempo.fr --env P014_TEMPO_FIXTURE_ADDR=:443','--network-alias data.fingrid.fi')
    s+='''
STAGE=actual-d024-bind
note "START $STAGE"
rc=0
TP819_D024_IMAGE="$IMAGE" TP819_D024_APP_SHA="$APP_SHA" PYTHONPATH="$CI" python3 "$CI/d024/acceptance.py" bind > "$BASE/private/d024-bind.log" 2>&1 || rc=$?
grep -E '^PASS D024 fi265 (running exact local app and fixture DNS|tenant role|voucher form|access created|access voucher and tenant persisted|native model config|unbound access empty|external identity discovery|actual binding|bound service filter|official single scope refresh)$' "$BASE/private/d024-bind.log" >> "$E" || true
if ((rc)); then exit "$rc"; fi
note "PASS $STAGE"
STAGE=actual-d024-readback
note "START $STAGE"
rc=0
PYTHONPATH="$CI" python3 "$CI/d024/acceptance.py" readback > "$BASE/private/d024-readback.log" 2>&1 || rc=$?
grep -E '^(PASS|FAIL) D024 fi265 (bound discovery|baseline completed estimate and observed source end|baseline history|foreign tenant cannot read current or history|history clock=(provider-end|ingestion-or-fetch)|fixture request (repeat|older|stale|future|interval|id|negative|missing|notfound|error)|no new current or history (repeat|older|stale|future|interval|id|negative|missing|notfound|error)|zero recovery|recovery history|online|unbound discovery|unbound service filter|access deleted)$' "$BASE/private/d024-readback.log" >> "$E" || true
grep -E '^DIAG D024 fi265 (baseline-category=(pass|response-shape|credential-in-telemetry|no-current-telemetry|missing-(latest_completed_value|has_current|has_next|provider_id|source_id|metric|series_type|region|attribution|data_license|data_source_url|market_timezone|unit|source_timezone|latest_completed_from|latest_completed_to|observed_at|fetched_at)|estimate-(type|value)|availability-(type|value)|mismatch-(provider_id|source_id|metric|series_type|region|attribution|data_license|data_source_url|market_timezone|unit|source_timezone)|timestamp-(format|mismatch)-(latest_completed_from|latest_completed_to|observed_at)|fetch-storage-timestamp-format|fetched_at-range|storage-timestamp-range)|fixture-baseline=(seen|not-seen|unavailable)|fixture-rejection=(seen|not-seen)|fixture-baseline-count=(multiple|zero-or-one)|runtime-(publish|upstream)-warning=(seen|not-seen|unavailable)|stock-online=(online|not-online|unavailable)|stock-history=(nonempty|empty|unavailable))$' "$BASE/private/d024-readback.log" >> "$E" || true
if ((rc)); then exit "$rc"; fi
note "PASS $STAGE"
'''
    assert 'git -C "$REPO" archive "$TP819_D024_RUNTIME"' in s and 'docker pull --platform' not in s and 'actual-tenant-discovery-bind' not in s
    return s
if __name__=='__main__':
    assert len(sys.argv)==3
    pathlib.Path(sys.argv[2]).write_text(generate(pathlib.Path(sys.argv[1])))
