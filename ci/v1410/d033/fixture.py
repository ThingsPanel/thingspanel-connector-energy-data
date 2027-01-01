"""Approved historical next-runtime vouchers, no upstream request."""
import hashlib,json,re
from pathlib import Path
from datetime import datetime
from urllib.parse import urlsplit
ROOT=Path(__file__).resolve().parents[3]
HOST='api.carbonintensity.org.uk'
IP='172.31.219.240'
PROFILES={
 'national':('D033-national','neso-gb-national','GB','/intensity/__from_utc__/fw48h',(0,11,33)),
 'region13':('D033-region13','neso-region-13','GB-region-13','/regional/intensity/__from_utc__/fw48h/regionid/13',(130,131,133)),
 'RG41':('D033-postcode-RG41','neso-postcode-RG41','GB-postcode-RG41','/regional/intensity/__from_utc__/fw48h/postcode/RG41',(410,411,413)),
}
def config(kind):
    filename,source,region,path,_=PROFILES[kind]
    c=json.loads((ROOT/'provider-configs/review/d033-next'/f'{filename}.json').read_text())['energy_config']
    u=urlsplit(c['endpoint'])
    assert u.scheme=='https' and u.netloc==HOST and u.path==path and not u.query and not u.fragment
    assert c['source_id']==source and c['region']==region and c['provider_id']=='neso' and c['auth']=={'type':'none'}
    return c
def voucher(kind):
    filename,_,_,_,_=PROFILES[kind]
    v=(ROOT/'provider-configs/v1/v1.0.5'/f'{filename}.voucher.json').read_text().strip()
    assert 0<len(v.encode())<=999
    actual=json.loads(v);assert set(actual)=={'energy_config','auth_type'} and actual['auth_type']=='none'
    assert json.loads(actual['energy_config'])==config(kind)
    assert v==json.dumps({'energy_config':json.dumps(config(kind),separators=(',',':')),'auth_type':'none'},separators=(',',':'))
    return v
def number(kind):
    _,source,_,path,_=PROFILES[kind]
    return 'energy-'+hashlib.sha256(('neso\0'+source+'\0'+HOST+'\0'+path).encode()).hexdigest()[:24]
def fields():
    typed={'String':('provider_id','source_id','metric','series_type','unit','source_timezone','market_timezone','series_json','fetched_at','observed_at','region','attribution','data_license','data_source_url','data_changes','current_valid_from','current_valid_to','next_valid_from','next_valid_to'),
           'Boolean':('has_current','has_next'),'Number':('interval_count','gap_count','current_value','next_value')}
    for typ,keys in typed.items():
        for k in keys:yield {'data_identifier':k,'data_name':k,'unit':'gCO2/kWh' if k.endswith('_value') else '', 'data_type':typ,'read_write_flag':'R','description':'D033 isolated synthetic forecast'}
def parse_ts(x):
    if isinstance(x,bool):raise ValueError('boolean timestamp')
    if isinstance(x,(int,float)):return float(x)/1000 if abs(x)>1e11 else float(x)
    try:return parse_ts(float(x))
    except ValueError:
        d=datetime.fromisoformat(x.replace('Z','+00:00'))
        if d.tzinfo is None:raise ValueError('missing timezone')
        return d.timestamp()
def access_page(page,tenant_id,plugin_id,access_id,v):
    assert isinstance(page,dict) and type(page.get('total')) is int and page['total']==1
    rows=page['list'];assert isinstance(rows,list) and len(rows)==1
    row=rows[0]
    assert row.get('id')==access_id and row.get('tenant_id')==tenant_id and row.get('service_plugin_id')==plugin_id and row.get('voucher')==v
def device_page(page,device_id=None):
    assert isinstance(page,dict) and type(page.get('total')) is int and isinstance(page.get('list'),list)
    if device_id is None:assert page['total']==0 and page['list']==[]
    else:assert page['total']==1 and len(page['list'])==1 and page['list'][0].get('id')==device_id
def valid_uuid(x):return isinstance(x,str) and re.fullmatch(r'[0-9a-f]{8}(-[0-9a-f]{4}){3}-[0-9a-f]{12}',x) is not None

LAB_TENANT_EMAIL='tp819-lab-tenant@example.invalid'
def verify_tenant_detail(server_tenant,detail):
    # Exact stock CE v1.4.9 legacy SYS_ADMIN CreateUser uses 8 hex
    # tenant IDs, separately from the full user UUID.
    assert isinstance(server_tenant,str) and re.fullmatch(r'[0-9a-f]{8}',server_tenant)
    assert isinstance(detail,dict) and detail.get('tenant_id')==server_tenant
    assert detail.get('authority')=='TENANT_ADMIN' and detail.get('status')=='N'
    assert detail.get('email')==LAB_TENANT_EMAIL and valid_uuid(detail.get('id'))
    return server_tenant,detail['id']

# Finite aggregates only. Raw logs never reach stdout or evidence.
def count_class(n):
    assert type(n) is int and n>=0
    return 'zero' if n==0 else 'one' if n==1 else 'multiple'
def fixture_marker_classes(logs):
    return {
        'fixture-accepted-count':count_class(len(re.findall(r'D033 fixture baseline-accepted$',logs,re.M))),
        'fixture-rejected-count':count_class(len(re.findall(r'D033 fixture request-rejected$',logs,re.M))),
    }
def runtime_warning_classes(logs):
    return {
        'runtime-publish-warning':'seen-in-tail' if 'MQTT telemetry/status publish failed' in logs else 'not-seen-in-tail',
        'runtime-upstream-warning':'seen-in-tail' if 'upstream poll or mapping unavailable' in logs else 'not-seen-in-tail',
    }
def matching_rows(rows,did,key=None):
    if not isinstance(rows,list) or any(not isinstance(r,dict) for r in rows):
        return 'unavailable'
    matched=any(r.get('device_id')==did and r.get('ts') is not None and (key is None or r.get('key')==key) for r in rows)
    return 'matched-rows' if matched else 'no-matched-rows'
