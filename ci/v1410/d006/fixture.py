"""Single exact D006 fixture voucher; never alter polling or source guards."""
import hashlib,json
from pathlib import Path
from datetime import datetime
ROOT=Path(__file__).resolve().parents[3]
HOST='api.brightsky.dev'
IP='172.31.219.240'
SOURCE='ci-d006-berlin'
def config():
    c=json.loads((ROOT/'provider-configs/review/D006-brightsky-berlin.candidate.json').read_text())['energy_config']
    c['source_id']=SOURCE
    return c
def voucher_for():
    v=json.dumps({'energy_config':json.dumps(config(),separators=(',',':'))},separators=(',',':'))
    assert len(v.encode())<=999
    return v
def number_for():
    return 'energy-'+hashlib.sha256(('dwd-brightsky\0'+SOURCE+'\0'+HOST+'\0/weather').encode()).hexdigest()[:24]
def access_request(plugin_id):
    key='tp819-d006-single-access'
    return {'name':'TP819-D006-single','service_plugin_id':plugin_id,'voucher':voucher_for(),'operation_key':key},{'Idempotency-Key':key}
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
        for k in keys: yield {'data_identifier':k,'data_name':k,'unit':'C' if k.endswith('_value') else '', 'data_type':kind,'read_write_flag':'R','description':'D006 isolated synthetic forecast'}
