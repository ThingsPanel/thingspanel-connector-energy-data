"""Single authorized synthetic source on disposable stock Linux, actual tenant API."""
from lab_api import api,init,read_private,save_private
from fixture import *
import math,os,subprocess,sys,time,urllib.error,tempfile,secrets
kind='fi265'
project=os.environ['TP819_PROJECT']
assert os.environ.get('GITHUB_ACTIONS')=='true' and os.environ.get('GITHUB_REPOSITORY')=='ThingsPanel/thingspanel-connector-energy-data'
assert os.environ.get('GITHUB_REF')=='refs/heads/tp819/p014-d024-connect-retry-smoke' and os.environ.get('RUNNER_ENVIRONMENT')=='github-hosted'
assert os.environ.get('RUNNER_OS')=='Linux' and os.environ.get('RUNNER_ARCH')=='X64' and os.getuid()==0
assert re.fullmatch(r'tp819-ci-[0-9]+-[0-9]+',project)
assert Path.cwd().resolve()==Path(os.environ['RUNNER_TEMP'])/project/'stack'==Path(os.environ['TP819_LAB_DIR'])
def passed(label):print('PASS D024',kind,label,flush=True)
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
    assert call('docker','inspect','--format','{{.Image}}',cid).strip()==os.environ['TP819_D024_IMAGE']
    with tempfile.TemporaryDirectory(dir=Path.cwd().parent/'private') as tmp:
        p=Path(tmp)/'app';call('docker','cp',cid+':/app',str(p))
        assert hashlib.sha256(p.read_bytes()).hexdigest()==os.environ['TP819_D024_APP_SHA']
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
    return len(rows)==1 and rows[0].get('device_number')==number() and rows[0].get('is_bind',False) is bound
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
    v=voucher();name='TP819-D024-'+kind;op='tp819-d024-'+kind+'-access'
    set_phase('baseline',int(time.time())-30)
    started=int(time.time())
    access=api('POST','/api/v1/service/access',tenant,{'name':name,'service_plugin_id':pid,'voucher':v,'operation_key':op},headers={'Idempotency-Key':op})
    aid=access.get('id');assert valid_uuid(aid) and access.get('operation_key')==op;passed('access created')
    access_page(accesses(tenant,pid),tid,pid,aid,v);passed('access voucher and tenant persisted')
    # Positive model/config create before any provider fetch.
    t=api('POST','/api/v1/device/template',tenant,{'name':name,'description':'D024 isolated synthetic model'})
    if isinstance(t,dict) and t.get('id'):model=t['id']
    else:
        hits=[r for r in api('GET','/api/v1/device/template',tenant,query={'name':name,'page':1,'page_size':10})['list'] if r.get('name')==name]
        assert len(hits)==1;model=hits[0]['id']
    assert valid_uuid(model)
    for f in fields():api('POST','/api/v1/device/model/telemetry',tenant,{**f,'device_template_id':model})
    cfg=api('POST','/api/v1/device_config',tenant,{'name':name+'-config','device_type':'1','protocol_type':'MQTT','device_conn_type':'B','device_template_id':model})
    assert valid_uuid(cfg.get('id'));passed('native model config')
    device_page(devices(tenant,aid));passed('unbound access empty')
    rows=discovery(tenant,v);assert verify_discovery(rows,False)
    proto=rows[0]['protocol_config'];assert json.loads(proto)=={'remote_id':config()['source_id'],'device_number':number()}
    passed('external identity discovery')
    result=api('POST','/api/v1/device/service/access/batch',tenant,{'service_access_id':aid,'device_list':[{'device_name':name,'device_number':number(),'device_config_id':cfg['id'],'protocol_config':proto}]})
    if isinstance(result,list) and len(result)==1:r=result[0]
    else:
        page=devices(tenant,aid);assert page['total']==1 and len(page['list'])==1;r=page['list'][0]
    did=r.get('id');assert valid_uuid(did) and r['device_number'].startswith('svc-') and r['device_number']!=number()
    passed('actual binding')
    device_page(devices(tenant,aid),did);passed('bound service filter')
    access_page(accesses(tenant,pid),tid,pid,aid,v)
    save_private('d024-bound.json',{'started':started,'voucher':v,'access_id':aid,'device_id':did,'plugin_id':pid,'tenant_id':tid,'user_id':uid,'kind':kind})
    subprocess.run(['python3','tools/scope_sync.py','once','--stack-dir',os.getcwd()],check=True,stdout=subprocess.DEVNULL,stderr=subprocess.DEVNULL)
    passed('official single scope refresh')

