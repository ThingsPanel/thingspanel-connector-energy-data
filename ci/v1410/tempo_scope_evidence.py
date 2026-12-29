"""Read-only synthetic runner scope evidence. Never print UUIDs, credentials or config."""
import json,os,re,subprocess,sys
from pathlib import Path

def scope_membership(profiles,services):
    result={}
    for principal,name in [('community-backend','platform'),('community-protocols','protocol')]:
        entries=[r for r in services if r.get('principal',{}).get('device_id')==principal]
        if len(entries)!=1 or not isinstance(entries[0].get('allowed_device_ids'),list):raise ValueError('bad scope shape')
        ids=set(entries[0]['allowed_device_ids'])
        for kind in ('tempo-a','tempo-b'):
            result[(kind,name)]=profiles[kind]['device_id'] in ids
    return result

def epoch(service):
    cid=subprocess.check_output(['docker','compose','ps','-q',service],stderr=subprocess.DEVNULL,text=True,timeout=15).strip()
    if not re.fullmatch('[0-9a-f]{12,64}',cid):raise ValueError('unexpected container identity')
    state=json.loads(subprocess.check_output(['docker','inspect','--format','{{json .State}}',cid],stderr=subprocess.DEVNULL,text=True,timeout=15))
    if not state.get('Running') or not isinstance(state.get('StartedAt'),str):raise ValueError('no running epoch')
    return [cid,state['StartedAt']]

def main(phase):
    if phase not in ('before','after','failure'):raise ValueError('bad phase')
    root=Path(os.environ['TP819_LAB_DIR']).resolve()
    if not root.samefile(Path.cwd()) or root.name!='stack' or not re.fullmatch('tp819-ci-[0-9]+-[0-9]+',root.parent.name):raise ValueError('not stock runner')
    profiles=json.loads((root/'d008-bound.json').read_text())['profiles']
    services=json.loads((root/'config/native/broker/services.json').read_text())
    result=scope_membership(profiles,services)
    pending=(root/'config/native/broker/.scope-sync-restart.json').exists()
    epochs={s:epoch(s) for s in ('broker-owner','mosquitto')}
    snap=root.parent/'private'/'tempo-broker-epoch.json'
    if phase=='before':
        fd=os.open(snap,os.O_WRONLY|os.O_CREAT|os.O_EXCL,0o600)
        with os.fdopen(fd,'w') as f:json.dump(epochs,f)
    else:
        baseline=json.loads(snap.read_text())
        for s in ('broker-owner','mosquitto'):
            print('DIAG',phase,s,'epoch='+('changed' if baseline[s]!=epochs[s] else 'same'))
    for (kind,name),present in result.items():
        print('DIAG',phase,kind,'scope-'+name+'='+('present' if present else 'absent'))
    print('DIAG',phase,'scope-restart='+('pending' if pending else 'clear'))

if __name__=='__main__':
    phase=sys.argv[1]
    try:main(phase)
    except Exception:print('DIAG',phase,'scope-observer=unavailable')
