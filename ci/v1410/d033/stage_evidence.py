"""Disposable stock runner observer. No raw IDs, logs, payload or tokens emitted."""
import json, re, os, subprocess, sys
from pathlib import Path

STAGES=('startup','sample-mapped','sample-unavailable','publish-enter',
        'broker-or-token-missing','connect-attempt','connect-timeout',
        'connect-not-authorized','connect-failed','connect-ok','telemetry-send',
        'telemetry-uncertain','telemetry-puback','status-send','status-uncertain','status-puback')

def labels(log):
    # Go's default slog prints msg="D033STAGE fixed-label". No other
    # fields are needed. Reject substring/payload matches and extra suffixes.
    seen=set(re.findall(r'^\d{4}/\d\d/\d\d \d\d:\d\d:\d\d\s+INFO\s+D033STAGE ([a-z-]+)$|^time=\S+ level=INFO msg="D033STAGE ([a-z-]+)"$',log,re.M))
    seen={a or b for a,b in seen}
    assert 'startup' in seen, 'unverified observation'
    return {s:'seen' if s in seen else 'not-seen' for s in STAGES}

def scope_membership(services,did):
    out={}
    for principal, label in [('community-backend','platform'),('community-protocols','protocol')]:
        rows=[x for x in services if x.get('principal',{}).get('device_id')==principal]
        assert len(rows)==1 and isinstance(rows[0]['allowed_device_ids'],list)
        out[label]='present' if did in rows[0]['allowed_device_ids'] else 'absent'
    return out

def call(*args):
    return subprocess.check_output(args,stderr=subprocess.DEVNULL,text=True,timeout=20)

def epoch(service):
    cid=call('docker','compose','ps','-q',service).strip()
    assert re.fullmatch('[a-f0-9]{12,64}',cid)
    state=json.loads(call('docker','inspect','--format','{{json .State}}',cid))
    assert state['Running'] and isinstance(state['StartedAt'],str)
    return [cid,state['StartedAt']]

def runtime():
    row=json.loads(call('docker','exec','tp-agent-'+os.environ['TP819_PROJECT'],'cat','/run/agent/state/state.json.activation'))['instances']['energy-data']
    cid=row['container_id'];assert re.fullmatch('[a-f0-9]{64}',cid)
    # Use full lifetime, not a tail that can omit startup and first send.
    return labels(subprocess.check_output(['docker','logs',cid],stderr=subprocess.STDOUT,text=True,timeout=20))

def scope(phase,did):
    root=Path(os.environ['TP819_LAB_DIR']).resolve()
    assert root==Path.cwd().resolve()
    assert re.fullmatch('[0-9a-f]{8}(-[0-9a-f]{4}){3}-[0-9a-f]{12}',did)
    path=root/'config/native/broker/services.json'
    local=json.loads(path.read_text())
    result=scope_membership(local,did)
    epochs={s:epoch(s) for s in ('broker-owner','mosquitto')}
    # Read the actual owner mount; compare JSON in memory, never print it.
    mounted=json.loads(call('docker','exec',epochs['broker-owner'][0],'cat','/run/secrets/services.json'))
    result['mount']='matching' if mounted==local else 'different'
    result['restart']='pending' if (path.parent/'.scope-sync-restart.json').exists() else 'clear'
    snap=root.parent/'private'/'d033-stage-epochs.json'
    if phase=='before':
        fd=os.open(snap,os.O_WRONLY|os.O_CREAT|os.O_EXCL,0o600)
        with os.fdopen(fd,'w') as f: json.dump(epochs,f)
    else:
        prev=json.loads(snap.read_text())
        result.update({s+'-epoch':'changed' if prev[s]!=epochs[s] else 'same' for s in epochs})
    return result

def emit_scope(phase,did):
    try:
        for key,value in scope(phase,did).items():print('STAGE D033',phase,key+'='+value,flush=True)
    except Exception:print('STAGE D033',phase,'scope=unavailable',flush=True)

def emit_runtime(require=False):
    try:
        for key,value in runtime().items():print('STAGE D033 runtime',key+'='+value,flush=True)
    except Exception:
        print('STAGE D033 runtime observer=unavailable',flush=True)
        if require:raise RuntimeError('diagnostic startup observation unavailable') from None

if __name__=='__main__':
    assert len(sys.argv)==2 and sys.argv[1] in ('runtime','preflight')
    assert os.environ.get('GITHUB_ACTIONS')=='true' and os.environ.get('GITHUB_REPOSITORY')=='ThingsPanel/thingspanel-connector-energy-data'
    assert os.environ.get('GITHUB_REF')=='refs/heads/tp819/p014-d033-v104-stage-review' and os.environ.get('RUNNER_ENVIRONMENT')=='github-hosted'
    assert os.getuid()==0 and Path.cwd().resolve()==Path(os.environ['TP819_LAB_DIR'])
    emit_runtime(sys.argv[1]=='preflight')
