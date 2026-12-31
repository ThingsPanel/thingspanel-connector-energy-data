"""Approved historical next-runtime vouchers, no upstream request."""
import hashlib,json,re
from pathlib import Path
from datetime import datetime
from urllib.parse import urlsplit
ROOT=Path(__file__).resolve().parents[3]
HOST='data.fingrid.fi'
IP='172.31.219.240'
PATH='/api/datasets/265/data/latest'
DUMMY='synthetic-fi265-lab-only-dummy'
# Supply exact candidate voucher config document after root review, never use real credentials.
def config():
    import os
    raw=Path(os.environ['TP819_D024_CONFIG']).read_bytes()
    assert hashlib.sha256(raw).hexdigest()==os.environ['TP819_D024_CONFIG_SHA']
    obj=json.loads(raw); c=obj.get('energy_config',obj);u=urlsplit(c['endpoint'])
    assert (u.scheme,u.netloc,u.path,u.query,u.fragment)==('https',HOST,PATH,'','')
    assert c['auth']=={'type':'header','header_name':'x-api-key'} and c['lock_auth'] is True
    assert c['provider_id']=='fingrid-co2' and c['record_mode']=='object' and c['series_type']=='actual'
    assert c['interval_seconds']==180
    return c
def voucher():
    v=json.dumps({'energy_config':json.dumps(config(),separators=(',',':')),'auth_type':'header','auth_token':DUMMY},separators=(',',':'))
    assert 0<len(v.encode())<=999
    return v
def number():
    c=config()
    return 'energy-'+hashlib.sha256(('fingrid-co2\0'+c['source_id']+'\0'+HOST+'\0'+PATH).encode()).hexdigest()[:24]
def fields():
    typed={'String':('provider_id','source_id','metric','series_type','unit','source_timezone','market_timezone','series_json','fetched_at','observed_at','region','attribution','data_license','data_source_url','data_changes','latest_completed_from','latest_completed_to'),
           'Boolean':('has_current','has_next'),'Number':('interval_count','gap_count','latest_completed_value')}
    for typ,keys in typed.items():
        for k in keys:yield {'data_identifier':k,'data_name':k,'unit':'gCO2/kWh' if k=='latest_completed_value' else '', 'data_type':typ,'read_write_flag':'R','description':'D024 isolated synthetic estimate'}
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


def classify_current(rows, device_id, end, value, now, c):
    """Fixed categories; do not output API contents or credential material."""
    if not isinstance(rows,list): return "response-shape",None
    if DUMMY in json.dumps(rows): return "credential-in-telemetry",None
    rows={r['key']:r for r in rows if isinstance(r,dict) and r.get('device_id')==device_id and r.get('ts') is not None and isinstance(r.get('key'),str)}
    if not rows:return "no-current-telemetry",None
    val={k:r.get('value') for k,r in rows.items()}
    expected=("latest_completed_value","has_current","has_next","provider_id","source_id","metric","series_type","region","attribution","data_license","data_source_url","market_timezone","unit","source_timezone","latest_completed_from","latest_completed_to","observed_at","fetched_at")
    for k in expected:
        if k not in val:return "missing-"+k,None
    if not isinstance(val['latest_completed_value'],(int,float)) or isinstance(val['latest_completed_value'],bool):return "estimate-type",None
    if val['latest_completed_value']!=value:return "estimate-value",None
    if type(val['has_current']) is not bool or type(val['has_next']) is not bool:return "availability-type",None
    if val['has_current'] or val['has_next'] or val.get('current_value') is not None or val.get('next_value') is not None:return "availability-value",None
    for k in ("provider_id","source_id","metric","series_type","region","attribution","data_license","data_source_url","market_timezone"):
        if val[k]!=c[k]:return "mismatch-"+k,None
    if val['unit']!='gCO2/kWh':return "mismatch-unit",None
    if val['source_timezone']!='UTC':return "mismatch-source_timezone",None
    dates={"latest_completed_from":end-180,"latest_completed_to":end,"observed_at":end}
    for k,want in dates.items():
        try: actual=parse_ts(val[k])
        except (ValueError,TypeError,AttributeError,OverflowError):return "timestamp-format-"+k,None
        if actual!=want:return "timestamp-mismatch-"+k,None
    try: fetched=parse_ts(val['fetched_at']);ts=parse_ts(rows['latest_completed_value']['ts'])
    except (ValueError,TypeError,AttributeError,OverflowError):return "fetch-storage-timestamp-format",None
    if not end<=fetched<=now+1:return "fetched_at-range",None
    if not (abs(ts-end)<2 or fetched-2<=ts<=now+2):return "storage-timestamp-range",None
    return "pass",(ts,rows)
