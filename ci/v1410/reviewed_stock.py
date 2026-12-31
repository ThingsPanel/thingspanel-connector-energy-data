#!/usr/bin/env python3
"""Quarantined source candidate stock test. Fixture-only; no real provider/data."""
from lab_api import *
from fixture import parse_ts
from tempo_fixture import model_fields
import hashlib,math,re,subprocess,sys,time

KINDS=('DE-LU','DK1','DK2')
HOSTS=('api.energy-charts.info','api.energidataservice.dk')
IP='172.31.219.240'

def profile(kind):
    return ('D014/' if kind=='DE-LU' else 'D012/')+kind

def settings(kind):
    if kind=='DE-LU':
        return ('energy-charts','energy-charts-de-lu',HOSTS[0],'/price','EUR/kWh','price','scheduled','Europe/Berlin','Europe/Berlin',-.125,900,'CC BY 4.0 (listed zones only)','Bundesnetzagentur | SMARD.de, provided via Fraunhofer ISE Energy-Charts','https://api.energy-charts.info/')
    return ('energinet-co2','energinet-co2-'+kind.lower(),HOSTS[1],'/dataset/CO2EmisProg','gCO2/kWh','carbon_intensity','forecast','UTC','Europe/Copenhagen',121 if kind=='DK1' else 242,300,'CC BY 4.0','Energinet / Energi Data Service','https://www.energidataservice.dk/tso-electricity/CO2EmisProg')

def make_voucher(kind,invalid_probe=False):
    selection={'profile':profile(kind)}
    if invalid_probe:
        assert kind=='DE-LU'
        # Distinct cached source view, same exact URL and shared quota. The
        # original production failure-cache delay is 3600s; it is not bypassed.
        selection['timeout_seconds']=11
    text=json.dumps(selection,separators=(',',':'))
    v=json.dumps({'energy_config':text,'auth_type':'none','auth_username':'','auth_password':'','auth_token':'','auth_header_name':''},separators=(',',':'))
    assert len(v.encode())<999
    return v

def number_for(kind):
    p,source,host,path,*_=settings(kind)
    return 'energy-'+hashlib.sha256(('\0'.join((p,source,host,path))).encode()).hexdigest()[:24]

def call(*args):
    return subprocess.check_output(args,stderr=subprocess.DEVNULL,text=True,timeout=30)

def check_dns():
    a='tp-agent-'+os.environ['TP819_PROJECT']
    row=json.loads(call('docker','exec',a,'cat','/run/agent/state/state.json.activation'))['instances']['energy-data']
    cid=row['container_id'];assert re.fullmatch('[0-9a-f]{64}',cid)
    assert call('docker','inspect','--format','{{.Id}}',cid).strip()==cid
    for host in HOSTS:
        out=call('docker','exec',cid,'getent','hosts',host)
        assert {line.split()[0] for line in out.splitlines() if line.strip()}=={IP}
    env=json.loads(call('docker','inspect','--format','{{json .Config.Env}}',cid))
    assert [e for e in env if e.startswith('ENERGY_DATA_ALLOWED_CIDRS=')]==['ENERGY_DATA_ALLOWED_CIDRS='+IP+'/32']
    print('PASS reviewed DNS exact isolated IP',flush=True)

def fixture_hits():
    text=subprocess.check_output(['docker','logs',os.environ['TP819_PROJECT']+'-simulator'],stderr=subprocess.STDOUT,text=True,timeout=15)
    return re.findall(r'reviewed_fixture zone=(DE-LU|DK1|DK2) result=(invalid|valid)$',text,re.M)

def phase_write():
    path=ROOT.parent/'private'/'fixture'/'reviewed-phase'
    assert path.read_text()=='invalid'
    tmp=path.with_name('reviewed-phase-tmp')
    assert not tmp.exists()
    tmp.write_text('valid');tmp.chmod(0o444);tmp.replace(path)

def rows(tenant,voucher):
    r=api('GET','/api/v1/service/access/device/list',tenant,query={'voucher':voucher,'page':1,'page_size':10})
    return r.get('list',[])

def wait(kind,label,fn,seconds=190):
    end=time.monotonic()+seconds
    while time.monotonic()<end:
        try:
            out=fn()
            if out:
                print('PASS reviewed',kind,label,flush=True);return out
        except (RuntimeError,TimeoutError,urllib.error.URLError,TypeError,ValueError,KeyError):
            pass
        time.sleep(5)
    raise RuntimeError('reviewed stock acceptance gate failed: '+kind+' '+label)

