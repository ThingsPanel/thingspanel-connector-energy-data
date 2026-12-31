"""Single temporary tenant/source/binding. No scheduler or identity injection."""
from lab_api import *
from fixture import *
import re,subprocess
def call(*args): return subprocess.check_output(args,stderr=subprocess.DEVNULL,text=True,timeout=30)
def verify_fixture_dns():
    agent='tp-agent-'+os.environ['TP819_PROJECT']
    row=json.loads(call('docker','exec',agent,'cat','/run/agent/state/state.json.activation'))['instances']['energy-data']
    cid=row['container_id'];assert re.fullmatch('[0-9a-f]{64}',cid)
    assert call('docker','inspect','--format','{{.Id}}',cid).strip()==cid
    text=call('docker','exec',cid,'getent','hosts',HOST)
    assert {line.split()[0] for line in text.splitlines() if line.strip()}=={IP}
    env=json.loads(call('docker','inspect','--format','{{json .Config.Env}}',cid))
    assert 'ENERGY_DATA_ALLOWED_CIDRS='+IP+'/32' in env
    print('PASS D003 exact private fixture DNS and allowlist',flush=True)
verify_fixture_dns()
admin,tenant=init(); print('PASS D003 tenant auth',flush=True)
plugin=api('GET','/api/v1/service/plugin/info',tenant,query={'service_identifier':'energy-data'})
assert isinstance(plugin,dict) and plugin.get('id'); print('PASS D003 service plugin',flush=True)
form=api('GET','/api/v1/service/access/voucher/form',tenant,query={'service_plugin_id':plugin['id']})
assert 'energy_config' in json.dumps(form) and 'auth_token' in json.dumps(form); print('PASS D003 voucher form',flush=True)
body,headers=access_request(plugin['id'])
assert body['operation_key']==headers['Idempotency-Key'];assert len(body['voucher'].encode())<=999
access=api('POST','/api/v1/service/access',tenant,body,headers=headers)
assert access.get('id') and access.get('operation_key')==body['operation_key']; print('PASS D003 access create',flush=True)
persisted=api('GET','/api/v1/service/access/list',tenant,query={'service_plugin_id':plugin['id'],'page':1,'page_size':100})['list']
p=[r for r in persisted if r.get('id')==access['id']]
assert len(p)==1 and p[0]['voucher']==body['voucher']; print('PASS D003 persisted exact voucher',flush=True)

name=body['name']; voucher=body['voucher']
# Prepare model before discovery to minimize time between the sole provider fetch and binding.
template=api('POST','/api/v1/device/template',tenant,{'name':name,'description':'D003 synthetic test model'})
if isinstance(template,dict) and template.get('id'): tid=template['id']
else:
    hits=[r for r in api('GET','/api/v1/device/template',tenant,query={'name':name,'page':1,'page_size':10})['list'] if r['name']==name]
    assert len(hits)==1;tid=hits[0]['id']
for field in model_fields():api('POST','/api/v1/device/model/telemetry',tenant,{**field,'device_template_id':tid})
cfg=api('POST','/api/v1/device_config',tenant,{'name':name+'-config','device_type':'1','protocol_type':'MQTT','device_conn_type':'B','device_template_id':tid})
assert cfg.get('id');print('PASS D003 native model config create',flush=True)
# Real wall time only, avoid testing just as a valid forecast interval expires.
remaining=3600-time.time()%3600
if remaining<240:time.sleep(remaining+5)
started=int(time.time())
found=api('GET','/api/v1/service/access/device/list',tenant,query={'voucher':voucher,'page':1,'page_size':10})
rows=found.get('list',[]);expected=number_for()
assert len(rows)==1 and rows[0]['device_number']==expected and rows[0].get('is_bind',False) is False
protocol_raw=rows[0]['protocol_config']; protocol=json.loads(protocol_raw)
assert protocol=={'remote_id':SOURCE,'device_number':expected};print('PASS D003 external identity discovery',flush=True)
result=api('POST','/api/v1/device/service/access/batch',tenant,{'service_access_id':access['id'],'device_list':[{'device_name':name,'device_number':expected,'device_config_id':cfg['id'],'protocol_config':protocol_raw}]})
if isinstance(result,list) and len(result)==1:d=result[0]
else:
    hits=[r for r in api('GET','/api/v1/device/list',tenant,query={'name':name,'page':1,'page_size':10})['list'] if r['name']==name]
    assert len(hits)==1;d=hits[0]
assert d.get('id') and d['device_number'].startswith('svc-') and d['device_number']!=expected
save_private('d003-bound.json',{'started':started,'voucher':voucher,'device_number':expected,'device_id':d['id']})
print('PASS D003 actual binding',flush=True)
# Official command only once after the sole binding; do not replay telemetry or alter reconcile.
subprocess.run(['python3','tools/scope_sync.py','once','--stack-dir',os.getcwd()],check=True,stdout=subprocess.DEVNULL,stderr=subprocess.DEVNULL)
print('PASS D003 official single scope refresh',flush=True)
