#!/usr/bin/env python3
"""Create isolated fixture devices through real tenant discovery and bind API."""
from lab_api import *
import subprocess
import sys
from diagnostic_evidence import scope
from fixture import KINDS, BIND_KINDS, INITIAL_KINDS, voucher_for, number_for, source_for, model_fields, phase_write

admin,tenant=init()
catalog=api('GET','/api/v1/plugin/catalog',admin)
entry=next(e for e in catalog if e['id']=='energy-data')
assert entry['installation']['state']=='enabled' and entry['installation']['health']=='ok'
plugin=api('GET','/api/v1/service/plugin/info',tenant,query={'service_identifier':'energy-data'})
assert isinstance(plugin,dict) and plugin.get('id')
plugin_id=plugin['id']
form=api('GET','/api/v1/service/access/voucher/form',tenant,query={'service_plugin_id':plugin_id})
assert 'energy_config' in json.dumps(form) and 'auth_token' in json.dumps(form)
anchor=(int(time.time())//60)*60-60
phase_write('baseline',anchor)
state={'anchor':anchor,'profiles':{}}
for i,kind in enumerate(BIND_KINDS):
    voucher=voucher_for(kind)
    expected=number_for(kind)
    name='TP819-P014-CI-'+kind
    access=api('POST','/api/v1/service/access',tenant,{'name':name,'service_plugin_id':plugin_id,'voucher':voucher},
               headers={'Idempotency-Key':'tp819-p014-'+kind+'-access'})
    assert isinstance(access,dict) and access.get('id')
    print('PASS',kind,'access create',flush=True)
    # The exact NESO configs share 60s and D012 DK1/DK2 share 300s. Respect them;
    # only bounded read-only discovery retries, never shorten the config rate.
    deadline=time.monotonic()+(360 if kind=="energinet-dk2" else 150 if kind in INITIAL_KINDS else 0)
    while True:
        try:
            discovered=api('GET','/api/v1/service/access/device/list',tenant,query={'voucher':voucher,'page':1,'page_size':10})
            rows=discovered.get('list',[])
            if rows or kind not in INITIAL_KINDS:break
        except (RuntimeError,TimeoutError,urllib.error.URLError):
            if kind not in INITIAL_KINDS:raise
        if time.monotonic()>=deadline:raise RuntimeError('initial fixture discovery not ready')
        time.sleep(5)
    assert len(rows)==1 and rows[0]['device_number']==expected and rows[0].get('is_bind',False) is False
    protocol_raw=rows[0]['protocol_config']
    protocol=json.loads(protocol_raw)
    # Assert producer supplies the identifier, NOT a harness workaround.
    assert protocol=={'remote_id':source_for(kind),'device_number':expected}
    print('PASS',kind,'external identity discovery',flush=True)
    template=api('POST','/api/v1/device/template',tenant,{'name':name,'description':'Synthetic P014 read-only lab fixture'})
    if isinstance(template,dict) and template.get('id'):
        template_id=template['id']
    else:
        hits=[r for r in api('GET','/api/v1/device/template',tenant,query={'name':name,'page':1,'page_size':10})['list'] if r['name']==name]
        assert len(hits)==1
        template_id=hits[0]['id']
    for field in model_fields(kind):
        api('POST','/api/v1/device/model/telemetry',tenant,{**field,'device_template_id':template_id})
    cfg=api('POST','/api/v1/device_config',tenant,{'name':name+'-config','device_type':'1','protocol_type':'MQTT','device_conn_type':'B','device_template_id':template_id})
    assert isinstance(cfg,dict) and cfg.get('id')
    print('PASS',kind,'native model config create',flush=True)
    result=api('POST','/api/v1/device/service/access/batch',tenant,{'service_access_id':access['id'],'device_list':[{'device_name':name,'device_number':expected,'device_config_id':cfg['id'],'protocol_config':protocol_raw}]})
    if isinstance(result,list) and len(result)==1:
        d=result[0]
    else:
        hits=[r for r in api('GET','/api/v1/device/list',tenant,query={'name':name,'page':1,'page_size':10})['list'] if r['name']==name]
        assert len(hits)==1
        d=hits[0]
    assert d.get('id') and d['device_number']!=expected and d['device_number'].startswith('svc-')
    state['profiles'][kind]={'voucher':voucher,'device_number':expected,'device_id':d['id'],'access_id':access['id']}
    save_private('p014-bound.json',state)
    print('PASS',kind,'real discovery and bind API',flush=True)
    scope(kind,'bind')
    if kind in INITIAL_KINDS:
        scope(kind,'before')
        # Genuine official broker scope reconciliation on the isolated runner.
        # Long-rate profiles cannot wait for all later profiles' 60/300s discovery gaps.
        scope_tool=ROOT/'tools'/'scope_sync.py'
        assert scope_tool.is_file()
        try:
            subprocess.run([sys.executable,str(scope_tool),'once','--stack-dir',str(ROOT)],
                           check=True,capture_output=True,timeout=90)
        except (subprocess.CalledProcessError,subprocess.TimeoutExpired):
            print('FAIL',kind,'official broker scope refresh',flush=True)
            raise RuntimeError('official isolated scope refresh failed') from None
        print('PASS',kind,'official broker scope refresh',flush=True)
        scope(kind,'after')
assert len({p['device_id'] for p in state['profiles'].values()})==len(KINDS)
