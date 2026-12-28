"""Lab-only observational evidence, never emits IDs, private logs, API values or credentials."""
import datetime
import json
import os
import re
import subprocess
import time

ALIASES = ('brightsky', 'tariff', 'neso-region')
BIND_ALIASES = ('tariff','carbon','solar','actual','solar-map','neso','octopus','brightsky','neso-region','neso-postcode','energinet-dk1','energinet-dk2','energycharts-de-lu','final')
STAGES = ('binding-applied','binding-removed','binding-rejected','discovery-valid','discovery-invalid','sample-valid','sample-invalid','sample-expired','connect-attempt','connect-ok','connect-timeout','connect-dial-error','connect-error','connect-reused','telemetry-attempt','telemetry-token-ok','telemetry-token-timeout','telemetry-token-error','status-attempt','status-token-ok','status-token-timeout','status-token-error','delivery-marked','retry-expired')
OBS_RE = re.compile(r'P014OBS ('+'|'.join(ALIASES)+r') ('+'|'.join(STAGES)+r') (\d{1,7}) (\d{1,7}) (\d{1,4}) ([0-6])')
SCOPE_RE = re.compile(r'P014SCOPE ('+'|'.join(BIND_ALIASES)+r') (bind|before|after) (\d{1,4}) (-?\d{1,4}) (-?\d{1,4})')
READ_RE = re.compile(r'P014READ ('+'|'.join(ALIASES)+r') (current|history|online) (\d{1,4}) ([01])')
_seen_read = set()

def elapsed():
    try: value = int(time.time()) - int(os.environ['P014_DIAG_ORIGIN'])
    except (KeyError, ValueError): return None
    return value if 0 <= value <= 3600 else None

def cmd(*args):
    return subprocess.check_output(args, stderr=subprocess.DEVNULL, text=True, timeout=5)

def started_relative(service):
    try:
        cid=cmd('docker','compose','ps','-q',service).strip()
        if not re.fullmatch('[0-9a-f]{64}',cid): return -1
        stamp=cmd('docker','inspect','--format','{{.State.StartedAt}}',cid).strip()
        stamp=re.sub(r'(\.\d{6})\d+Z$',r'\1Z',stamp)
        result=int(datetime.datetime.fromisoformat(stamp.replace('Z','+00:00')).timestamp())-int(os.environ['P014_DIAG_ORIGIN'])
        return result if 0<=result<=3600 else -1
    except (ValueError, KeyError, OSError, subprocess.SubprocessError): return -1

def scope(alias, stage):
    now=elapsed()
    if alias not in BIND_ALIASES or stage not in ('bind','before','after') or now is None: return
    # No sleeps, scope mutations, IDs or raw state. Snapshot only two fixed services.
    epochs=(-1,-1) if stage=='bind' else (started_relative('broker-owner'),started_relative('mosquitto'))
    print('P014SCOPE',alias,stage,now,*epochs,flush=True)

def readback(alias, stage, passed):
    now=elapsed()
    key=(alias,stage,bool(passed))
    if alias not in ALIASES or stage not in ('current','history','online') or now is None or key in _seen_read: return
    _seen_read.add(key)
    print('P014READ',alias,stage,now,int(bool(passed)),flush=True)

def filter_observations(text):
    seen=set(); groups={}
    for line in text.splitlines():
        m=OBS_RE.fullmatch(line)
        if not m: continue
        alias,stage,gen,seq,seconds,attempt=m.groups()
        if int(gen)>1000000 or int(seq)>1000000 or int(seconds)>3600: continue
        key=(alias,int(gen),int(seq))
        keys=groups.setdefault(alias,set())
        if key not in keys and len(keys)>=8: continue
        keys.add(key)
        stagekey=key+(stage,)
        if stagekey in seen: continue
        seen.add(stagekey)
        yield f'P014OBS {alias} {stage} {int(gen)} {int(seq)} {int(seconds)} {int(attempt)}'

def filter_harness(text):
    seen=set()
    for line in text.splitlines():
        m=SCOPE_RE.fullmatch(line) or READ_RE.fullmatch(line)
        if not m:continue
        args=m.groups()
        numeric=[int(v) for v in args[2:]]
        if any(x < -1 or x>3600 for x in numeric) or numeric[0]<0:continue
        key=(args[0],args[1],numeric[-1] if line.startswith('P014READ') else None)
        if key in seen:continue
        seen.add(key)
        yield ' '.join([line.split()[0],args[0],args[1],*map(str,numeric)])

def collect():
    # Fixed phase and error enum only; no exception text, identity or raw response.
    phase='project'
    try:
        agent='tp-agent-'+os.environ['TP819_PROJECT']
        if not re.fullmatch('tp-agent-tp819-ci-[0-9]+-[0-9]+',agent): raise ValueError()
        phase='ledger-read'
        ledger=json.loads(cmd('docker','exec',agent,'cat','/run/agent/state/state.json.activation'))
        phase='ledger-shape'
        if not isinstance(ledger,dict) or not isinstance(ledger.get('instances'),dict): raise ValueError()
        row=ledger['instances'].get('energy-data')
        if not isinstance(row,dict): raise ValueError()
        cid=row.get('container_id','');name=row.get('container_name','')
        if not isinstance(cid,str) or not isinstance(name,str) or not re.fullmatch('[0-9a-f]{64}',cid) or not re.fullmatch('tp-agent-prepared-[0-9a-f]{40}',name): raise ValueError()
        phase='identity'
        if cmd('docker','inspect','--format','{{.Id}}',cid).strip()!=cid:raise ValueError()
        # Original signed Agent uses LogConfig:none. The same existing proven
        # docker-exec/wget read-only mechanism now reads the opt-in fixture's
        # private loopback endpoint. Never change the Agent or Docker logging.
        phase='observer-read'
        raw=cmd('docker','exec',cid,'wget','-qO-','http://127.0.0.1:18082/p014-observer')
        phase='observer-filter'
        rows=list(filter_observations(raw))
        print(*rows,sep='\n') if rows else print('P014 diagnostic observer: no verified stage records')
    except (ValueError, KeyError, TypeError, OSError, subprocess.SubprocessError) as e:
        category='timeout' if isinstance(e,subprocess.TimeoutExpired) else 'unavailable'
        print(f'P014 diagnostic observer: {phase} {category}; no success inferred')

if __name__=='__main__':
    import sys
    if sys.argv[1:]==['collect']:collect()
    elif len(sys.argv)==4 and sys.argv[1]=='scope':scope(sys.argv[2],sys.argv[3])
    elif len(sys.argv)==3 and sys.argv[1]=='filter':
        with open(sys.argv[2],encoding='utf-8',errors='replace') as stream:
            print(*filter_harness(stream.read()),sep='\n')
