"""Generate distinct stage-only experiment; no workflow dispatch included."""
import sys
from pathlib import Path
from prepare import generate,once,RUNTIME,RUNTIME_TREE,RELEASE_PARENT,TEST_PATHS

PARENT='bab9cc1ba2e443a3818d1aa4e31aa797e68d4836'
PARENT_TREE='b3954ad9c4625406b7e30cd3dba9d408d1cbe36f'
PATCH_PATHS=('main.go','service.go','ci/v1410/d033/acceptance.py',
             'ci/v1410/d033/stage_evidence.py','ci/v1410/d033/stage_prepare.py',
             'ci/v1410/d033/test_stage_evidence.py','ci/v1410/d033/STAGE-REVIEW.md')
def build(root):
    s=generate(root/'ci/v1410/run.sh')
    s=once(s,'refs/heads/tp819/p014-d033-v104-national-smoke','refs/heads/tp819/p014-d033-v104-stage-review')
    s=once(s,'[[ "$(git rev-parse HEAD)" == "$GITHUB_SHA" && "$(git rev-parse HEAD^)" == '+RUNTIME+' && "$(git rev-parse HEAD^1^{tree})" == '+RUNTIME_TREE+' && "$(git rev-parse HEAD^^)" == '+RELEASE_PARENT+' ]]',
           '[[ "$(git rev-parse HEAD)" == "$GITHUB_SHA" && "$(git rev-parse HEAD^)" == '+PARENT+' && "$(git rev-parse HEAD^1^{tree})" == '+PARENT_TREE+' && "$(git rev-parse HEAD^^)" == '+RUNTIME+' && "$(git rev-parse HEAD^^^)" == '+RELEASE_PARENT+' ]]')
    old='[[ "$(git diff --name-only '+RUNTIME+' HEAD | LC_ALL=C sort)" == "$(printf "%s\\n" '+' '.join(repr(x) for x in TEST_PATHS)+' | LC_ALL=C sort)" ]]'
    new='[[ "$(git diff --name-only '+PARENT+' HEAD | LC_ALL=C sort)" == "$(printf "%s\\n" '+' '.join(repr(x) for x in PATCH_PATHS)+' | LC_ALL=C sort)" ]]'
    s=once(s,old,new)
    line='git -C "$REPO" archive --format=tar '+RUNTIME+' | tar -xf - -C "$BASE/private/runtime-source"'
    s=once(s,line,line+'\n# Diagnostic overlay: only reviewed source files; not a release executable.\nfor f in main.go service.go; do git -C "$REPO" show "$GITHUB_SHA:$f" > "$BASE/private/runtime-source/$f"; done')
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
    return s
if __name__=='__main__':
    assert len(sys.argv)==2
    Path(sys.argv[1]).write_text(build(Path(__file__).resolve().parents[3]))
