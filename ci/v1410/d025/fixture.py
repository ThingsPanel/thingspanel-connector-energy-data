"""Approved historical next-runtime vouchers, no upstream request."""
import hashlib,json,re
from pathlib import Path
from datetime import datetime
from urllib.parse import urlsplit
ROOT=Path(__file__).resolve().parents[3]
HOST='api.forecast.solar'
IP='172.31.219.240'
PROFILES={'public':('D025-forecast-solar-public-utc.candidate','solar-c9de5e3141d5dbc0617e','site','/estimate/51.5/-0.1/30/0/2',(700,0,900))}
def config(kind):
    filename,source,region,path,_=PROFILES[kind]
    raw=(ROOT/'provider-configs/review'/f'{filename}.json').read_bytes()
    assert hashlib.sha256(raw).hexdigest()=='bac0ec913d441a938c2a95b678014740a6e94108e78ae96df39cb5e254a43b13'
    c=json.loads(raw)['energy_config'];u=urlsplit(c['endpoint'])
    assert u.scheme=='https' and u.netloc==HOST and u.path==path and u.query=='time=utc' and not u.fragment
    assert c['source_id']==source and c['region']==region and c['provider_id']=='forecast-solar' and c['auth']=={'type':'none'}
    assert c['record_mode']=='timestamp_map' and c['duration_seconds']==3600 and c['interval_seconds']==3600 and c['rate_group']=='forecast-solar-public' and c['min_request_gap_seconds']==310
    return c
def voucher(kind):
    v=json.dumps({'energy_config':json.dumps(config(kind),separators=(',',':')),'auth_type':'none'},separators=(',',':'))
    assert 0<len(v.encode())<=999
    return v
def number(kind):
    _,source,_,path,_=PROFILES[kind]
    return 'energy-'+hashlib.sha256(('forecast-solar\0'+source+'\0'+HOST+'\0'+path).encode()).hexdigest()[:24]
def fields():
    typed={'String':('provider_id','source_id','metric','series_type','unit','source_timezone','market_timezone','series_json','fetched_at','observed_at','region','attribution','data_license','data_source_url','data_changes','current_valid_from','current_valid_to','next_valid_from','next_valid_to'),
           'Boolean':('has_current','has_next'),'Number':('interval_count','gap_count','current_value','next_value')}
    for typ,keys in typed.items():
        for k in keys:yield {'data_identifier':k,'data_name':k,'unit':'W' if k.endswith('_value') else '', 'data_type':typ,'read_write_flag':'R','description':'D025 isolated synthetic forecast'}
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
