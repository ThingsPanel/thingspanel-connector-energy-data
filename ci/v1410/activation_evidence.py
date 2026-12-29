"""Read-only diagnostic: compare official Agent ledger and same-ID Docker state; no secrets."""
import hashlib,json,os,re,subprocess,sys,tempfile
from pathlib import Path
agent='tp-agent-'+os.environ['TP819_PROJECT']
raw_mode=len(sys.argv)==4 and sys.argv[1]=='--require-raw'
if len(sys.argv)>1 and not raw_mode:raise SystemExit('invalid activation evidence mode')
if raw_mode:
    expected_image,expected_app=sys.argv[2:]
    assert re.fullmatch('sha256:[0-9a-f]{64}',expected_image) and re.fullmatch('[0-9a-f]{64}',expected_app)
def cmd(*args):
    return subprocess.check_output(args,stderr=subprocess.DEVNULL,text=True,timeout=30)
try:
    ledger=json.loads(cmd('docker','exec',agent,'cat','/run/agent/state/state.json.activation'))
    row=ledger.get('instances',{}).get('energy-data',{})
    cid=row.get('container_id',''); name=row.get('container_name','')
    if not re.fullmatch('[0-9a-f]{64}',cid) or not re.fullmatch('tp-agent-prepared-[0-9a-f]{40}',name):
        print('Agent activation ledger: no verified prepared container ID'); raise SystemExit(1 if raw_mode else 0)
    fields={k:row.get(k) for k in ('generation','start_intent','started','stop_intent','revoked')}
    print('Agent activation ledger',fields)
    summary=json.loads(cmd('docker','inspect','--format','{{json .State}}',cid))
    observed=cmd('docker','inspect','--format','{{.Id}}',cid).strip()
    print('Docker same ID',observed==cid,'running',summary.get('Running'),'started_at',summary.get('StartedAt'))
    if summary.get('Running') and observed==cid:
        health=json.loads(cmd('docker','exec',cid,'wget','-qO-','http://127.0.0.1:9001/health'))
        healthy=health.get('status')=='ok' and health.get('serviceIdentifier')=='energy-data'
        print('P014 direct container health',healthy)
        if raw_mode:
            assert healthy and isinstance(fields.get('generation'),int) and fields['generation']>0
            assert fields.get('start_intent') is True and fields.get('started') is True and fields.get('stop_intent') is False and fields.get('revoked') is False
            actual_image=cmd('docker','inspect','--format','{{.Image}}',cid).strip()
            assert actual_image==expected_image
            with tempfile.TemporaryDirectory() as d:
                p=Path(d)/'app'
                cmd('docker','cp',cid+':/app',str(p))
                assert hashlib.sha256(p.read_bytes()).hexdigest()==expected_app
            print('PASS actual running original image config and app bytes exactly match approved immutable candidate')
    elif raw_mode:raise SystemExit(1)
except (subprocess.SubprocessError,ValueError,KeyError,TypeError):
    print('Agent activation diagnostics unavailable (no state or container, or timeout); no success inferred')
    if raw_mode:raise SystemExit(1)
