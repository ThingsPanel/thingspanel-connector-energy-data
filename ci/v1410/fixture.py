"""Fixed local synthetic dataset; no real provider URLs or credentials."""
import hashlib
import json
import os
from pathlib import Path
import time
from urllib.parse import urlsplit
from datetime import datetime

ROOT=Path(__file__).resolve().parents[2]
IP='172.31.219.240'
RECOVERY_KINDS=('tariff','carbon','solar','actual','solar-map','neso','octopus')
INITIAL_BASE=('brightsky','neso-region','neso-postcode')
CANONICAL_SELECTORS={'energinet-dk1':'D012/DK1','energinet-dk2':'D012/DK2','energycharts-de-lu':'D014/DE-LU'}
CANONICAL_KINDS=tuple(CANONICAL_SELECTORS)
INITIAL_KINDS=INITIAL_BASE+CANONICAL_KINDS
KINDS=RECOVERY_KINDS+INITIAL_KINDS
# Start DK1 first to occupy the shared 300s group while seven legacy models bind.
# The second DK profile waits only through the real limiter, no faster settings.
BIND_KINDS=('energinet-dk1',)+RECOVERY_KINDS+('energinet-dk2','energycharts-de-lu')+INITIAL_BASE
CONFIGS={'brightsky':'D006-brightsky-berlin.candidate.json','neso-region':'D033-region13.pr17.json','neso-postcode':'D033-postcode-RG41.pr17.json'}
EXPECTED={
 'tariff': {'baseline':[0,-.05,.12],'recovery':[-.125,.08,.12],'unit':'EUR/kWh','series_type':'scheduled','metric':'price'},
 'carbon': {'baseline':[200,150,210],'recovery':[210,160,220],'unit':'gCO2e/kWh','series_type':'forecast','metric':'carbon_intensity'},
 'solar': {'baseline':[500,1500,2100],'recovery':[750,1600,2200],'unit':'W','series_type':'forecast','metric':'power'},
 'solar-map': {'baseline':[0,900,1800],'recovery':[500,1600,2200],'unit':'W','series_type':'forecast','metric':'power','duration':3600},
 'neso': {'baseline':[0,80,100],'recovery':[50,70,120],'unit':'gCO2/kWh','series_type':'forecast','metric':'carbon_intensity','duration':1800},
 'octopus': {'baseline':[0,-.05,.12],'recovery':[-.125,.08,.12],'unit':'GBP/kWh','series_type':'scheduled','metric':'price','duration':1800},
 'actual': {'baseline':[180,200],'recovery':[181,201],'unit':'gCO2/kWh','series_type':'actual','metric':'carbon_intensity'},
}
EXPECTED.update({
 'brightsky':{'baseline':[0,-2.5,4],'unit':'C','series_type':'forecast','metric':'temperature','duration':3600,'offsets':[0,1,3],'gaps':1},
 'neso-region':{'baseline':[0,80,100],'unit':'gCO2/kWh','series_type':'forecast','metric':'carbon_intensity','duration':1800,'offsets':[0,1,2],'gaps':0},
 'neso-postcode':{'baseline':[10,90,110],'unit':'gCO2/kWh','series_type':'forecast','metric':'carbon_intensity','duration':1800,'offsets':[0,1,2],'gaps':0},
 'energinet-dk1':{'baseline':[0,120,121,122,123,124,125,126],'unit':'gCO2/kWh','series_type':'forecast','metric':'carbon_intensity','duration':300,'offsets':list(range(8)),'gaps':0,'max_age':900},
 'energinet-dk2':{'baseline':[10,220,221,222,223,224,225,226],'unit':'gCO2/kWh','series_type':'forecast','metric':'carbon_intensity','duration':300,'offsets':list(range(8)),'gaps':0,'max_age':900},
 'energycharts-de-lu':{'baseline':[0,-.05,.12],'unit':'EUR/kWh','series_type':'scheduled','metric':'price','duration':900,'offsets':[0,1,2],'gaps':0},
})
def config_for(kind):
    if kind in CANONICAL_KINDS:
        path={'energinet-dk1':'D012-energinet-co2/dk1.json','energinet-dk2':'D012-energinet-co2/dk2.json','energycharts-de-lu':'D014-energy-charts/de-lu.json'}[kind]
        return json.loads((ROOT/'provider-configs'/'v1'/path).read_text())['energy_config']
    return json.loads((ROOT/'provider-configs'/'review'/CONFIGS[kind]).read_text())['energy_config']
