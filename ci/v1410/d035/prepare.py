"""Derive test-only stock script from exact prior P014 stock harness. Offline generation only."""
import hashlib,pathlib,sys
HERE=pathlib.Path(__file__).resolve().parent
ROOT=HERE.parents[2]
RUNTIME='4d2fbdcc4ad363a0afea6e5fdf79ad53966362fe'
BASE_RUN='056a03a2bcd331889258a55c440a9ef5a94b5e6847133a137cd5ff115626105f'
BASE_DOCKERFILE='0215b3f023bc2add4161aa69c63ea7f6c3819c024c881958ee7369f5f81e403a'
TEST_PATHS=(
 '.github/workflows/acceptance-v1410.yml',
 'ci/v1410/d035/README.md',
 'ci/v1410/d035/acceptance.py',
 'ci/v1410/d035/fixture.py',
 'ci/v1410/d035/prepare.py',
 'ci/v1410/d035/test_contract.py',
 'ci/v1410/d035/package_guard.py',
 'ci/v1410/d035/package-pins.json',
 'ci/v1410/d035/test_package_guard.py',
 'lab/d035-simulator/main.go',
 'lab/d035-simulator/main_test.go',
)
def once(s,old,new):
    assert s.count(old)==1,old
    return s.replace(old,new)
