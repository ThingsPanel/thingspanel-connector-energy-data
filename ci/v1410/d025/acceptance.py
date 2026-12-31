"""Single authorized synthetic source on disposable stock Linux, actual tenant API."""
from lab_api import api,init,read_private,save_private
from fixture import *
import math,os,subprocess,sys,time,urllib.error,tempfile
kind=os.environ['TP819_D025_KIND']
assert kind in PROFILES
project=os.environ['TP819_PROJECT']
assert os.environ.get('GITHUB_ACTIONS')=='true' and os.environ.get('GITHUB_REPOSITORY')=='ThingsPanel/thingspanel-connector-energy-data'
assert os.environ.get('GITHUB_REF')=='refs/heads/tp819/p014-d025-final-artifact-smoke' and os.environ.get('RUNNER_ENVIRONMENT')=='github-hosted'
assert os.environ.get('RUNNER_OS')=='Linux' and os.environ.get('RUNNER_ARCH')=='X64' and os.getuid()==0
assert re.fullmatch(r'tp819-ci-[0-9]+-[0-9]+',project)
assert Path.cwd().resolve()==Path(os.environ['RUNNER_TEMP'])/project/'stack'==Path(os.environ['TP819_LAB_DIR'])
def passed(label):print('PASS D025',kind,label,flush=True)
def call(*args):return subprocess.check_output(args,stderr=subprocess.DEVNULL,text=True,timeout=30)
def verified_runtime():
    sim=project+'-simulator'
    x=json.loads(call('docker','inspect',sim))[0]
    assert x['State']['Running'] and x['Config']['User']=='65534:65534' and x['HostConfig']['ReadonlyRootfs'] is True
    assert x['HostConfig']['PortBindings'] in (None,{})
    assert set(x['NetworkSettings']['Networks'])=={project+'_thingspanel_network'}
    assert x['NetworkSettings']['Networks'][project+'_thingspanel_network']['IPAddress']==IP
    agent='tp-agent-'+project
    row=json.loads(call('docker','exec',agent,'cat','/run/agent/state/state.json.activation'))['instances']['energy-data']
    cid=row['container_id'];assert re.fullmatch('[0-9a-f]{64}',cid)
    assert call('docker','inspect','--format','{{.Id}}',cid).strip()==cid
    assert call('docker','inspect','--format','{{.Image}}',cid).strip()==os.environ['TP819_D025_IMAGE']
    with tempfile.TemporaryDirectory(dir=Path.cwd().parent/'private') as tmp:
        p=Path(tmp)/'app';call('docker','cp',cid+':/app',str(p))
        assert hashlib.sha256(p.read_bytes()).hexdigest()==os.environ['TP819_D025_APP_SHA']
    assert {l.split()[0] for l in call('docker','exec',cid,'getent','hosts',HOST).splitlines() if l.strip()}=={IP}
    env=json.loads(call('docker','inspect','--format','{{json .Config.Env}}',cid))
    assert [e for e in env if e.startswith('ENERGY_DATA_ALLOWED_CIDRS=')]==['ENERGY_DATA_ALLOWED_CIDRS='+IP+'/32']
    passed('running exact local app and fixture DNS')
def tenant_identity(tenant):
    # These endpoints are authenticated by the actual stock server;
    # do not parse, inspect, or print the session token.
    server_tenant=api('GET','/api/v1/user/tenant/id',tenant)
    detail=api('GET','/api/v1/user/detail',tenant)
    return verify_tenant_detail(server_tenant,detail)
def accesses(tenant,pid):
    return api('GET','/api/v1/service/access/list',tenant,query={'service_plugin_id':pid,'page':1,'page_size':10})
def devices(tenant,aid):
    return api('GET','/api/v1/device',tenant,query={'service_access_id':aid,'page':1,'page_size':10})
def discovery(tenant,v):
    result=api('GET','/api/v1/service/access/device/list',tenant,query={'voucher':v,'page':1,'page_size':10})
    assert isinstance(result,dict) and isinstance(result.get('list'),list)
    return result['list']
def verify_discovery(rows,bound):
    return len(rows)==1 and rows[0].get('device_number')==number(kind) and rows[0].get('is_bind',False) is bound
def form_valid(form):
    if not isinstance(form,list):return False
    rows=[r for r in form if isinstance(r,dict) and r.get('dataKey')=='energy_config']
    if len(rows)!=1:return False
    r=rows[0];rule=r.get('validate')
    return r.get('type')=='input' and isinstance(rule,dict) and rule.get('required') is True and rule.get('type')=='string'