def validate_legacy_svcr_form(form):
    # CE v1.4.9 GetVoucherForm requests SDK form_type=SVCR, yielding
    # a flat legacy form-element array, not the direct JSON Schema route.
    if not isinstance(form,list):return False
    fields=[field for field in form if isinstance(field,dict) and field.get('dataKey')=='energy_config']
    if len(fields)!=1:return False
    field=fields[0]
    rule=field.get('validate')
    placeholder=field.get('placeholder')
    return (field.get('type')=='input' and isinstance(rule,dict) and
            rule.get('type')=='string' and rule.get('required') is True and
            isinstance(placeholder,str) and 'D014/DE-LU' in placeholder)

def bind():
    check_dns()
    _,tenant=init()
    plugin=api('GET','/api/v1/service/plugin/info',tenant,query={'service_identifier':'energy-data'})
    assert isinstance(plugin,dict) and plugin.get('id')
    form=api('GET','/api/v1/service/access/voucher/form',tenant,query={'service_plugin_id':plugin['id']})
    # Stock CE returns the legacy input element, not the modern textarea
    # UISchema. Preserve the user's string value without any truncation.
    assert validate_legacy_svcr_form(form)
    assert len(make_voucher('DE-LU').encode())==143
    print('PASS reviewed compact FormConfig',flush=True)
    state={'started':int(time.time()),'profiles':{}}
    # Persist the negative probe through the actual API as well. It is a
    # distinct legal timeout configuration, not bound or modified in-place.
    # The positive default view will still respect the same shared 60s quota.
    probe=make_voucher('DE-LU',invalid_probe=True)
    neg=api('POST','/api/v1/service/access',tenant,{'name':'TP819-P014-reviewed-license-negative','service_plugin_id':plugin['id'],'voucher':probe},headers={'Idempotency-Key':'tp819-reviewed-de-lu-license-negative-access'})
    assert isinstance(neg,dict) and neg.get('id')
    try:r=rows(tenant,probe)
    except RuntimeError:r=[]
    assert not r and ('DE-LU','invalid') in fixture_hits()
    print('PASS reviewed invalid license rejected',flush=True)
    phase_write()
    for kind in KINDS:
        voucher=make_voucher(kind);expected=number_for(kind);name='TP819-P014-reviewed-'+kind
        access=api('POST','/api/v1/service/access',tenant,{'name':name,'service_plugin_id':plugin['id'],'voucher':voucher},headers={'Idempotency-Key':'tp819-reviewed-'+kind.lower()+'-access'})
        assert isinstance(access,dict) and access.get('id')
        print('PASS reviewed',kind,'access create',flush=True)
        def discover():
            r=rows(tenant,voucher)
            if len(r)==1 and r[0]['device_number']==expected and r[0].get('is_bind',False) is False:
                return r[0]
        discovered=wait(kind,'external identity discovery',discover,seconds=410)
        assert (kind,'valid') in fixture_hits()
        protocol=discovered['protocol_config']
        assert json.loads(protocol)=={'remote_id':settings(kind)[1],'device_number':expected}
        template=api('POST','/api/v1/device/template',tenant,{'name':name,'description':'Isolated synthetic reviewed energy source fixture'})
        if isinstance(template,dict) and template.get('id'):tid=template['id']
        else:
            hits=[r for r in api('GET','/api/v1/device/template',tenant,query={'name':name,'page':1,'page_size':10})['list'] if r['name']==name]
            assert len(hits)==1;tid=hits[0]['id']
        for field in model_fields():
            if field['data_identifier'].endswith('_value'):field['unit']=settings(kind)[4]
            field['description']='Synthetic reviewed energy source fixture'
            api('POST','/api/v1/device/model/telemetry',tenant,{**field,'device_template_id':tid})
        cfg=api('POST','/api/v1/device_config',tenant,{'name':name+'-config','device_type':'1','protocol_type':'MQTT','device_conn_type':'B','device_template_id':tid})
        assert isinstance(cfg,dict) and cfg.get('id')
        print('PASS reviewed',kind,'native model config create',flush=True)
        result=api('POST','/api/v1/device/service/access/batch',tenant,{'service_access_id':access['id'],'device_list':[{'device_name':name,'device_number':expected,'device_config_id':cfg['id'],'protocol_config':protocol}]})
        if isinstance(result,list) and len(result)==1:d=result[0]
        else:
            hits=[r for r in api('GET','/api/v1/device/list',tenant,query={'name':name,'page':1,'page_size':10})['list'] if r['name']==name]
            assert len(hits)==1;d=hits[0]
        assert d.get('id') and d['device_number'].startswith('svc-') and d['device_number']!=expected
        state['profiles'][kind]={'voucher':voucher,'device_number':expected,'device_id':d['id'],'access_id':access['id']}
        save_private('reviewed-bound.json',state)
        print('PASS reviewed',kind,'real discovery and bind API',flush=True)
    assert len({x['device_id'] for x in state['profiles'].values()})==3