def generate(run: pathlib.Path):
    raw=run.read_bytes()
    assert hashlib.sha256(raw).hexdigest()==BASE_RUN
    s=raw.decode().split('STAGE=actual-tenant-discovery-bind')[0]
    assert s.endswith('fi\n')
    guard=(
        '[[ "${GITHUB_REPOSITORY:-}" == ThingsPanel/thingspanel-connector-energy-data && "${GITHUB_REF:-}" == refs/heads/tp819/p014-d035-combined-package-stock && "${RUNNER_ENVIRONMENT:-}" == github-hosted && "${GITHUB_EVENT_NAME:-}" == workflow_dispatch ]]\n'
        '[[ "$(git rev-parse HEAD)" == "$GITHUB_SHA" && "$(git rev-parse HEAD^)" == '+RUNTIME+' ]]\n'
        '[[ "$(git diff --name-only '+RUNTIME+' HEAD | LC_ALL=C sort)" == "$(printf "%s\\n" '+' '.join(repr(x) for x in TEST_PATHS)+' | LC_ALL=C sort)" ]]\n'
        '[[ -z "${TP819_CANDIDATE_REF:-}${TP819_CANDIDATE_CONFIG:-}${TP819_CANDIDATE_APP_SHA256:-}" && "${TP819_RAW_PACKAGE_ONLY:-false}" == false ]]'
    )
    s=once(s,'[[ "$(id -u)" == 0 ]]','[[ "$(id -u)" == 0 ]]\n'+guard)
    s=once(s,'note "P014 real platform acceptance: Linux x86_64 GitHub-hosted Docker Engine, no registry/market publication, synthetic fixtures only"','note "D035 single-scope immutable combined package synthetic stock acceptance HOLD: GB-C; no registry/market/vendor publication"\nnote "combined runtime source '+RUNTIME+'"')
    s=once(s,'STAGE=release-source','''STAGE=immutable-package-identity
python3 "$CI/d035/package_guard.py" >> "$E" 2> "$BASE/private/package-identity.log"
# Pins are validated above; only fixed digest fields enter the environment.
read -r TP819_CANDIDATE_REF TP819_CANDIDATE_CONFIG TP819_CANDIDATE_APP_SHA256 < <(python3 - "$CI/d035/package-pins.json" <<'PINS'
import json,sys
p=json.load(open(sys.argv[1]));print('ghcr.io/thingspanel/thingspanel-connector-energy-data@'+p['amd64_child'],p['amd64_config'],p['amd64_app_sha256'])
PINS
)
export TP819_CANDIDATE_REF TP819_CANDIDATE_CONFIG TP819_CANDIDATE_APP_SHA256
STAGE=release-source''')
    s=once(s,'subjectAltName=IP:172.31.219.240,DNS:www.calendrier-tempo.fr','subjectAltName=DNS:api.oegb-kraken.energy')
    # Keep private ephemeral CA and platform bootstrap; immutable package only.
    start=s.index('PACKAGED=0\n')
    end=s.index('STAGE=base-app-proof',start)
    pin='''PACKAGED=1
step pull-exact-p014-candidate docker pull --platform linux/amd64 "$TP819_CANDIDATE_REF"
STAGE=verify-exact-package
[[ "$(docker image inspect "$TP819_CANDIDATE_REF" --format '{{.Id}}')" == "$TP819_CANDIDATE_CONFIG" ]]
[[ "$(docker image inspect "$TP819_CANDIDATE_REF" --format '{{.Os}}/{{.Architecture}}')" == linux/amd64 ]]
[[ "$(docker image inspect "$TP819_CANDIDATE_REF" --format '{{.Config.User}}')" == 65534:65534 ]]
docker tag "$TP819_CANDIDATE_REF" "$TP819_PROJECT-p014:base"
note "PASS exact immutable P014 package $TP819_CANDIDATE_REF config $TP819_CANDIDATE_CONFIG (test-only CA derivative follows)"
'''
    s=s[:start]+pin+s[end:]
    s=once(s,'./lab/simulator','./lab/d035-simulator')
    s=once(s,'--network-alias www.calendrier-tempo.fr --env P014_TEMPO_FIXTURE_ADDR=:443','--network-alias api.oegb-kraken.energy')
    s=once(s,'p[\'image_id\']=sys.argv[3]','p[\'image_id\']=sys.argv[3]\np[\'env\']=[\'SERVICE_SYNC_INTERVAL=10s\' if e.startswith(\'SERVICE_SYNC_INTERVAL=\') else e for e in p[\'env\']]')
    # Legacy isolated package label 1.0.2 matches unchanged install.py; no market/version claim.
    s += '''
STAGE=actual-d035-bind
note "START $STAGE"
rc=0
TP819_D035_IMAGE="$IMAGE" TP819_D035_APP_SHA="$APP_SHA" PYTHONPATH="$CI" python3 "$CI/d035/acceptance.py" bind > "$BASE/private/d035-bind.log" 2>&1 || rc=$?
grep -E '^PASS D035 (GB-C) (running exact local app and fixture DNS|tenant role|voucher form|access created|access voucher and tenant persisted|native model config|unbound access empty|external identity discovery|actual binding|bound service filter|official single scope refresh)$' "$BASE/private/d035-bind.log" >> "$E" || true
if ((rc)); then exit "$rc"; fi
note "PASS $STAGE"
STAGE=actual-d035-readback
note "START $STAGE"
rc=0
PYTHONPATH="$CI" python3 "$CI/d035/acceptance.py" readback > "$BASE/private/d035-readback.log" 2>&1 || rc=$?
grep -E '^(PASS|FAIL) D035 (GB-C) (bound discovery|current price and provenance|history current value|online|unbound discovery|unbound service filter|access deleted|single source GET)$|^DIAG D035 (GB-C) current-category=(no-current|provenance|period-value|time|series)$' "$BASE/private/d035-readback.log" >> "$E" || true
if ((rc)); then exit "$rc"; fi
note "PASS $STAGE"
note "PASS D035 exact immutable package single-scope synthetic stock first-sequence acceptance GB-C; NOT 503/recovery or real provider"
'''
    assert s.count('STAGE=actual-d035-bind')==1 and 'STAGE=actual-tempo' not in s and 'STAGE=actual-tenant-discovery-bind' not in s
    return s
if __name__=='__main__':
    assert len(sys.argv)==2
    pathlib.Path(sys.argv[1]).write_text(generate(ROOT/'ci/v1410/run.sh'))