def bind():
    verified_runtime()
    admin,tenant=init();tid,uid=tenant_identity(tenant);passed('tenant role')
    plugin=api('GET','/api/v1/service/plugin/info',tenant,query={'service_identifier':'energy-data'})
    pid=plugin['id'];assert valid_uuid(pid)
    assert form_valid(api('GET','/api/v1/service/access/voucher/form',tenant,query={'service_plugin_id':pid}));passed('voucher form')
    page=accesses(tenant,pid)
    assert page['total']==0 and page['list']==[]
    v=voucher(kind);name='TP819-D025-'+kind;op='tp819-d025-'+kind+'-access'
    access=api('POST','/api/v1/service/access',tenant,{'name':name,'service_plugin_id':pid,'voucher':v,'operation_key':op},headers={'Idempotency-Key':op})
    aid=access.get('id');assert valid_uuid(aid) and access.get('operation_key')==op;passed('access created')
    access_page(accesses(tenant,pid),tid,pid,aid,v);passed('access voucher and tenant persisted')
    # Positive model/config create before any provider fetch.
    t=api('POST','/api/v1/device/template',tenant,{'name':name,'description':'D025 isolated synthetic model'})
    if isinstance(t,dict) and t.get('id'):model=t['id']
    else:
        hits=[r for r in api('GET','/api/v1/device/template',tenant,query={'name':name,'page':1,'page_size':10})['list'] if r.get('name')==name]
        assert len(hits)==1;model=hits[0]['id']
    assert valid_uuid(model)
    for f in fields():api('POST','/api/v1/device/model/telemetry',tenant,{**f,'device_template_id':model})
    cfg=api('POST','/api/v1/device_config',tenant,{'name':name+'-config','device_type':'1','protocol_type':'MQTT','device_conn_type':'B','device_template_id':model})
    assert valid_uuid(cfg.get('id'));passed('native model config')
    device_page(devices(tenant,aid));passed('unbound access empty')
    # Source uses actual wall clock with one-hour UTC anchor. Do not start
    # within the last 5 minutes of a period; no configured cadence change.
    remain=3600-time.time()%3600
    if remain<300:time.sleep(remain+3)
    started=int(time.time())
    rows=discovery(tenant,v);assert verify_discovery(rows,False)
    proto=rows[0]['protocol_config'];assert json.loads(proto)=={'remote_id':config(kind)['source_id'],'device_number':number(kind)}
    passed('external identity discovery')
    result=api('POST','/api/v1/device/service/access/batch',tenant,{'service_access_id':aid,'device_list':[{'device_name':name,'device_number':number(kind),'device_config_id':cfg['id'],'protocol_config':proto}]})
    if isinstance(result,list) and len(result)==1:r=result[0]
    else:
        page=devices(tenant,aid);assert page['total']==1 and len(page['list'])==1;r=page['list'][0]
    did=r.get('id');assert valid_uuid(did) and r['device_number'].startswith('svc-') and r['device_number']!=number(kind)
    passed('actual binding')
    device_page(devices(tenant,aid),did);passed('bound service filter')
    access_page(accesses(tenant,pid),tid,pid,aid,v)
    save_private('d025-bound.json',{'started':started,'voucher':v,'access_id':aid,'device_id':did,'plugin_id':pid,'tenant_id':tid,'user_id':uid,'kind':kind})
    subprocess.run(['python3','tools/scope_sync.py','once','--stack-dir',os.getcwd()],check=True,stdout=subprocess.DEVNULL,stderr=subprocess.DEVNULL)
    passed('official single scope refresh')

