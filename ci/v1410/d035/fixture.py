"""Exact reviewed compact voucher and synthetic tariff source; no upstream request."""
import hashlib,json,re
from pathlib import Path
from datetime import datetime
from urllib.parse import urlsplit
ROOT=Path(__file__).resolve().parents[3]
HOST='api.oegb-kraken.energy'
IP='172.31.219.240'
PATH='/v1/products/AGILE-FLEX-22-11-25/electricity-tariffs/E-1R-AGILE-FLEX-22-11-25-C/standard-unit-rates/'
VALUES=(-.05,0,.33)
def config(kind):
    assert kind=='GB-C'
    c=json.loads((ROOT/'provider-configs/v1/D035-octopus/agile-flex-22-11-25-c.json').read_text())['energy_config']
    u=urlsplit(c['endpoint'])
    assert u.scheme=='https' and u.netloc==HOST and u.path==PATH and u.query=='page_size=200' and not u.fragment
    assert c['source_id']=='octopus-148e8ff1859e69c2' and c['provider_id']=='octopus' and c['region']=='GB-C' and c['auth']=={'type':'none'}
    return c
def voucher(kind):
    assert kind=='GB-C'
    raw=(ROOT/'provider-configs/v1/next-review/D035-GB-C.compact.voucher.json').read_text().strip()
    v=json.loads(raw)
    assert v=={'energy_config':'{"profile":"D035/GB-C"}','auth_type':'none','auth_username':'','auth_password':'','auth_token':'','auth_header_name':''}
    assert len(raw.encode())==142
    return raw
def number(kind):
    c=config(kind)
    return 'energy-'+hashlib.sha256(('octopus\0'+c['source_id']+'\0'+HOST+'\0'+PATH).encode()).hexdigest()[:24]
def fields():
    typed={'String':('provider_id','source_id','metric','series_type','unit','source_timezone','market_timezone','series_json','fetched_at','observed_at','region','attribution','data_license','data_source_url','data_changes','current_valid_from','current_valid_to','next_valid_from','next_valid_to'),
           'Boolean':('has_current','has_next'),'Number':('interval_count','gap_count','current_value','next_value')}
    for typ,keys in typed.items():
        for k in keys:yield {'data_identifier':k,'data_name':k,'unit':'GBP/kWh' if k.endswith('_value') else '', 'data_type':typ,'read_write_flag':'R','description':'D035 isolated synthetic scheduled tariff'}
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
