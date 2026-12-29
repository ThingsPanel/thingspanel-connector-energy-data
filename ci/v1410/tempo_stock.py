#!/usr/bin/env python3
"""Actual dedicated ThingsPanel stock API D008 synthetic acceptance. No DB/MQTT injection."""
from lab_api import *
from fixture import parse_ts
from tempo_fixture import *
import datetime,math,re,subprocess,sys,time

def number_equal(x,y): return not isinstance(x,bool) and isinstance(x,(int,float)) and math.isclose(x,y,abs_tol=1e-8,rel_tol=0)
def wait(kind,label,fn,seconds=190):
    end=time.monotonic()+seconds
    while time.monotonic()<end:
        try:
            out=fn()
            if out:
                print('PASS',kind,label,flush=True);return out
        except (RuntimeError,TimeoutError,urllib.error.URLError,TypeError,ValueError,KeyError):
            pass
        time.sleep(4)
    print('FAIL',kind,label,flush=True);raise RuntimeError('Tempo stock acceptance gate failed')

def verify_fixture_dns():
    # Actual installed Agent ledger/container, not an arbitrary container.
    a='tp-agent-'+os.environ['TP819_PROJECT']
    def call(*args):return subprocess.check_output(args,stderr=subprocess.DEVNULL,text=True,timeout=30)
    row=json.loads(call('docker','exec',a,'cat','/run/agent/state/state.json.activation'))['instances']['energy-data']
    cid=row['container_id'];assert re.fullmatch('[0-9a-f]{64}',cid)
    assert call('docker','inspect','--format','{{.Id}}',cid).strip()==cid
    # No outbound HTTP is used for this gate. Exact /32 remains in installed env.
    text=call('docker','exec',cid,'getent','hosts',HOST)
    assert {line.split()[0] for line in text.splitlines() if line.strip()}=={'172.31.219.240'}
    cfg=json.loads(call('docker','inspect','--format','{{json .Config.Env}}',cid))
    assert 'ENERGY_DATA_ALLOWED_CIDRS=172.31.219.240/32' in cfg
    print('PASS tempo fixture DNS exact isolated IP',flush=True)

def bind():
    verify_fixture_dns()
    _,tenant=init()
    plugin=api('GET','/api/v1/service/plugin/info',tenant,query={'service_identifier':'energy-data'})
    assert isinstance(plugin,dict) and plugin.get('id')
    now=datetime.datetime.now(datetime.timezone.utc)
    state={'started':int(time.time()),'profiles':{}}
    for kind in TEMPO_KINDS:
        voucher=voucher_for(kind,now);expected=number_for(kind);name='TP819-P014-D008-'+kind
        access=api('POST','/api/v1/service/access',tenant,{'name':name,'service_plugin_id':plugin['id'],'voucher':voucher},headers={'Idempotency-Key':'tp819-d008-'+kind+'-access'})
        assert isinstance(access,dict) and access.get('id')
        print('PASS',kind,'access create',flush=True)
        r=api('GET','/api/v1/service/access/device/list',tenant,query={'voucher':voucher,'page':1,'page_size':10})
        rows=r.get('list',[]);assert len(rows)==1 and rows[0]['device_number']==expected and rows[0].get('is_bind',False) is False
        protocol=rows[0]['protocol_config'];assert json.loads(protocol)=={'remote_id':'ci-'+kind,'device_number':expected}
        print('PASS',kind,'external identity discovery',flush=True)
        template=api('POST','/api/v1/device/template',tenant,{'name':name,'description':'D008 synthetic lab fixture'})
        if isinstance(template,dict) and template.get('id'): tid=template['id']
        else:
            hits=[r for r in api('GET','/api/v1/device/template',tenant,query={'name':name,'page':1,'page_size':10})['list'] if r['name']==name]
            assert len(hits)==1;tid=hits[0]['id']
        for field in model_fields():
            api('POST','/api/v1/device/model/telemetry',tenant,{**field,'device_template_id':tid})
        cfg=api('POST','/api/v1/device_config',tenant,{'name':name+'-config','device_type':'1','protocol_type':'MQTT','device_conn_type':'B','device_template_id':tid})
        assert isinstance(cfg,dict) and cfg.get('id');print('PASS',kind,'native model config create',flush=True)
        result=api('POST','/api/v1/device/service/access/batch',tenant,{'service_access_id':access['id'],'device_list':[{'device_name':name,'device_number':expected,'device_config_id':cfg['id'],'protocol_config':protocol}]})
        if isinstance(result,list) and len(result)==1:d=result[0]
        else:
            hits=[r for r in api('GET','/api/v1/device/list',tenant,query={'name':name,'page':1,'page_size':10})['list'] if r['name']==name]
            assert len(hits)==1;d=hits[0]
        assert d.get('id') and d['device_number'].startswith('svc-') and d['device_number']!=expected
        state['profiles'][kind]={'voucher':voucher,'device_number':expected,'device_id':d['id'],'access_id':access['id']}
        save_private('d008-bound.json',state)
        print('PASS',kind,'real discovery and bind API',flush=True)
    assert len({p['device_id'] for p in state['profiles'].values()})==2

