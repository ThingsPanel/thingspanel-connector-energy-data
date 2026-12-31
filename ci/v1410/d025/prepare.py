"""Derive test-only stock script from exact prior P014 stock harness. Offline generation only."""
import hashlib,pathlib,sys
HERE=pathlib.Path(__file__).resolve().parent
ROOT=HERE.parents[2]
RUNTIME='4d2fbdcc4ad363a0afea6e5fdf79ad53966362fe'
RUNTIME_TREE='fd6a05faceff4250bd5b1a748c8e2bbfe4c3d2c2'
BASE_RUN='056a03a2bcd331889258a55c440a9ef5a94b5e6847133a137cd5ff115626105f'
BASE_DOCKERFILE='0215b3f023bc2add4161aa69c63ea7f6c3819c024c881958ee7369f5f81e403a'
TEST_PATHS=(
 '.github/workflows/acceptance-v1410.yml',
 'ci/v1410/install.py',
 'ci/v1410/d025/verify_package.py',
 'ci/v1410/d025/test_verify_package.py',
 'ci/v1410/d025/README.md',
 'ci/v1410/d025/acceptance.py',
 'ci/v1410/d025/fixture.py',
 'ci/v1410/d025/prepare.py',
 'ci/v1410/d025/test_contract.py',
 'lab/d025-simulator/main.go',
 'lab/d025-simulator/main_test.go',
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
        '[[ "${GITHUB_REPOSITORY:-}" == ThingsPanel/thingspanel-connector-energy-data && "${GITHUB_REF:-}" == refs/heads/tp819/p014-d025-final-artifact-smoke && "${RUNNER_ENVIRONMENT:-}" == github-hosted && "${GITHUB_EVENT_NAME:-}" == workflow_dispatch ]]\n'
        '[[ "${TP819_D025_KIND:-}" =~ ^(public)$ ]]\n'
        '[[ "$(git rev-parse HEAD)" == "$GITHUB_SHA" && "$(git rev-parse HEAD^)" == '+RUNTIME+' && "$(git rev-parse HEAD^1^{tree})" == '+RUNTIME_TREE+' ]]\n'
        '[[ -z "$(git status --porcelain)" ]]\n'
        '[[ "$(git diff --name-only '+RUNTIME+' HEAD | LC_ALL=C sort)" == "$(printf "%s\\n" '+' '.join(repr(x) for x in TEST_PATHS)+' | LC_ALL=C sort)" ]]\n'
        '[[ "${TP819_CANDIDATE_REF:-}" == ghcr.io/thingspanel/thingspanel-connector-energy-data@${TP819_AMD64_CHILD:-} && "${TP819_RAW_PACKAGE_ONLY:-false}" == false && "${TP819_CANDIDATE_VERSION:-}" == 1.0.0 ]]'
    )
    s=once(s,'[[ "$(id -u)" == 0 ]]','[[ "$(id -u)" == 0 ]]\n'+guard)
    s=once(s,'note "P014 real platform acceptance: Linux x86_64 GitHub-hosted Docker Engine, no registry/market publication, synthetic fixtures only"','note "D025 exact artifact single-scope synthetic stock acceptance: $TP819_D025_KIND; no registry/market/vendor publication"\nnote "runtime source '+RUNTIME+'"')
    s=once(s,'subjectAltName=IP:172.31.219.240,DNS:www.calendrier-tempo.fr','subjectAltName=DNS:api.forecast.solar')
    # Keep prior exact stock installer/TLS fixture. No application build,
    # mutable fallback or source installation: only exact immutable child pull.
    start=s.index('PACKAGED=0\n')
    end=s.index('STAGE=base-app-proof',start)
    package=s[start:end]
    begin=package.index('  STAGE=verify-package-inputs')
    stop=package.index('else\n  step build-production-image')
    pin='PACKAGED=1\n'+package[begin:stop]
    s=s[:start]+pin+s[end:]
    s=once(s,"p['version']='1.0.2'","p['version']='1.0.0'") # private test label only
    s=once(s,'./lab/simulator','./lab/d025-simulator')
    s=once(s,'--network-alias www.calendrier-tempo.fr --env P014_TEMPO_FIXTURE_ADDR=:443','--network-alias api.forecast.solar --env TP819_D025_KIND="$TP819_D025_KIND"')
    # Isolated test source label 1.0.0 matches existing source-only install.py;
    # never represent it as a market artifact.
    s += '''
STAGE=actual-d025-bind
note "START $STAGE"
rc=0
TP819_D025_IMAGE="$IMAGE" TP819_D025_APP_SHA="$APP_SHA" PYTHONPATH="$CI" python3 "$CI/d025/acceptance.py" bind > "$BASE/private/d025-bind.log" 2>&1 || rc=$?
grep -E '^PASS D025 (public) (running exact local app and fixture DNS|tenant role|voucher form|access created|access voucher and tenant persisted|native model config|unbound access empty|external identity discovery|actual binding|bound service filter|official single scope refresh)$' "$BASE/private/d025-bind.log" >> "$E" || true
if ((rc)); then exit "$rc"; fi
note "PASS $STAGE"
STAGE=actual-d025-readback
note "START $STAGE"
rc=0
PYTHONPATH="$CI" python3 "$CI/d025/acceptance.py" readback > "$BASE/private/d025-readback.log" 2>&1 || rc=$?
grep -E '^(PASS|FAIL) D025 (public) (bound discovery|current forecast and provenance|history current value|online|unbound discovery|unbound service filter|access deleted|single source GET)$|^DIAG D025 (public) current-category=(no-current|provenance|period-value|time|series)$' "$BASE/private/d025-readback.log" >> "$E" || true
if ((rc)); then exit "$rc"; fi
note "PASS $STAGE"
note "PASS D025 exact source single-scope synthetic stock first-sequence acceptance $TP819_D025_KIND; NOT 503/recovery or real provider"
'''
    assert 'build-production-image' not in s and 'PASS exact immutable P014 packaged candidate' in s
    assert s.count('STAGE=actual-d025-bind')==1 and 'STAGE=actual-tempo' not in s and 'STAGE=actual-tenant-discovery-bind' not in s
    return s
if __name__=='__main__':
    assert len(sys.argv)==2
    pathlib.Path(sys.argv[1]).write_text(generate(ROOT/'ci/v1410/run.sh'))
