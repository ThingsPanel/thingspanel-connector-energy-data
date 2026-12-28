"""Fixed local synthetic dataset; no real provider URLs or credentials."""
import hashlib
import json
import os
from pathlib import Path
import time
from datetime import datetime

ROOT=Path(__file__).resolve().parents[2]
IP='172.31.219.240'
KINDS=('energinet-dk1','energinet-dk2','energy-charts-de-lu')
PROFILES={
 'energinet-dk1':'D012-energinet-co2/dk1.json',
 'energinet-dk2':'D012-energinet-co2/dk2.json',
 'energy-charts-de-lu':'D014-energy-charts/de-lu.json',
}
EXPECTED={
 'energinet-dk1': {'baseline':[100]*5+[0], 'recovery':[140]*5+[0], 'unit':'gCO2/kWh','duration':300},
 'energinet-dk2': {'baseline':[200]*5+[0], 'recovery':[240]*5+[0], 'unit':'gCO2/kWh','duration':300},
 'energy-charts-de-lu': {'baseline':[-.05]*5+[0], 'recovery':[.12]*5+[0], 'unit':'EUR/kWh','duration':900},
}
def original_config(kind):
    return json.loads((ROOT/'provider-configs/v1'/PROFILES[kind]).read_text())['energy_config']
def voucher_for(kind):
    from urllib.parse import urlsplit
    c=original_config(kind)
    query=urlsplit(c['endpoint']).query
    c.update(source_id='ci-'+kind,endpoint=f'https://{IP}:18443/api/{kind}?'+query,interval_seconds=60,timeout_seconds=5,rate_group='lab-'+kind,min_request_gap_seconds=1)
    return json.dumps({'energy_config':c},separators=(',',':'))
def number_for(kind):
    s=original_config(kind)['provider_id']+'\0ci-'+kind+f'\0{IP}:18443\0/api/{kind}'
    return 'energy-'+hashlib.sha256(s.encode()).hexdigest()[:24]

def phase_write(phase, anchor):
    assert phase in ('baseline','recovery')
    path=Path(os.environ['TP819_LAB_DIR']).parent/'private'/'fixture'/'state.json'
    tmp=path.with_name('state.tmp')
    assert not tmp.exists() and path.is_file()
    tmp.write_text(json.dumps({'anchor':anchor,'phase':phase}))
    tmp.chmod(0o444)
    tmp.replace(path)

TEXT_FIELDS=('provider_id','source_id','metric','series_type','unit','source_timezone',
             'market_timezone','series_json','fetched_at','observed_at','region','attribution','data_license','data_source_url','data_changes')
BOOL_FIELDS=('has_current','has_next')
NUM_FIELDS=('interval_count','gap_count')

def model_fields(kind):
    num=NUM_FIELDS+(('latest_completed_value',) if kind=='actual' else ('current_value','next_value'))
    intervals=('latest_completed_from','latest_completed_to') if kind=='actual' else ('current_valid_from','current_valid_to','next_valid_from','next_valid_to')
    for typ,keys in (('String',TEXT_FIELDS+intervals),('Boolean',BOOL_FIELDS),('Number',num)):
        for k in keys:
            yield {'data_identifier':k,'data_name':k,'unit':EXPECTED[kind]['unit'] if k.endswith('_value') else '',
                   'data_type':typ,'read_write_flag':'R','description':'Synthetic P014 fixture'}

def parse_ts(x):
    if isinstance(x,bool): raise ValueError('invalid timestamp')
    if isinstance(x,(int,float)):return float(x)/1000 if abs(x)>1e11 else float(x)
    try:return parse_ts(float(x))
    except ValueError:
        d=datetime.fromisoformat(x.replace('Z','+00:00'))
        if d.tzinfo is None: raise ValueError('timestamp missing timezone')
        return d.timestamp()
