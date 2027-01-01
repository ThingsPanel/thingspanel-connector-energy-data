"""Generate stage-only experiment for exact, manually approved diagnostic workflow."""
import sys,re
from pathlib import Path
from prepare import generate,once,RUNTIME,RUNTIME_TREE,RELEASE_PARENT,TEST_PATHS

PARENT='bab9cc1ba2e443a3818d1aa4e31aa797e68d4836'
PARENT_TREE='b3954ad9c4625406b7e30cd3dba9d408d1cbe36f'
CANDIDATE='47206b19a784658c6d58b27d09b359693a46dac1'
CANDIDATE_TREE='9b45438dd64bff1d85d7a1de6d0c7511b77889a1'
WORKFLOW_PARENT='773f7e0f57ab1f2246efe715590171ccb93f965d'
WORKFLOW_TREE='16f04fb737e8849c00a77627348460d30b81b057'
CORRECTION_PATHS=('.github/workflows/acceptance-v1410.yml','ci/v1410/d033/stage_prepare.py','ci/v1410/d033/test_stage_evidence.py','ci/v1410/d033/STAGE-REVIEW.md')
FOLLOWUP_PATHS=('.github/workflows/acceptance-v1410.yml','ci/v1410/d033/stage_prepare.py','ci/v1410/d033/test_stage_evidence.py','ci/v1410/d033/test_contract.py','ci/v1410/d033/STAGE-REVIEW.md')
PATCH_PATHS=('main.go','service.go','ci/v1410/d033/acceptance.py',
             'ci/v1410/d033/stage_evidence.py','ci/v1410/d033/stage_prepare.py',
             'ci/v1410/d033/test_stage_evidence.py','ci/v1410/d033/STAGE-REVIEW.md')
