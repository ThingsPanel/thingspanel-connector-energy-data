#!/usr/bin/env python3
"""Create two isolated virtual forecasts through real tenant discovery and bind API."""
from lab_api import *
import subprocess
from fixture import KINDS, access_request, number_for, model_fields, phase_write

admin,tenant=init()
print("PASS D012 tenant auth",flush=True)
catalog=api('GET','/api/v1/plugin/catalog',admin)
entry=next(e for e in catalog if e['id']=='energy-data')
assert entry['installation']['state']=='enabled' and entry['installation']['health']=='ok'
print('PASS D012 enabled catalog',flush=True)
plugin=api('GET','/api/v1/service/plugin/info',tenant,query={'service_identifier':'energy-data'})
assert isinstance(plugin,dict) and plugin.get('id')
plugin_id=plugin['id']
print('PASS D012 service plugin',flush=True)
form=api('GET','/api/v1/service/access/voucher/form',tenant,query={'service_plugin_id':plugin_id})
assert 'energy_config' in json.dumps(form) and 'auth_token' in json.dumps(form)
print('PASS D012 voucher form',flush=True)
anchor=(int(time.time())//300)*300
phase_write('baseline',anchor)
print('PASS D012 fixture state',flush=True)
state={'anchor':anchor,'profiles':{}}
for i,kind in enumerate(KINDS):
    body,headers=access_request(kind,plugin_id)
    voucher=body['voucher']
    expected=number_for(kind)
    name=body['name']
    assert body['operation_key']==headers['Idempotency-Key'] and len(voucher.encode())<=999
    print('PASS',kind,'access request preflight',flush=True)
    try:
        access=api('POST','/api/v1/service/access',tenant,body,headers=headers)
    except (RuntimeError, TimeoutError, urllib.error.URLError):
        # The fixed category is safe to export; do not re-submit on uncertainty.
        print('FAIL',kind,'access create API',flush=True)
        raise
    assert isinstance(access,dict) and access.get('id')
    assert access.get('operation_key')==body['operation_key']
    print('PASS',kind,'access create',flush=True)
    discovered=api('GET','/api/v1/service/access/device/list',tenant,query={'voucher':voucher,'page':1,'page_size':10})
    rows=discovered.get('list',[])
    assert len(rows)==1 and rows[0]['device_number']==expected and rows[0].get('is_bind',False) is False
    protocol_raw=rows[0]['protocol_config']
    protocol=json.loads(protocol_raw)
    # Assert producer supplies the identifier, NOT a harness workaround.
    assert protocol=={'remote_id':'ci-'+kind,'device_number':expected}
    print('PASS',kind,'external identity discovery',flush=True)
    template=api('POST','/api/v1/device/template',tenant,{'name':name,'description':'Synthetic D012 forecast lab fixture'})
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
    subprocess.run(['python3','tools/scope_sync.py','once','--stack-dir',os.getcwd()],check=True,stdout=subprocess.DEVNULL,stderr=subprocess.DEVNULL)
    print('PASS',kind,'scope refresh',flush=True)
assert len({p['device_id'] for p in state['profiles'].values()})==len(KINDS)
