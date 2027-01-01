"""Derive test-only stock script from exact prior P014 stock harness. Offline generation only."""
import hashlib,pathlib,sys,re
HERE=pathlib.Path(__file__).resolve().parent
ROOT=HERE.parents[2]
RUNTIME='b75839d03deb3d5b4d7d506ec7720eb7aae1977c'
RUNTIME_TREE='51e66d96065d3365d51d90d30259e5b938dd4cc4'
RELEASE_PARENT='971769fbe3b1ae28517da1e49425bed099b33c8e'
SCOPED_PARENT='a59bf9bde4b164e10b5cdbc174c5c97df6cd63f4'
SCOPED_TREE='19efe005877aeb55fa89283433f469db5acde42f'
COMBINED_PATHS=('.github/workflows/acceptance-v1410.yml','ci/v1410/d033/README.md','ci/v1410/d033/acceptance.py','ci/v1410/d033/prepare.py','ci/v1410/d033/test_contract.py')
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
        '[[ "${GITHUB_REPOSITORY:-}" == ThingsPanel/thingspanel-connector-energy-data && "${GITHUB_REF:-}" == refs/heads/tp819/p014-d033-v104-combined-uninstrumented-smoke && "${RUNNER_ENVIRONMENT:-}" == github-hosted && "${GITHUB_EVENT_NAME:-}" == workflow_dispatch ]]\n'
        '[[ "${TP819_D033_KIND:-}" =~ ^(national|region13|RG41)$ ]]\n'
        '[[ "$(git rev-parse HEAD)" == "$GITHUB_SHA" && "$(git rev-parse HEAD^)" == '+SCOPED_PARENT+' && "$(git rev-parse '+SCOPED_PARENT+'^{tree})" == '+SCOPED_TREE+' && "$(git rev-parse '+SCOPED_PARENT+'^)" == '+RUNTIME+' && "$(git rev-parse '+RUNTIME+'^{tree})" == '+RUNTIME_TREE+' && "$(git rev-parse '+RUNTIME+'^)" == '+RELEASE_PARENT+' ]]\n'
        '[[ "$(git diff --name-only '+RUNTIME+' '+SCOPED_PARENT+ ' | LC_ALL=C sort)" == "$(printf "%s\\n" '+' '.join(repr(x) for x in TEST_PATHS)+' | LC_ALL=C sort)" ]]\n'
        '[[ "$(git diff --name-only '+SCOPED_PARENT+' HEAD | LC_ALL=C sort)" == "$(printf "%s\\n" '+' '.join(repr(x) for x in COMBINED_PATHS)+' | LC_ALL=C sort)" ]]\n'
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
    prefix,rest=s.split('STAGE=initialization\n',1)
    # Exact fixed pre-receipt guard categories, no raw/private log export.
    labels=('host','uid','lane','kind','ancestry','scoped-paths','combined-paths','clean','configuration','project','isolation')
    lines=prefix.splitlines();guards=[i for i,x in enumerate(lines) if x.startswith('[[')]
    assert len(guards)==len(labels),guards
    tags=dict(zip(guards,labels));out=[]
    for i,x in enumerate(lines):
        if i in tags:
            label=tags[i]
            out.extend(['INIT_GATE='+label,x,'printf "INIT D033 %s=pass\\n" "$INIT_GATE"'])
        elif x=='umask 077':
            out.extend([x,'INIT_GATE=host',r"""trap 'printf "INIT D033 %s=fail\n" "$INIT_GATE"' ERR"""])
        elif x=='RAW_ONLY=0':out.extend(['INIT_GATE=package-mode',x])
        elif x=='REPO=$(pwd -P)':out.extend(['printf "INIT D033 package-mode=pass\\n"','INIT_GATE=receipt',x])
        else:out.append(x)
    out.extend(['printf "INIT D033 receipt=pass\\n"','trap - ERR'])
    return '\n'.join(out)+'\nSTAGE=initialization\n'+rest

# The prior stock harness receipt is private. Only these full-line static
# categories from the exact lane may leave the disposable runner.
_STAGES=('initialization','release-source','fetch-official-release','release-commit',
 'prepare-isolated-stack','native-prepare','compose-isolation','native-private-file-ownership',
 'pull-official-images','native-bootstrap','start-official-stack','verify-official-platform',
 'platform-version','official-agent-verification','official-signed-catalog','official-catalog-pin',
 'official-agent-download','official-agent-checksum','prepare-synthetic-tls','fixture-ca','fixture-csr',
 'fixture-cert','exact-source-build','build-production-image','base-app-proof','build-local-image',
 'verify-test-ca-app-identity','image-policy','lab-signing-key','lab-public-root','lab-sign-catalog',
 'lab-verify-catalog','build-simulator','start-simulator','start-official-agent','actual-install',
 'actual-d033-bind','actual-d033-readback')
def sanitize(kind,text):
    assert kind in ('national','region13','RG41')
    scope=re.escape(kind)
    diag=r'DIAG D033 '+scope+r' (current-category=(no-current|response-shape|readback-error|provenance|period-value|time|series|pass)|fixture-(accepted|rejected)-count=(zero|one|multiple|unavailable)|mqtt-stage=not-instrumented|stock-(current|history)=(matched-rows|no-matched-rows|unavailable)|stock-online=(online|not-online|unavailable)|stock-scope=(matching-bound|not-matching|unavailable))'
    gate=r'(PASS|FAIL) D033 '+scope+r' (running exact local app and fixture DNS|tenant role|voucher form|access created|access voucher and tenant persisted|native model config|unbound access empty|external identity discovery|actual binding|bound service filter|official single scope refresh|bound discovery|current forecast and provenance|history current value|online|unbound discovery|unbound service filter|access deleted|single source GET)'
    allowed=tuple(re.compile(x) for x in (diag,gate,
        r'(START|PASS) ('+'|'.join(_STAGES)+')',
        r'FAIL ('+'|'.join(_STAGES)+r') exit=[0-9]{1,3} \(private logs withheld; no later acceptance gates claimed\)',
        r'source [0-9a-f]{40}',
        r'runtime source '+RUNTIME+r' tree '+RUNTIME_TREE,
        r'PASS fixture CA derived image retains exact base app SHA256 [0-9a-f]{64}; not release image',
        r'PASS local image sha256:[0-9a-f]{64} linux/amd64; no labels/volumes/onbuild',
        r'PASS pinned release tag/commit a2c8b50b8caea78b704056494ee2a0445151c03b',
        r'PASS runtime exact source archive and previously verified 1.0.4 Dockerfile base index digests; local candidate build only',
        r'PASS D033 exact source single-scope synthetic stock first-sequence acceptance '+scope+r'; NOT 503/recovery or real provider'))
    return '\n'.join(line for line in text.splitlines() if any(p.fullmatch(line) for p in allowed))
if __name__=='__main__':
    if len(sys.argv)==4 and sys.argv[1]=='--sanitize':
        try:result=sanitize(sys.argv[2],pathlib.Path(sys.argv[3]).read_text())
        except (OSError,UnicodeError):result=''
        print(result or 'FAIL exact source receipt unavailable')
    else:
        assert len(sys.argv)==2
        pathlib.Path(sys.argv[1]).write_text(generate(ROOT/'ci/v1410/run.sh'))