def readback():
    _,tenant=init();st=read_private('d025-bound.json')
    assert st['kind']==kind and tenant_identity(tenant)==(st['tenant_id'],st['user_id'])
    aid=st['access_id'];did=st['device_id'];pid=st['plugin_id'];v=st['voucher'];assert v==voucher(kind)
    access_page(accesses(tenant,pid),st['tenant_id'],pid,aid,v)
    device_page(devices(tenant,aid),did)
    def wait(label,fn,seconds=190):
        end=time.monotonic()+seconds
        while time.monotonic()<end:
            try:
                x=fn()
                if x:passed(label);return x
            except (RuntimeError,TimeoutError,urllib.error.URLError,KeyError,TypeError,ValueError):pass
            time.sleep(4)
        print('FAIL D025',kind,label,flush=True)
        raise RuntimeError('gate timeout')
    def eq(a,b):return isinstance(a,(int,float)) and not isinstance(a,bool) and math.isclose(a,b,abs_tol=1e-8,rel_tol=0)
    wait('bound discovery',lambda:verify_discovery(discovery(tenant,v),True),40)
    c=config(kind);vals_expected=PROFILES[kind][-1];last=['no-current']
    def current():
        rows=api('GET','/api/v1/telemetry/datas/current/'+did,tenant)
        if not isinstance(rows,list):return None
        rows={r['key']:r for r in rows if r.get('device_id')==did and r.get('ts') is not None}
        if not rows:return None
        vals={k:r.get('value') for k,r in rows.items()}
        last[0]='provenance'
        meta={k:c[k] for k in ('provider_id','source_id','metric','series_type','market_timezone','region','attribution','data_license','data_source_url')}
        meta.update(unit='W',source_timezone='UTC',data_changes='Source UTC end-keyed period-average watts; only adjacent one-hour periods retained; first endpoint and uncertain gaps omitted; no interpolation')
        if any(vals.get(k)!=want for k,want in meta.items()):return None
        last[0]='period-value'
        if vals.get('has_current') is not True or vals.get('has_next') is not True or not eq(vals.get('current_value'),vals_expected[0]) or not eq(vals.get('next_value'),vals_expected[1]):return None
        last[0]='time'
        obs=parse_ts(vals['observed_at']);fetched=parse_ts(vals['fetched_at']);ts=parse_ts(rows['current_value']['ts'])
        a=int(obs)//3600*3600
        if not(0<=time.time()-obs<300 and 0<=time.time()-ts<300 and abs(obs-fetched)<.01 and st['started']-2<=obs<=time.time()):return None
        assert HOST not in json.dumps(vals) and '/estimate/' not in json.dumps(vals)
        last[0]='series'
        periods=json.loads(vals['series_json']) if isinstance(vals['series_json'],str) else vals['series_json']
        if not isinstance(periods,list) or len(periods)!=3 or not eq(vals['interval_count'],3) or not eq(vals['gap_count'],1):return None
        for i,(offset,value) in enumerate(zip((0,1,4),vals_expected)):
            p=periods[i]
            if not p['start'].endswith('Z') or not p['end'].endswith('Z') or parse_ts(p['start'])!=a+offset*3600 or parse_ts(p['end'])!=a+(offset+1)*3600 or not eq(p['value'],value):return None
        for key,when in [('current_valid_from',a),('current_valid_to',a+3600),('next_valid_from',a+3600),('next_valid_to',a+7200)]:
            if parse_ts(vals[key])!=when:return None
        return ts
    try:seen=wait('current forecast and provenance',current)
    except RuntimeError:
        print('DIAG D025',kind,'current-category='+last[0],flush=True);raise
    def history():
        rows=api('GET','/api/v1/telemetry/datas/history',tenant,query={'device_id':did,'key':'current_value','start_time':st['started']-10,'end_time':int(time.time())+1})
        return isinstance(rows,list) and any(r.get('device_id')==did and r.get('key')=='current_value' and eq(r.get('value'),vals_expected[0]) and r.get('ts') is not None and abs(parse_ts(r['ts'])-seen)<2 for r in rows)
    wait('history current value',history)
    wait('online',lambda:(lambda r:r.get('is_online')==1 and r.get('device_status')==1)(api('GET','/api/v1/device/online/status/'+did,tenant)))
    api('DELETE','/api/v1/device/'+did,tenant)
    wait('unbound discovery',lambda:verify_discovery(discovery(tenant,v),False),90)
    device_page(devices(tenant,aid));passed('unbound service filter')
    api('DELETE','/api/v1/service/access/'+aid,tenant)
    remaining=accesses(tenant,pid);assert remaining['total']==0 and remaining['list']==[];passed('access deleted')
    logs=subprocess.check_output(['docker','logs',project+'-simulator'],stderr=subprocess.STDOUT,text=True,timeout=10)
    assert len(re.findall(r'D025 fixture baseline-accepted$',logs,re.M))==1 and 'D025 fixture unexpected-response-attempt' not in logs
    passed('single source GET')

if __name__=='__main__':
    assert len(sys.argv)==2 and sys.argv[1] in ('bind','readback')
    globals()[sys.argv[1]]()
