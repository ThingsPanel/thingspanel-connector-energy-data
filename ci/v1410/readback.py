#!/usr/bin/env python3
"""Read real platform state only; no DB or MQTT injection."""
from lab_api import *
from fixture import KINDS, RECOVERY_KINDS, INITIAL_KINDS, EXPECTED, config_for, parse_ts, phase_write
import math
from diagnostic_evidence import readback

_,tenant=init()
state=read_private('p014-bound.json')
anchor=state['anchor']
profiles=state['profiles']
assert set(profiles)==set(KINDS)

def wait(kind,label,fn,seconds=190):
    end=time.monotonic()+seconds
    while time.monotonic()<end:
        try:
            item=fn()
            if label in ('baseline current values','initial current next provenance and intervals'):
                readback(kind,'current',bool(item))
            elif label=='initial history same observation':
                readback(kind,'history',bool(item))
            elif label=='online state':
                readback(kind,'online',bool(item))
            if item:
                print('PASS',kind,label,flush=True)
                return item
        except (RuntimeError, TimeoutError, urllib.error.URLError, TypeError, ValueError, KeyError):
            # Only the fixed stage name below is exported.
            pass
        time.sleep(4)
    print('FAIL',kind,label,flush=True)
    raise RuntimeError('failed acceptance gate')

def equal(x,y):
    return not isinstance(x,bool) and isinstance(x,(float,int)) and math.isclose(x,y,rel_tol=0,abs_tol=1e-8)

def discovered(info, bound):
    r=api('GET','/api/v1/service/access/device/list',tenant,query={'voucher':info['voucher'],'page':1,'page_size':10})
    return any(x.get('device_number')==info['device_number'] and x.get('is_bind',False) is bound for x in r.get('list',[]))

def current(kind,info,phase,prev=None):
    did=info['device_id']
    fetched=api('GET','/api/v1/telemetry/datas/current/'+did,tenant)
    if not isinstance(fetched,list): return None
    rows={r['key']:r for r in fetched if r.get('device_id')==did and r.get('ts') is not None}
    values={k:r.get('value') for k,r in rows.items()}
    exp=EXPECTED[kind]; expected=exp[phase]
    wanted={'provider_id':'fixture-only','source_id':'ci-'+kind,'metric':exp['metric'],'series_type':exp['series_type'],
            'unit':exp['unit'],'source_timezone':'Europe/Berlin','market_timezone':'Europe/Berlin'}
    if not all(values.get(k)==v for k,v in wanted.items()) or not equal(values.get('interval_count'),len(expected)) or not equal(values.get('gap_count'),0):
        return None
    data=json.loads(values['series_json']) if isinstance(values['series_json'],str) else values['series_json']
    if not isinstance(data,list) or len(data)!=len(expected):
        return None
    first=anchor-3600 if kind=='actual' else anchor
    duration=exp.get("duration",1200)
    for i,d in enumerate(data):
        if not equal(d.get('value'),expected[i]) or parse_ts(d['start'])!=first+i*duration or parse_ts(d['end'])!=first+(i+1)*duration:
            return None
        if not all(d[k].endswith('Z') for k in ('start','end')): return None
    if kind=='actual':
        if values.get('has_current') is not False or values.get('has_next') is not False or 'current_value' in values or 'next_value' in values:
            return None
        key='latest_completed_value'
        if not equal(values.get(key),expected[-1]) or parse_ts(values['latest_completed_from'])!=first+1200 or parse_ts(values['latest_completed_to'])!=first+2400:
            return None
    else:
        if values.get('has_current') is not True or values.get('has_next') is not True:
            return None
        key='current_value'
        if not equal(values.get(key),expected[0]) or not equal(values.get('next_value'),expected[1]):
            return None
        for name,when in (('current_valid_from',anchor),('current_valid_to',anchor+duration),('next_valid_from',anchor+duration),('next_valid_to',anchor+2*duration)):
            if parse_ts(values[name])!=when:return None
    obs=parse_ts(values['observed_at'])
    fetched=parse_ts(values['fetched_at'])
    ts=parse_ts(rows[key]['ts'])
    if abs(obs-fetched)>.01 or abs(time.time()-obs)>150 or abs(time.time()-ts)>150 or (prev and ts<=prev['ts']):
        return None
    return {'ts':ts}

initial_failure={}

