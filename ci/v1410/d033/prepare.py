"""Derive test-only stock script from exact prior P014 stock harness. Offline generation only."""
import hashlib,pathlib,sys
HERE=pathlib.Path(__file__).resolve().parent
ROOT=HERE.parents[2]
RUNTIME='b75839d03deb3d5b4d7d506ec7720eb7aae1977c'
RUNTIME_TREE='51e66d96065d3365d51d90d30259e5b938dd4cc4'
RELEASE_PARENT='971769fbe3b1ae28517da1e49425bed099b33c8e'
BASE_RUN='056a03a2bcd331889258a55c440a9ef5a94b5e6847133a137cd5ff115626105f'
BASE_DOCKERFILE='0215b3f023bc2add4161aa69c63ea7f6c3819c024c881958ee7369f5f81e403a'
TEST_PATHS=(
 '.github/workflows/acceptance-v1410.yml',
 'ci/v1410/d033/README.md',
 'ci/v1410/d033/acceptance.py',
 'ci/v1410/d033/fixture.py',
 'ci/v1410/d033/prepare.py',
 'ci/v1410/d033/test_contract.py',
 'lab/d033-simulator/main.go',
 'lab/d033-simulator/main_test.go',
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
        '[[ "${GITHUB_REPOSITORY:-}" == ThingsPanel/thingspanel-connector-energy-data && "${GITHUB_REF:-}" == refs/heads/tp819/p014-d033-v104-scoped-smoke && "${RUNNER_ENVIRONMENT:-}" == github-hosted && "${GITHUB_EVENT_NAME:-}" == workflow_dispatch ]]\n'
        '[[ "${TP819_D033_KIND:-}" =~ ^(region13|RG41)$ ]]\n'
        '[[ "$(git rev-parse HEAD)" == "$GITHUB_SHA" && "$(git rev-parse HEAD^)" == '+RUNTIME+' && "$(git rev-parse HEAD^1^{tree})" == '+RUNTIME_TREE+' && "$(git rev-parse HEAD^^)" == '+RELEASE_PARENT+' ]]\n'
        '[[ "$(git diff --name-only '+RUNTIME+' HEAD | LC_ALL=C sort)" == "$(printf "%s\\n" '+' '.join(repr(x) for x in TEST_PATHS)+' | LC_ALL=C sort)" ]]\n'
        '[[ -z "$(git status --porcelain)" ]]\n'
        '[[ -z "${TP819_CANDIDATE_REF:-}${TP819_CANDIDATE_CONFIG:-}${TP819_CANDIDATE_APP_SHA256:-}" && "${TP819_RAW_PACKAGE_ONLY:-false}" == false ]]'
    )
    s=once(s,'[[ "$(id -u)" == 0 ]]','[[ "$(id -u)" == 0 ]]\n'+guard)
    s=once(s,'note "P014 real platform acceptance: Linux x86_64 GitHub-hosted Docker Engine, no registry/market publication, synthetic fixtures only"','note "D033 single-scope source-only synthetic stock acceptance HOLD: $TP819_D033_KIND; no registry/market/vendor publication"\nnote "runtime source '+RUNTIME+' tree '+RUNTIME_TREE+'"')
    s=once(s,'subjectAltName=IP:172.31.219.240,DNS:www.calendrier-tempo.fr','subjectAltName=DNS:api.carbonintensity.org.uk')
    # Keep private ephemeral CA and platform bootstrap, remove package mode
    # entirely. Exact source tree from reviewed runtime parent, not test head.
    start=s.index('PACKAGED=0\n')
    end=s.index('STAGE=base-app-proof',start)
    pin='''PACKAGED=0
STAGE=exact-source-build
mkdir -m 700 "$BASE/private/runtime-source"
git -C "$REPO" archive --format=tar '''+RUNTIME+''' | tar -xf - -C "$BASE/private/runtime-source"
printf '%s  %s\\n' "'''+BASE_DOCKERFILE+'''" "$BASE/private/runtime-source/Dockerfile" | sha256sum -c --status
python3 - "$BASE/private/runtime-source/Dockerfile" "$BASE/private/runtime.Dockerfile" <<'PINDOCKER'
from pathlib import Path
import sys
s=Path(sys.argv[1]).read_text()
for old,new in (('FROM golang:1.22-alpine AS build','FROM docker.io/library/golang@sha256:1699c10032ca2582ec89a24a1312d986a3f094aed3d5c1147b19880afe40e052 AS build'),('FROM alpine:3.20','FROM docker.io/library/alpine@sha256:d9e853e87e55526f6b2917df91a2115c36dd7c696a35be12163d44e6e2a4b6bc')):
    assert s.count(old)==1
    s=s.replace(old,new)
Path(sys.argv[2]).write_text(s)
PINDOCKER
printf '%s  %s\\n' 59e73c93a867f32035081e2fbd0394c3ebd8aaf3b18f2053ee7fa6e924c36f20 "$BASE/private/runtime.Dockerfile" | sha256sum -c --status
step build-production-image docker build --platform linux/amd64 -f "$BASE/private/runtime.Dockerfile" -t "$TP819_PROJECT-p014:base" "$BASE/private/runtime-source"
note "PASS runtime exact source archive and previously verified 1.0.4 Dockerfile base index digests; local candidate build only"
'''
    s=s[:start]+pin+s[end:]
    s=once(s,'./lab/simulator','./lab/d033-simulator')
    s=once(s,'--network-alias www.calendrier-tempo.fr --env P014_TEMPO_FIXTURE_ADDR=:443','--network-alias api.carbonintensity.org.uk --env TP819_D033_KIND="$TP819_D033_KIND"')
    s=once(s,'p[\'image_id\']=sys.argv[3]','p[\'image_id\']=sys.argv[3]\np[\'env\']=[\'SERVICE_SYNC_INTERVAL=10s\' if e.startswith(\'SERVICE_SYNC_INTERVAL=\') else e for e in p[\'env\']]')
    # Isolated test source label 1.0.0 matches existing source-only install.py;
    # never represent it as a market artifact.
    s += '''
save_d033_diag(){
  grep -E '^DIAG D033 '"$TP819_D033_KIND"' (current-category=(no-current|response-shape|readback-error|provenance|period-value|time|series|pass)|fixture-(accepted|rejected)-count=(zero|one|multiple|unavailable)|runtime-(publish|upstream)-warning=(seen-in-tail|not-seen-in-tail|unavailable)|mqtt-stage=not-instrumented|stock-(current|history)=(matched-rows|no-matched-rows|unavailable)|stock-online=(online|not-online|unavailable)|stock-scope=(matching-bound|not-matching|unavailable))$' "$1" >> "$E" || true
}
STAGE=actual-d033-bind
note "START $STAGE"
rc=0
TP819_D033_IMAGE="$IMAGE" TP819_D033_APP_SHA="$APP_SHA" PYTHONPATH="$CI" python3 "$CI/d033/acceptance.py" bind > "$BASE/private/d033-bind.log" 2>&1 || rc=$?
grep -E '^PASS D033 '"$TP819_D033_KIND"' (running exact local app and fixture DNS|tenant role|voucher form|access created|access voucher and tenant persisted|native model config|unbound access empty|external identity discovery|actual binding|bound service filter|official single scope refresh)$' "$BASE/private/d033-bind.log" >> "$E" || true
if ((rc)); then
  PYTHONPATH="$CI" python3 "$CI/d033/acceptance.py" diagnostics > "$BASE/private/d033-bind-diagnostics.log" 2>&1 || true
  save_d033_diag "$BASE/private/d033-bind-diagnostics.log"
  exit "$rc"
fi
note "PASS $STAGE"
STAGE=actual-d033-readback
note "START $STAGE"
rc=0
PYTHONPATH="$CI" python3 "$CI/d033/acceptance.py" readback > "$BASE/private/d033-readback.log" 2>&1 || rc=$?
grep -E '^(PASS|FAIL) D033 '"$TP819_D033_KIND"' (bound discovery|current forecast and provenance|history current value|online|unbound discovery|unbound service filter|access deleted|single source GET)$' "$BASE/private/d033-readback.log" >> "$E" || true
save_d033_diag "$BASE/private/d033-readback.log"
if ((rc)); then
  PYTHONPATH="$CI" python3 "$CI/d033/acceptance.py" diagnostics > "$BASE/private/d033-readback-diagnostics.log" 2>&1 || true
  save_d033_diag "$BASE/private/d033-readback-diagnostics.log"
  exit "$rc"
fi
note "PASS $STAGE"
note "PASS D033 exact source single-scope synthetic stock first-sequence acceptance $TP819_D033_KIND; NOT 503/recovery or real provider"
'''
    assert s.count('STAGE=actual-d033-bind')==1 and 'STAGE=actual-tempo' not in s and 'STAGE=actual-tenant-discovery-bind' not in s
    return s
if __name__=='__main__':
    assert len(sys.argv)==2
    pathlib.Path(sys.argv[1]).write_text(generate(ROOT/'ci/v1410/run.sh'))