def build(root):
    s=generate(root/'ci/v1410/run.sh')
    s=once(s,'refs/heads/tp819/p014-d033-v104-national-smoke','refs/heads/tp819/p014-d033-v104-stage-review')
    s=once(s,'[[ "$(git rev-parse HEAD)" == "$GITHUB_SHA" && "$(git rev-parse HEAD^)" == '+RUNTIME+' && "$(git rev-parse HEAD^1^{tree})" == '+RUNTIME_TREE+' && "$(git rev-parse HEAD^^)" == '+RELEASE_PARENT+' ]]',
           '[[ "$(git rev-parse HEAD)" == "$GITHUB_SHA" && "$(git rev-parse HEAD^)" == '+WORKFLOW_PARENT+' && "$(git rev-parse '+WORKFLOW_PARENT+'^{tree})" == '+WORKFLOW_TREE+' && "$(git rev-parse '+WORKFLOW_PARENT+'^)" == '+CANDIDATE+' && "$(git rev-parse '+CANDIDATE+'^{tree})" == '+CANDIDATE_TREE+' && "$(git rev-parse '+CANDIDATE+'^)" == '+PARENT+' && "$(git rev-parse '+PARENT+'^{tree})" == '+PARENT_TREE+' && "$(git rev-parse '+PARENT+'^)" == '+RUNTIME+' && "$(git rev-parse '+RUNTIME+'^{tree})" == '+RUNTIME_TREE+' && "$(git rev-parse '+RUNTIME+'^)" == '+RELEASE_PARENT+' ]]')
    old='[[ "$(git diff --name-only '+RUNTIME+' HEAD | LC_ALL=C sort)" == "$(printf "%s\\n" '+' '.join(repr(x) for x in TEST_PATHS)+' | LC_ALL=C sort)" ]]'
    new='[[ "$(git diff --name-only '+PARENT+' '+CANDIDATE+' | LC_ALL=C sort)" == "$(printf "%s\\n" '+' '.join(repr(x) for x in PATCH_PATHS)+' | LC_ALL=C sort)" ]]\n'
    new+='[[ "$(git diff --name-only '+CANDIDATE+' '+WORKFLOW_PARENT+' | LC_ALL=C sort)" == "$(printf "%s\\n" '+' '.join(repr(x) for x in FOLLOWUP_PATHS)+' | LC_ALL=C sort)" ]]\n'
    new+='[[ "$(git diff --name-only '+WORKFLOW_PARENT+' HEAD | LC_ALL=C sort)" == "$(printf "%s\\n" '+' '.join(repr(x) for x in CORRECTION_PATHS)+' | LC_ALL=C sort)" ]]'
    s=once(s,old,new)
    line='git -C "$REPO" archive --format=tar '+RUNTIME+' | tar -xf - -C "$BASE/private/runtime-source"'
    s=once(s,line,line+'\n# Diagnostic overlay: only reviewed source files; not a release executable.\nfor f in main.go service.go; do git -C "$REPO" show "'+CANDIDATE+':$f" > "$BASE/private/runtime-source/$f"; done')
    s=once(s,'PASS runtime exact source archive and previously verified 1.0.4 Dockerfile base index digests; local candidate build only','PASS original source archive plus two diagnostic-only source overlays; no release parity claim')
    s=once(s,'STAGE=actual-d033-bind\nnote "START $STAGE"','''STAGE=diagnostic-logging-preflight
note "START $STAGE"
# Mandatory proof of observable startup BEFORE allocating binding/provider request.
PYTHONPATH="$CI" python3 "$CI/d033/stage_evidence.py" preflight >"$BASE/private/d033-stage-preflight.log" 2>&1
grep -x 'STAGE D033 runtime startup=seen' "$BASE/private/d033-stage-preflight.log" >> "$E"
note "PASS $STAGE"
STAGE=actual-d033-bind
note "START $STAGE"''')
    # Both bind and post-run receipts, even failures. Finite regex exact line only.
    s=once(s,'if ((rc)); then\n  PYTHONPATH="$CI" python3 "$CI/d033/acceptance.py" diagnostics > "$BASE/private/d033-bind-diagnostics.log"', '''grep -E '^STAGE D033 (before|after) ((platform|protocol)=(present|absent)|mount=(matching|different)|restart=(pending|clear)|(broker-owner|mosquitto)-epoch=(changed|same)|scope=unavailable)$' "$BASE/private/d033-bind.log" >> "$E" || true
if ((rc)); then
  PYTHONPATH="$CI" python3 "$CI/d033/acceptance.py" diagnostics > "$BASE/private/d033-bind-diagnostics.log"''')
    runtime = '''PYTHONPATH="$CI" python3 "$CI/d033/stage_evidence.py" runtime > "$BASE/private/d033-stage-runtime.log" 2>&1 || true
grep -E '^STAGE D033 runtime ((startup|sample-mapped|sample-unavailable|publish-enter|broker-or-token-missing|connect-attempt|connect-timeout|connect-not-authorized|connect-failed|connect-ok|telemetry-send|telemetry-uncertain|telemetry-puback|status-send|status-uncertain|status-puback)=(seen|not-seen)|observer=unavailable)$' "$BASE/private/d033-stage-runtime.log" >> "$E" || true'''
    s=once(s,'save_d033_diag "$BASE/private/d033-readback.log"','save_d033_diag "$BASE/private/d033-readback.log"\n'+runtime)
    s=once(s,'save_d033_diag "$BASE/private/d033-bind-diagnostics.log"','save_d033_diag "$BASE/private/d033-bind-diagnostics.log"\n'+runtime)
    s=once(s,'PASS D033 exact source single-scope synthetic stock first-sequence acceptance','PASS D033 diagnostic-only source single-scope synthetic stock first-sequence acceptance')
    s=once(s,'|mqtt-stage=not-instrumented|','|')
    # A guard failure occurs before the old receipt exists. Emit only fixed
    # category markers into the private console (outer runner filters them).
    prefix,rest=s.split('STAGE=initialization\n',1)
    labels=('host','uid','lane','kind','ancestry','candidate-paths','workflow-paths','correction-paths','clean','configuration','project','isolation','package-mode')
    lines=prefix.splitlines(); guards=[i for i,x in enumerate(lines) if x.startswith('[[')]
    assert len(guards)==len(labels)-1,guards
    tags=dict(zip(guards,labels))
    out=[]
    for i,x in enumerate(lines):
        if i in tags:
            label=tags[i]
            out.extend(['INIT_GATE='+label,x,'printf "INIT D033 %s=pass\\n" "$INIT_GATE"'])
        elif x=='umask 077':
            out.extend([x,'INIT_GATE=host',r"""trap 'printf "INIT D033 %s=fail\n" "$INIT_GATE"' ERR"""])
        elif x=='RAW_ONLY=0':
            out.extend(['INIT_GATE=package-mode',x])
        elif x=='REPO=$(pwd -P)':
            out.extend(['printf "INIT D033 package-mode=pass\\n"','INIT_GATE=receipt',x])
        else:out.append(x)
    out.extend(['printf "INIT D033 receipt=pass\\n"','trap - ERR'])
    s='\n'.join(out)+'\nSTAGE=initialization\n'+rest
    return s
