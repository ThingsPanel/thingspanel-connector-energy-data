"""Fixed local synthetic dataset; no real provider URLs or credentials."""
import hashlib
import json
import os
from pathlib import Path
import time
from datetime import datetime

ROOT=Path(__file__).resolve().parents[2]
IP='172.31.219.240'
KINDS=('tariff','carbon','solar','actual','smartcontrol')
EXPECTED={
 'tariff': {'baseline':[0,-.05,.12],'recovery':[-.125,.08,.12],'unit':'EUR/kWh','series_type':'scheduled','metric':'price'},
 'carbon': {'baseline':[200,150,210],'recovery':[210,160,220],'unit':'gCO2e/kWh','series_type':'forecast','metric':'carbon_intensity'},
 'solar': {'baseline':[500,1500,2100],'recovery':[750,1600,2200],'unit':'W','series_type':'forecast','metric':'power'},
 'smartcontrol': {'baseline':[0,-.05,.12],'recovery':[-.125,.08,.12],'unit':'EUR/kWh','series_type':'scheduled','metric':'price','duration':900},
 'actual': {'baseline':[180,200],'recovery':[181,201],'unit':'gCO2/kWh','series_type':'actual','metric':'carbon_intensity'},
}
def voucher_for(kind):
    if kind=='smartcontrol':
        c={'source_id':'ci-'+kind,'provider_id':'fixture-only','endpoint':f'https://{IP}:18443/api/{kind}','auth':{'type':'none'},'lock_auth':True,'interval_seconds':60,'timeout_seconds':5,'timezone':'Europe/Berlin','market_timezone':'Europe/Berlin','timestamp_mode':'rfc3339','metric':'price','series_type':'scheduled','input_unit':'EURc/kWh','records_path':'/data','start_path':'/date','value_path':'/value','duration_seconds':900,'root_guards':[{'path':'/tariff','equals':'EPEXSPOTAT'},{'path':'/unit','equals':'ct/kWh'},{'path':'/interval','equals':15}]};return json.dumps({'energy_config':c},separators=(',',':'))
    cfg=json.loads((ROOT/'examples'/((kind if kind!='actual' else 'carbon')+'.json')).read_text())
    c=cfg['energy_config']
    c.update(source_id='ci-'+kind,provider_id='fixture-only',endpoint=f'https://{IP}:18443/api/{kind}',interval_seconds=60,timeout_seconds=5,market_timezone='Europe/Berlin')
    if kind=='actual':
        c.update(series_type='actual',input_unit='gCO2/kWh',unit_value='gCO2/kWh')
    return json.dumps(cfg,separators=(',',':'))

def number_for(kind):
    s='fixture-only\0ci-'+kind+f'\0{IP}:18443\0/api/{kind}'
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
             'market_timezone','series_json','fetched_at','observed_at')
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