def initial_current(kind,info):
    """Exact new config, no lowered polling interval, no phase-change claim."""
    def bad(category):
        initial_failure[kind]=category
        return None
    initial_failure[kind]="api-or-shape"
    did=info['device_id']
    fetched=api('GET','/api/v1/telemetry/datas/current/'+did,tenant)
    if not isinstance(fetched,list):return bad("api-or-shape")
    rows={r['key']:r for r in fetched if r.get('device_id')==did and r.get('ts') is not None}
    values={k:r.get('value') for k,r in rows.items()}
    cfg=config_for(kind);exp=EXPECTED[kind];duration=exp['duration']
    wanted={'provider_id':cfg['provider_id'],'source_id':cfg['source_id'],'region':cfg['region'],
            'metric':exp['metric'],'series_type':exp['series_type'],'unit':exp['unit'],
            'source_timezone':cfg['timezone'],'market_timezone':cfg['market_timezone'],
            'attribution':cfg['attribution'],'data_license':cfg['data_license'],'data_source_url':cfg['data_source_url'],
            'data_changes':('Forecast sources only; ended/null records omitted; source times normalized to UTC; no interpolation'
                            if kind=='brightsky' else 'Source periods normalized to UTC; values converted to canonical units; no interpolation')}
    if not values:return bad('no-current-telemetry')
    if not set(wanted)<=set(values):return bad('missing-provenance-fields')
    if not all(values.get(k)==v for k,v in wanted.items()):return bad('provenance-mismatch')
    if not equal(values.get('interval_count'),len(exp['baseline'])) or not equal(values.get('gap_count'),exp['gaps']):return bad('interval-count-or-gap')
    fetched_at=parse_ts(values['fetched_at']); observed=parse_ts(values['observed_at'])
    if abs(observed-fetched_at)>.01 or not 0<=time.time()-fetched_at<=exp.get("max_age",300):
        return bad("source-freshness")
    data=json.loads(values['series_json']) if isinstance(values['series_json'],str) else values['series_json']
    if not isinstance(data,list) or len(data)!=len(exp['baseline']):return bad('series-shape')
    # UTC period anchor is independent of returned values and based on the fresh
    # provider receipt; UTC hour also aligns with Europe/Berlin civil hour.
    first=math.floor(fetched_at/duration)*duration
    for d,v,off in zip(data,exp['baseline'],exp['offsets']):
        start=first+off*duration
        if not equal(d.get('value'),v) or parse_ts(d['start'])!=start or parse_ts(d['end'])!=start+duration or not all(d[k].endswith('Z') for k in ('start','end')):return bad('series-value-or-interval')
    if values.get('has_current') is not True or values.get('has_next') is not True:return bad('selection-flags')
    # Select current/next by actual stored sample timestamp; boundary crossing
    # must not cause the harness to accept a fabricated requested value.
    ts=parse_ts(rows['current_value']['ts'])
    if abs(time.time()-ts)>exp.get("max_age",300):return bad("sample-freshness")
    current=[(v,first+off*duration) for v,off in zip(exp['baseline'],exp['offsets']) if first+off*duration<=ts<first+(off+1)*duration]
    nxt=[(v,first+off*duration) for v,off in zip(exp['baseline'],exp['offsets']) if first+off*duration>ts]
    if len(current)!=1 or not nxt:return bad("selection-window")
    for label,(v,start) in (('current',current[0]),('next',nxt[0])):
        if not equal(values.get(label+'_value'),v) or parse_ts(values[label+'_valid_from'])!=start or parse_ts(values[label+'_valid_to'])!=start+duration:return bad('selection-value-or-interval')
    return {'ts':ts,'value':current[0][0]}

def initial_history(kind,info,baseline):
    rows=api('GET','/api/v1/telemetry/datas/history',tenant,query={'device_id':info['device_id'],'key':'current_value',
              'start_time':anchor-120,'end_time':int(time.time())+1})
    return isinstance(rows,list) and any(r.get('device_id')==info['device_id'] and r.get('key')=='current_value'
        and r.get('ts') is not None and abs(parse_ts(r['ts'])-baseline['ts'])<.01 and equal(r.get('value'),baseline['value']) for r in rows)

def online(info):
    row=api('GET','/api/v1/device/online/status/'+info['device_id'],tenant)
    return row.get('is_online')==1 and row.get('device_status')==1

def history(kind,info):
    did=info['device_id']
    key='latest_completed_value' if kind=='actual' else 'current_value'
    # Existing backend GetTelemetrHistoryData expects epoch seconds and converts to ms for storage.
    rows=api('GET','/api/v1/telemetry/datas/history',tenant,query={'device_id':did,'key':key,
              'start_time':anchor-120,'end_time':int(time.time())+1})
    if not isinstance(rows,list):return False
    e=EXPECTED[kind]; idx=-1 if kind=='actual' else 0
    good=[r for r in rows if r.get('device_id')==did and r.get('key')==key and r.get('ts') is not None]
    old=[parse_ts(r['ts']) for r in good if equal(r.get('value'),e['baseline'][idx])]
    new=[parse_ts(r['ts']) for r in good if equal(r.get('value'),e['recovery'][idx])]
    return bool(old and new and min(old)<max(new))

for kind in KINDS:
    wait(kind,'bound device discovery',lambda:discovered(profiles[kind],True))
baseline={kind:wait(kind,'baseline current values',lambda:current(kind,profiles[kind],'baseline')) for kind in RECOVERY_KINDS}
for kind in INITIAL_KINDS:
    try:
        fresh=wait(kind,'initial current next provenance and intervals',lambda:initial_current(kind,profiles[kind]),seconds=300)
    except RuntimeError:
        print('DIAG',kind,initial_failure.get(kind,'api-or-shape'),flush=True)
        raise
    wait(kind,'initial history same observation',lambda:initial_history(kind,profiles[kind],fresh))
    wait(kind,'online state',lambda:online(profiles[kind]))
phase_write('recovery',anchor)
for kind in RECOVERY_KINDS:
    wait(kind,'recovery current values',lambda:current(kind,profiles[kind],'recovery',baseline[kind]))
    wait(kind,'history baseline and recovery',lambda:history(kind,profiles[kind]))
    wait(kind,'online state',lambda:online(profiles[kind]))
for kind in KINDS:
    api('DELETE','/api/v1/device/'+profiles[kind]['device_id'],tenant)
    wait(kind,'unbound device discovery',lambda:discovered(profiles[kind],False),seconds=100)
