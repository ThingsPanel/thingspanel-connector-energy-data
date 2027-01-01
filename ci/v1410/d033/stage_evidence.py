"""Disposable stock runner observer. No raw IDs, logs, payload or tokens emitted."""
import hashlib, json, re, os, subprocess, sys, tempfile
from pathlib import Path

STAGES=('startup','sample-mapped','sample-unavailable','publish-enter',
        'broker-or-token-missing','connect-attempt','connect-timeout',
        'connect-not-authorized','connect-failed','connect-ok','telemetry-send',
        'telemetry-uncertain','telemetry-puback','status-send','status-uncertain','status-puback')

def labels(raw):
    # Exact versioned snapshot, finite labels, strict order and values.
    # No free-form strings, duplicate keys or payload-bearing fields.
    assert isinstance(raw,bytes) and 0<len(raw)<=1024 and raw.endswith(b'\n')
    lines=raw.decode('ascii').split('\n')
    assert len(lines)==len(STAGES)+2 and lines[0]=='D033-STAGE-V1' and lines[-1]==''
    out={}
    for label,line in zip(STAGES,lines[1:-1]):
        assert line in (label+'=seen',label+'=not-seen')
        out[label]=line.split('=',1)[1]
    assert out['startup']=='seen'
    return out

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

def runtime(preflight=False):
    root=Path(os.environ['TP819_LAB_DIR']).resolve()
    assert root==Path.cwd().resolve()
    project=os.environ['TP819_PROJECT']
    assert re.fullmatch(r'tp819-ci-[0-9]+-[0-9]+',project) and root.parent.name==project
    expected_image=os.environ['TP819_D033_IMAGE'];expected_app=os.environ['TP819_D033_APP_SHA']
    assert re.fullmatch(r'sha256:[a-f0-9]{64}',expected_image) and re.fullmatch(r'[a-f0-9]{64}',expected_app)
    row=json.loads(call('docker','exec','tp-agent-'+project,'cat','/run/agent/state/state.json.activation'))['instances']['energy-data']
    cid=row['container_id'];assert re.fullmatch('[a-f0-9]{64}',cid)
    # Project only required fields; never retrieve Config.Env or full inspect.
    fmt='{"Id":{{json .Id}},"Image":{{json .Image}},"Running":{{json .State.Running}},"PublishAllPorts":{{json .HostConfig.PublishAllPorts}},"PortBindings":{{json .HostConfig.PortBindings}},"NetworkMode":{{json .HostConfig.NetworkMode}},"User":{{json .Config.User}},"ReadonlyRootfs":{{json .HostConfig.ReadonlyRootfs}},"LogType":{{json .HostConfig.LogConfig.Type}}}'
    actual=json.loads(call('docker','inspect','--format',fmt,cid))
    assert actual['Id']==cid and actual['Image']==expected_image and actual['Running'] is True
    assert actual['PublishAllPorts'] is False and actual['PortBindings'] in (None,{})
    assert actual['NetworkMode']==project+'_thingspanel_network'
    assert actual['User']=='65534:65534' and actual['ReadonlyRootfs'] is True
    # Stock logger stays off. Do not inspect or change daemon configuration.
    assert actual['LogType']=='none'
    private=root.parent/'private'
    with tempfile.TemporaryDirectory(dir=private) as tmp:
        f=Path(tmp)/'app'
        call('docker','cp',cid+':/app',str(f))
        assert hashlib.sha256(f.read_bytes()).hexdigest()==expected_app
    stamp=private/'d033-stage-runtime-id'
    if not preflight:assert stamp.read_text()==cid
    # Query inside the same exact container network namespace; no host
    # port, no external address, no application-provided URL or input.
    raw=subprocess.check_output(['docker','exec',cid,'/bin/busybox','wget','-q','-T','3','-Y','off','-O','-','http://127.0.0.1:18763/d033-stage-v1'],stderr=subprocess.DEVNULL,timeout=8)
    result=labels(raw)
    if preflight:
        fd=os.open(stamp,os.O_WRONLY|os.O_CREAT|os.O_EXCL,0o600)
        with os.fdopen(fd,'w') as f:f.write(cid)
    return result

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
        for key,value in runtime(require).items():print('STAGE D033 runtime',key+'='+value,flush=True)
    except Exception:
        print('STAGE D033 runtime observer=unavailable',flush=True)
        if require:raise RuntimeError('diagnostic startup observation unavailable') from None

if __name__=='__main__':
    assert len(sys.argv)==2 and sys.argv[1] in ('runtime','preflight')
    assert os.environ.get('GITHUB_ACTIONS')=='true' and os.environ.get('GITHUB_REPOSITORY')=='ThingsPanel/thingspanel-connector-energy-data'
    assert os.environ.get('GITHUB_REF')=='refs/heads/tp819/p014-d033-v104-stage-review' and os.environ.get('RUNNER_ENVIRONMENT')=='github-hosted'
    assert os.getuid()==0 and Path.cwd().resolve()==Path(os.environ['TP819_LAB_DIR'])
    emit_runtime(sys.argv[1]=='preflight')