def eq(x,y):return not isinstance(x,bool) and isinstance(x,(int,float)) and math.isclose(x,y,abs_tol=1e-8,rel_tol=0)

def current(tenant,kind,info):
    did=info['device_id']
    records=api('GET','/api/v1/telemetry/datas/current/'+did,tenant)
    if not isinstance(records,list):return
    r={x['key']:x for x in records if x.get('device_id')==did and x.get('ts') is not None}
    v={k:x.get('value') for k,x in r.items()}
    p,source,host,path,unit,metric,series,tz,market,n,period,license,attr,url=settings(kind)
    wanted=dict(provider_id=p,source_id=source,unit=unit,metric=metric,series_type=series,source_timezone=tz,market_timezone=market,region=kind,data_license=license,attribution=attr,data_source_url=url,data_changes='Source periods normalized to UTC; values converted to canonical units; no interpolation')
    if any(v.get(k)!=val for k,val in wanted.items()) or v.get('has_current') is not True or not eq(v.get('current_value'),n):return
    a,b=parse_ts(v['current_valid_from']),parse_ts(v['current_valid_to'])
    ts=parse_ts(r['current_value']['ts']);fetched=parse_ts(v['fetched_at']);obs=parse_ts(v['observed_at'])
    if not (a%period==0 and b-a==period and a<=ts<b and abs(obs-fetched)<.01 and 0<=time.time()-fetched<(3600 if kind=='DE-LU' else 900)):return
    data=json.loads(v['series_json']) if isinstance(v['series_json'],str) else v['series_json']
    if not isinstance(data,list) or not eq(v.get('interval_count'),len(data)) or not eq(v.get('gap_count'),0):return
    if not all(x['start'].endswith('Z') and x['end'].endswith('Z') and parse_ts(x['end'])-parse_ts(x['start'])==period and eq(x.get('value'),n) for x in data):return
    if not any(parse_ts(x['start'])==a and parse_ts(x['end'])==b for x in data):return
    return {'ts':ts,'value':n}

def readback():
    _,tenant=init();state=read_private('reviewed-bound.json');profiles=state['profiles'];assert set(profiles)==set(KINDS)
    def discover(info,bound):
        return any(r.get('device_number')==info['device_number'] and r.get('is_bind',False) is bound for r in rows(tenant,info['voucher']))
    for kind in KINDS:
        info=profiles[kind];did=info['device_id']
        wait(kind,'bound device discovery',lambda:discover(info,True))
        seen=wait(kind,'current telemetry and provenance',lambda:current(tenant,kind,info),seconds=(950 if kind=='DE-LU' else 350))
        def history():
            r=api('GET','/api/v1/telemetry/datas/history',tenant,query={'device_id':did,'key':'current_value','start_time':state['started']-120,'end_time':int(time.time())+1})
            return isinstance(r,list) and any(x.get('device_id')==did and x.get('key')=='current_value' and eq(x.get('value'),seen['value']) and abs(parse_ts(x['ts'])-seen['ts'])<2 for x in r)
        wait(kind,'history confirmed',history)
        wait(kind,'online state',lambda:(lambda r:r.get('is_online')==1 and r.get('device_status')==1)(api('GET','/api/v1/device/online/status/'+did,tenant)))
    for kind in KINDS:
        info=profiles[kind]
        api('DELETE','/api/v1/device/'+info['device_id'],tenant)
        wait(kind,'unbound device discovery',lambda:discover(info,False),seconds=100)

if __name__=='__main__':
    if sys.argv[1]=='bind':bind()
    elif sys.argv[1]=='readback':readback()
    else:raise ValueError('unrecognized phase')