# Final allowlist: inherited stock evidence file does not go to the artifact
# directly. Only fixed diagnostic statements, known stage names and validated
# immutable build hashes are allowed. Any unmatched line is silently discarded.
_STAGE_NAMES=('initialization','release-source','fetch-official-release','release-commit',
 'prepare-isolated-stack','native-prepare','compose-isolation','native-private-file-ownership',
 'pull-official-images','native-bootstrap','start-official-stack','verify-official-platform',
 'platform-version','official-agent-verification','official-signed-catalog','official-catalog-pin',
 'official-agent-download','official-agent-checksum','prepare-synthetic-tls','fixture-ca','fixture-csr',
 'fixture-cert','exact-source-build','build-production-image','base-app-proof','build-local-image',
 'verify-test-ca-app-identity','image-policy','lab-signing-key','lab-public-root','lab-sign-catalog',
 'lab-verify-catalog','build-simulator','start-simulator','start-official-agent','actual-install',
 'diagnostic-logging-preflight','actual-d033-bind','actual-d033-readback')
_SCOPE=r'STAGE D033 (before|after) ((platform|protocol)=(present|absent)|mount=(matching|different)|restart=(pending|clear)|(broker-owner|mosquitto)-epoch=(changed|same)|scope=unavailable)'
_RUNTIME=r'STAGE D033 runtime ((startup|sample-mapped|sample-unavailable|publish-enter|broker-or-token-missing|connect-attempt|connect-timeout|connect-not-authorized|connect-failed|connect-ok|telemetry-send|telemetry-uncertain|telemetry-puback|status-send|status-uncertain|status-puback)=(seen|not-seen)|observer=unavailable)'
_DIAG=r'DIAG D033 national (current-category=(no-current|response-shape|readback-error|provenance|period-value|time|series|pass)|fixture-(accepted|rejected)-count=(zero|one|multiple|unavailable)|runtime-(publish|upstream)-warning=(seen-in-tail|not-seen-in-tail|unavailable)|stock-(current|history)=(matched-rows|no-matched-rows|unavailable)|stock-online=(online|not-online|unavailable)|stock-scope=(matching-bound|not-matching|unavailable))'
_GATE=r'(PASS|FAIL) D033 national (running exact local app and fixture DNS|tenant role|voucher form|access created|access voucher and tenant persisted|native model config|unbound access empty|external identity discovery|actual binding|bound service filter|official single scope refresh|bound discovery|current forecast and provenance|history current value|online|unbound discovery|unbound service filter|access deleted|single source GET)'
_ALLOW=tuple(re.compile(p) for p in (_SCOPE,_RUNTIME,_DIAG,_GATE,
 r'(START|PASS) ('+'|'.join(_STAGE_NAMES)+')',
 r'FAIL ('+'|'.join(_STAGE_NAMES)+r') exit=[0-9]{1,3} \(private logs withheld; no later acceptance gates claimed\)',
 r'source [0-9a-f]{40}',r'PASS fixture CA derived image retains exact base app SHA256 [0-9a-f]{64}; not release image',
 r'PASS local image sha256:[0-9a-f]{64} linux/amd64; no labels/volumes/onbuild',
 r'PASS pinned release tag/commit a2c8b50b8caea78b704056494ee2a0445151c03b',
 r'PASS original source archive plus two diagnostic-only source overlays; no release parity claim',
 r'PASS D033 diagnostic-only source single-scope synthetic stock first-sequence acceptance national; NOT 503/recovery or real provider'))
def sanitize(text):
    return '\n'.join(x for x in text.splitlines() if any(p.fullmatch(x) for p in _ALLOW))
if __name__=='__main__':
    if len(sys.argv)==3 and sys.argv[1]=='--sanitize':
        try:
            result=sanitize(Path(sys.argv[2]).read_text())
        except (OSError,UnicodeError):
            result=''
        print(result or 'FAIL diagnostic receipt unavailable')
    else:
        assert len(sys.argv)==2
        Path(sys.argv[1]).write_text(build(Path(__file__).resolve().parents[3]))
