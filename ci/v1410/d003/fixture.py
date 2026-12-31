"""Single exact D003 fixture voucher; never alter polling or source guards."""
import hashlib,json
from pathlib import Path
from datetime import datetime
ROOT=Path(__file__).resolve().parents[3]
HOST='api.awattar.at'
IP='172.31.219.240'
SOURCE='awattar-at'
def voucher_for():
    v=(ROOT/'provider-configs/v1/api-examples/D003-AT.voucher.json').read_bytes().strip()
    assert hashlib.sha256(v).hexdigest()=='e124ab29482c1e03feb0e105de7755314ba009f09b4a2b8156a87abec0edf6b5' and len(v)<=999
    return v.decode()
def config():
    v=json.loads(voucher_for())
    assert v['auth_type']=='none'
    c=json.loads(v['energy_config'])
    assert (c['source_id'],c['interval_seconds'],c['min_request_gap_seconds'],c['rate_group'])==(SOURCE,3600,1800,'awattar')
    return c
def number_for():
    return 'energy-'+hashlib.sha256(('awattar\0'+SOURCE+'\0'+HOST+'\0/v1/marketdata').encode()).hexdigest()[:24]
def access_request(plugin_id):
    key='tp819-d003-single-access'
    return {'name':'TP819-D003-single','service_plugin_id':plugin_id,'voucher':voucher_for(),'operation_key':key},{'Idempotency-Key':key}
def parse_ts(x):
    if isinstance(x,bool): raise ValueError('boolean timestamp')
    if isinstance(x,(float,int)): return float(x)/1000 if abs(x)>1e11 else float(x)
    try:return parse_ts(float(x))
    except ValueError:
        d=datetime.fromisoformat(x.replace('Z','+00:00'))
        if d.tzinfo is None: raise ValueError('timezone missing')
        return d.timestamp()
def model_fields():
    fields={'String':('provider_id','source_id','metric','series_type','unit','source_timezone','market_timezone','series_json','fetched_at','observed_at','region','attribution','data_license','data_source_url','data_changes','current_valid_from','current_valid_to','next_valid_from','next_valid_to'),
            'Number':('interval_count','gap_count','current_value','next_value'),'Boolean':('has_current','has_next')}
    for kind,keys in fields.items():
        for k in keys: yield {'data_identifier':k,'data_name':k,'unit':'EUR/kWh' if k.endswith('_value') else '', 'data_type':kind,'read_write_flag':'R','description':'D003 AT synthetic scheduled price'}