def classify_current(kind,did,rows,now):
    """Only fixed nonsecret reasons; acceptance predicate unchanged."""
    if not isinstance(rows,list): return 'wrong-response-shape',None
    rows={r['key']:r for r in rows if r.get('device_id')==did and r.get('ts') is not None}
    if not rows: return 'no-current-telemetry',None
    vals={k:r.get('value') for k,r in rows.items()}
    fixed={'provider_id':'calendrier-tempo','source_id':'ci-'+kind,'metric':'price','series_type':'scheduled','unit':'EUR/kWh','source_timezone':'Europe/Paris','market_timezone':'Europe/Paris','region':'FR','data_source_url':'https://www.calendrier-tempo.fr/api-tempo'}
    if any(vals.get(k)!=v for k,v in fixed.items()): return 'provenance-mismatch',None
    if vals.get('has_current') is not True: return 'current-unavailable',None
    if not all(s in vals.get('attribution','') for s in ('calendrier-tempo.fr','operator-confirmed TTC rates')) or 'CC BY 4.0 color calendar' not in vals.get('data_license','') or 'no interpolation or billing claim' not in vals.get('data_changes',''): return 'attribution-mismatch',None
    try:
        obs=parse_ts(vals['observed_at']);fetched=parse_ts(vals['fetched_at']);ts=parse_ts(rows['current_value']['ts'])
        if abs(obs-fetched)>.01 or not 0<=now-obs<3600 or not 0<=now-ts<3600: return 'observation-time-mismatch',None
        expected,a,b=expected_at(kind,datetime.datetime.fromtimestamp(ts,datetime.timezone.utc))
        if not number_equal(vals.get('current_value'),expected): return 'owner-rate-mismatch',None
        if parse_ts(vals['current_valid_from'])!=a.timestamp() or parse_ts(vals['current_valid_to'])!=b.timestamp(): return 'current-interval-mismatch',None
        data=json.loads(vals['series_json']) if isinstance(vals['series_json'],str) else vals['series_json']
        if not isinstance(data,list) or not number_equal(vals.get('interval_count'),len(data)) or not any(number_equal(d.get('value'),expected) and parse_ts(d['start'])==a.timestamp() and parse_ts(d['end'])==b.timestamp() for d in data): return 'series-mismatch',None
        if any(not d['start'].endswith('Z') or not d['end'].endswith('Z') or parse_ts(d['start'])>=parse_ts(d['end']) for d in data): return 'series-invalid',None
        if any(parse_ts(x['end'])>parse_ts(y['start']) for x,y in zip(data,data[1:])): return 'series-invalid',None
    except (TypeError,ValueError,KeyError,OverflowError): return 'invalid-current-field',None
    return 'valid',{'value':expected,'ts':ts}

def readback():
    _,tenant=init();state=read_private('d008-bound.json');profiles=state['profiles'];assert set(profiles)==set(TEMPO_KINDS)
    def discover(info,bound):
        r=api('GET','/api/v1/service/access/device/list',tenant,query={'voucher':info['voucher'],'page':1,'page_size':10})
        return any(row.get('device_number')==info['device_number'] and row.get('is_bind',False) is bound for row in r.get('list',[]))
    last_current={}
    def current(kind,info):
        did=info['device_id']
        last_current[kind]='api-unavailable'
        rows=api('GET','/api/v1/telemetry/datas/current/'+did,tenant)
        why,result=classify_current(kind,did,rows,time.time())
        last_current[kind]=why
        return result
    def history(info,seen):
        rows=api('GET','/api/v1/telemetry/datas/history',tenant,query={'device_id':info['device_id'],'key':'current_value','start_time':state['started']-120,'end_time':int(time.time())+1})
        return isinstance(rows,list) and any(r.get('device_id')==info['device_id'] and r.get('key')=='current_value' and number_equal(r.get('value'),seen['value']) and r.get('ts') is not None and abs(parse_ts(r['ts'])-seen['ts'])<2 for r in rows)
    for kind in TEMPO_KINDS:
        info=profiles[kind]
        wait(kind,'bound device discovery',lambda:discover(info,True))
        try:
            seen=wait(kind,'current owner tariff',lambda:current(kind,info))
        except RuntimeError:
            print('DIAG',kind,'current-category='+last_current.get(kind,'api-unavailable'),flush=True)
            raise
        wait(kind,'history owner tariff',lambda:history(info,seen))
        wait(kind,'online state',lambda:(lambda r:r.get('is_online')==1 and r.get('device_status')==1)(api('GET','/api/v1/device/online/status/'+info['device_id'],tenant)))
    for kind in TEMPO_KINDS:
        info=profiles[kind];api('DELETE','/api/v1/device/'+info['device_id'],tenant)
        wait(kind,'unbound device discovery',lambda:discover(info,False),seconds=100)
    # Synthetic fixture logs only fixed role/day. Cache permits each role/day
    # once per hour; this bounded <60 min CI run may cross a civil boundary.
    logs=subprocess.check_output(['docker','logs',os.environ['TP819_PROJECT']+'-simulator'],stderr=subprocess.STDOUT,text=True,timeout=10)
    hits=re.findall(r'tempo_fixture role=(history|today|tomorrow) day=(\d{4}-\d{2}-\d{2})$',logs,re.M)
    assert hits and len(hits)==len(set(hits))
    print('PASS tempo shared feed role/day no duplicate',flush=True)

if __name__=='__main__':
    if sys.argv[1]=='bind':bind()
    elif sys.argv[1]=='readback':readback()
    else:raise ValueError('unknown phase')
