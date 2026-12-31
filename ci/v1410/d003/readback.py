"""Real platform baseline only, no retry/resend/accelerated provider polling."""
from lab_api import *
from fixture import *
import math,re,subprocess
_,tenant=init();state=read_private('d003-bound.json');did=state['device_id']
def wait(label,fn,seconds=190):
    end=time.monotonic()+seconds
    while time.monotonic()<end:
        try:
            result=fn()
            if result: print('PASS D003 '+label,flush=True);return result
        except (RuntimeError,TimeoutError,urllib.error.URLError,KeyError,TypeError,ValueError):pass
        time.sleep(4)
    print('FAIL D003 '+label,flush=True);raise RuntimeError('baseline not proven')
def eq(x,y):return not isinstance(x,bool) and isinstance(x,(float,int)) and math.isclose(x,y,abs_tol=1e-8,rel_tol=0)
def discovered(bound):
    r=api('GET','/api/v1/service/access/device/list',tenant,query={'voucher':state['voucher'],'page':1,'page_size':10})
    return any(x.get('device_number')==state['device_number'] and x.get('is_bind',False) is bound for x in r.get('list',[]))
wait('bound discovery',lambda:discovered(True),seconds=40)
last=['no-current']
def current():
    rows=api('GET','/api/v1/telemetry/datas/current/'+did,tenant)
    if not isinstance(rows,list):return None
    rows={r['key']:r for r in rows if r.get('device_id')==did and r.get('ts') is not None}
    if not rows:return None
    vals={k:r.get('value') for k,r in rows.items()}; c=config()
    source_fields={'provider_id':c['provider_id'],'source_id':SOURCE,'metric':c['metric'],'series_type':c['series_type'],'unit':'EUR/kWh','source_timezone':c['timezone'],'market_timezone':c['market_timezone'],'region':c['region'],'attribution':c['attribution'],'data_license':c['data_license'],'data_source_url':c['data_source_url'],'data_changes':'Source periods normalized to UTC; values converted to canonical units; no interpolation'}
    last[0]='provenance'
    if any(vals.get(k)!=v for k,v in source_fields.items()):return None
    last[0]='interval-and-value'
    if vals.get('has_current') is not True or vals.get('has_next') is not True or not eq(vals.get('current_value'),-.05) or not eq(vals.get('next_value'),0):return None
    obs=parse_ts(vals['observed_at']);fetched=parse_ts(vals['fetched_at']);ts=parse_ts(rows['current_value']['ts'])
    a=int(obs)//3600*3600
    if not(0<=time.time()-obs<300 and 0<=time.time()-ts<300 and abs(obs-fetched)<.01):return None
    if not(state['started']-2<=obs<=time.time()):return None
    periods=json.loads(vals['series_json']) if isinstance(vals['series_json'],str) else vals['series_json']
    if not isinstance(periods,list) or len(periods)!=3 or not eq(vals['interval_count'],3) or not eq(vals['gap_count'],1):return None
    for i,(offset,value) in enumerate(((0,-.05),(1,0),(3,.125))):
        p=periods[i]
        if not p['start'].endswith('Z') or not p['end'].endswith('Z') or parse_ts(p['start'])!=a+offset*3600 or parse_ts(p['end'])!=a+(offset+1)*3600 or not eq(p['value'],value):return None
    for k,when in [('current_valid_from',a),('current_valid_to',a+3600),('next_valid_from',a+3600),('next_valid_to',a+7200)]:
        if parse_ts(vals[k])!=when:return None
    return {'ts':ts}
try:seen=wait('first sequence current scheduled price',current)
except RuntimeError:
    print('DIAG D003 baseline-category='+last[0],flush=True);raise
def history():
    rows=api('GET','/api/v1/telemetry/datas/history',tenant,query={'device_id':did,'key':'current_value','start_time':state['started']-10,'end_time':int(time.time())+1})
    return isinstance(rows,list) and any(r.get('device_id')==did and r.get('key')=='current_value' and eq(r.get('value'),-.05) and r.get('ts') is not None and abs(parse_ts(r['ts'])-seen['ts'])<2 for r in rows)
wait('baseline history',history)
wait('online',lambda:(lambda r:r.get('is_online')==1 and r.get('device_status')==1)(api('GET','/api/v1/device/online/status/'+did,tenant)))
api('DELETE','/api/v1/device/'+did,tenant)
wait('unbound discovery',lambda:discovered(False),seconds=100)
logs=subprocess.check_output(['docker','logs',os.environ['TP819_PROJECT']+'-simulator'],stderr=subprocess.STDOUT,text=True,timeout=10)
assert len(re.findall(r'D003 fixture baseline-accepted$',logs,re.M))==1 and 'D003 fixture unexpected-response-attempt' not in logs
print('PASS D003 exactly one source GET',flush=True)