def set_phase(phase,end):
    p=Path.cwd().parent/'private/fixture/state.json'
    tmp=p.with_name('state.next')
    tmp.write_text(json.dumps({'phase':phase,'end':end}));tmp.chmod(0o444);tmp.replace(p)
    save_private('d024-phase.json',{'phase':phase,'end':end})

def readback():
    admin,tenant=init();st=read_private('d024-bound.json')
    assert st['kind']==kind and tenant_identity(tenant)==(st['tenant_id'],st['user_id'])
    aid=st['access_id'];did=st['device_id'];pid=st['plugin_id'];v=st['voucher'];assert v==voucher()
    access_page(accesses(tenant,pid),st['tenant_id'],pid,aid,v)
    device_page(devices(tenant,aid),did)
    def wait(label,fn,seconds=250):
        deadline=time.monotonic()+seconds
        while time.monotonic()<deadline:
            try:
                x=fn()
                if x:passed(label);return x
            except (RuntimeError,TimeoutError,urllib.error.URLError,KeyError,TypeError,ValueError):pass
            time.sleep(4)
        print('FAIL D024 '+kind+' '+label,flush=True)
        raise RuntimeError('gate timeout')
    def current():
        rows=api('GET','/api/v1/telemetry/datas/current/'+did,tenant)
        assert isinstance(rows,list)
        assert DUMMY not in json.dumps(rows)
        return {r['key']:r for r in rows if r.get('device_id')==did and r.get('ts') is not None}
    def history():
        rows=api('GET','/api/v1/telemetry/datas/history',tenant,query={'device_id':did,'key':'latest_completed_value','start_time':st['started']-600,'end_time':int(time.time())+1})
        assert isinstance(rows,list) and DUMMY not in json.dumps(rows)
        return sorted((parse_ts(r['ts']),r['value']) for r in rows if r.get('device_id')==did and r.get('key')=='latest_completed_value')
    diagnostic_categories=set()
    def verify(end,value):
        raw=api('GET','/api/v1/telemetry/datas/current/'+did,tenant)
        category,out=classify_current(raw,did,end,value,time.time(),config())
        diagnostic_categories.add(category)
        return out
    def diagnose():
        # Only finite whitelisted labels and aggregate categories leave private logs.
        for category in sorted(diagnostic_categories):
            print('DIAG D024 fi265 baseline-category='+category,flush=True)
        def label(name,status):
            print('DIAG D024 fi265 '+name+'='+status,flush=True)
        try:
            logs=subprocess.check_output(['docker','logs',project+'-simulator'],stderr=subprocess.STDOUT,text=True,timeout=15)
            label('fixture-baseline','seen' if re.search(r'D024 fixture served baseline$',logs,re.M) else 'not-seen')
            label('fixture-rejection','seen' if 'D024 fixture rejected' in logs else 'not-seen')
            label('fixture-baseline-count','multiple' if len(re.findall(r'D024 fixture served baseline$',logs,re.M))>1 else 'zero-or-one')
        except (subprocess.SubprocessError,OSError):
            label('fixture-baseline','unavailable')
        try:
            row=json.loads(call('docker','exec','tp-agent-'+project,'cat','/run/agent/state/state.json.activation'))['instances']['energy-data']
            cid=row['container_id'];assert re.fullmatch(r'[0-9a-f]{64}',cid)
            logs=subprocess.check_output(['docker','logs',cid],stderr=subprocess.STDOUT,text=True,timeout=15)
            label('runtime-publish-warning','seen' if 'MQTT telemetry/status publish failed' in logs else 'not-seen')
            label('runtime-upstream-warning','seen' if 'upstream poll or mapping unavailable' in logs else 'not-seen')
        except (subprocess.SubprocessError,OSError,KeyError,ValueError,AssertionError):
            label('runtime-publish-warning','unavailable')
        try:
            status=api('GET','/api/v1/device/online/status/'+did,tenant)
            label('stock-online','online' if status.get('is_online')==1 and status.get('device_status')==1 else 'not-online')
        except (RuntimeError,TypeError,ValueError,AttributeError,urllib.error.URLError):
            label('stock-online','unavailable')
        try:
            label('stock-history','nonempty' if history() else 'empty')
        except (RuntimeError,TypeError,ValueError,AssertionError,urllib.error.URLError):
            label('stock-history','unavailable')
    def fixture_count(phase):
        logs=subprocess.check_output(['docker','logs',project+'-simulator'],stderr=subprocess.STDOUT,text=True,timeout=15)
        assert 'D024 fixture rejected' not in logs and DUMMY not in logs
        return len(re.findall(r'D024 fixture served '+phase+'$',logs,re.M))
    wait('bound discovery',lambda:verify_discovery(discovery(tenant,v),True),60)
    end=read_private('d024-phase.json')['end']
    try:
        ts,rows=wait('baseline completed estimate and observed source end',lambda:verify(end,25.392))
    except RuntimeError:
        diagnose()
        raise
    hist=wait('baseline history',lambda:history() if history() else None)
    # Fresh separate actual stock tenant, no access to the first tenant's device.
    # Never send the victim voucher to the foreign tenant.
    foreign_creds={'email':'tp819-d024-foreign@example.invalid','password':'Aa9!'+secrets.token_hex(9)}
    from lab_api import login
    api('POST','/api/v1/user',admin,{**foreign_creds,'name':'D024 isolated foreign tenant','phone_number':'2025550199','remark':'synthetic lab only'})
    foreign=login(foreign_creds)
    ft=api('GET','/api/v1/user/tenant/id',foreign)
    detail=api('GET','/api/v1/user/detail',foreign)
    assert ft!=st['tenant_id'] and detail['tenant_id']==ft and detail['authority']=='TENANT_ADMIN'
    pg=accesses(foreign,pid);assert pg['total']==0 and pg['list']==[]
    for path,query in (( '/api/v1/telemetry/datas/current/'+did,None),('/api/v1/telemetry/datas/history',{'device_id':did,'key':'latest_completed_value','start_time':st['started']-600,'end_time':int(time.time())+1})):
        try: result=api('GET',path,foreign,query=query)
        except RuntimeError: continue
        assert result in (None,[],{}) and DUMMY not in json.dumps(result)
    passed('foreign tenant cannot read current or history')

    assert len(hist)==1 and hist[0][1]==25.392
    # Classify actual DB clock; not assumed. The fixture chooses distinct end/fetch.
    assert abs(hist[0][0]-ts)<2
    print('PASS D024 '+kind+' history clock='+('provider-end' if abs(hist[0][0]-end)<2 else 'ingestion-or-fetch'),flush=True)
    for phase in ('repeat','stale','interval','error'):
        old_count=fixture_count(phase)
        set_phase(phase,end if phase in ('repeat','older') else int(time.time())-20)
        wait('fixture request '+phase,lambda:fixture_count(phase)>old_count)
        # Wait scope/publish sync after observed HTTP response.
        time.sleep(20)
        assert current()==rows and history()==hist
        passed('no new current or history '+phase)
    new_end=int(time.time())-30;assert new_end>end
    set_phase('recovery',new_end)
    ts2,rows2=wait('zero recovery',lambda:verify(new_end,0))
    assert ts2>ts
    hist2=wait('recovery history',lambda:history() if len(history())>=2 else None)
    assert len(hist2)==2 and hist2[0]==hist[0] and hist2[1][1]==0
    wait('online',lambda:(lambda r:r.get('is_online')==1 and r.get('device_status')==1)(api('GET','/api/v1/device/online/status/'+did,tenant)))
    api('DELETE','/api/v1/device/'+did,tenant)
    wait('unbound discovery',lambda:verify_discovery(discovery(tenant,v),False),90)
    device_page(devices(tenant,aid));passed('unbound service filter')
    api('DELETE','/api/v1/service/access/'+aid,tenant)
    remaining=accesses(tenant,pid);assert remaining['total']==0 and remaining['list']==[];passed('access deleted')

if __name__=='__main__':
    assert len(sys.argv)==2 and sys.argv[1] in ('bind','readback')
    globals()[sys.argv[1]]()