def source_for(kind):
    return config_for(kind)['source_id'] if kind in INITIAL_KINDS else 'ci-'+kind
def voucher_for(kind):
    if kind in CANONICAL_KINDS:
        # Same compact JSON text form real users fill, not oversized expanded voucher.
        voucher=json.dumps({'energy_config':json.dumps({'profile':CANONICAL_SELECTORS[kind]},separators=(',',':'))},separators=(',',':'))
        assert len(voucher)<=999
        return voucher
    if kind in INITIAL_KINDS:
        # Exact supported operator config, including genuine host names and rates.
        # Docker-only DNS aliases and private CA isolate the synthetic fixture.
        voucher=json.dumps({'energy_config':config_for(kind)},separators=(',',':'))
        assert len(voucher)<=999
        return voucher
    if kind in ('solar-map','neso','octopus'):
        c={'source_id':'ci-'+kind,'provider_id':'fixture-only','endpoint':f'https://{IP}:18443'+path_for(kind),'auth':{'type':'none'},'interval_seconds':60,'timeout_seconds':5,'timezone':'Europe/Berlin','market_timezone':'Europe/Berlin'}
        if kind=='solar-map':c.update(metric='power',series_type='forecast',input_unit='W',timestamp_mode='rfc3339',record_mode='timestamp_map',records_path='/result/watts',start_path='/start',value_path='/value',duration_seconds=3600,root_guards=[{'path':'/message/code','equals':0}])
        elif kind=='neso':c.update(metric='carbon_intensity',series_type='forecast',input_unit='gCO2/kWh',timestamp_mode='iso_minute',rolling_from_utc=True,records_path='/data/data',start_path='/from',end_path='/to',value_path='/intensity/forecast',root_guards=[{'path':'/data/regionid','equals':13}])
        else:c.update(metric='price',series_type='scheduled',input_unit='GBp/kWh',timestamp_mode='rfc3339',records_path='/results',start_path='/valid_from',end_path='/valid_to',value_path='/value_inc_vat',root_guards=[{'path':'/next','equals':None}],record_guards=[{'path':'/payment_method','equals':None}],query_window={'mode':'rfc3339','start_offset_days':0,'end_offset_days':2,'start_param':'period_from','end_param':'period_to'})
        cfg={'energy_config':c};voucher=json.dumps(cfg,separators=(',',':'));assert len(voucher)<=999;return voucher
    cfg=json.loads((ROOT/'examples'/((kind if kind!='actual' else 'carbon')+'.json')).read_text())
    c=cfg['energy_config']
    c.update(source_id='ci-'+kind,provider_id='fixture-only',endpoint=f'https://{IP}:18443/api/{kind}',interval_seconds=60,timeout_seconds=5,market_timezone='Europe/Berlin')
    if kind=='actual':
        c.update(series_type='actual',input_unit='gCO2/kWh',unit_value='gCO2/kWh')
    return json.dumps(cfg,separators=(',',':'))

def path_for(kind):
    return '/api/neso/__from_utc__/fw48h/regionid/13' if kind=='neso' else '/api/'+kind

def number_for(kind):
    if kind in INITIAL_KINDS:
        cfg=config_for(kind)
        u=urlsplit(cfg['endpoint'])
        s='\0'.join((cfg['provider_id'],cfg['source_id'],u.netloc,u.path))
        return 'energy-'+hashlib.sha256(s.encode()).hexdigest()[:24]
    s='fixture-only\0ci-'+kind+f'\0{IP}:18443\0'+path_for(kind)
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
    provenance=('region','attribution','data_license','data_source_url','data_changes') if kind in INITIAL_KINDS else ()
    for typ,keys in (('String',TEXT_FIELDS+intervals+provenance),('Boolean',BOOL_FIELDS),('Number',num)):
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
