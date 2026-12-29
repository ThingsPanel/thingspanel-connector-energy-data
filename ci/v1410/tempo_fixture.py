"""D008 exact synthetic operator contracts; never provider tariff or credentials."""
import hashlib,json,datetime
from zoneinfo import ZoneInfo

PARIS=ZoneInfo('Europe/Paris')
HOST='www.calendrier-tempo.fr'
TEMPO_KINDS=('tempo-a','tempo-b')
RATES={
 'tempo-a':{'BLEU':{'hp':.21,'hc':.11},'BLANC':{'hp':.42,'hc':.22},'ROUGE':{'hp':.88,'hc':.33}},
 'tempo-b':{'BLEU':{'hp':.31,'hc':.12},'BLANC':{'hp':.52,'hc':.23},'ROUGE':{'hp':.98,'hc':.34}},
}
def voucher_for(kind,now):
    assert kind in TEMPO_KINDS
    c={'source_id':'ci-'+kind,'tempo_contract':{'unit':'EUR/kWh TTC',
        'valid_from':(now-datetime.timedelta(days=3)).isoformat(),'valid_until':(now+datetime.timedelta(days=3)).isoformat(),
        'prices':RATES[kind]}}
    v=json.dumps({'energy_config':json.dumps(c,separators=(',',':')),'auth_type':'none','auth_username':'','auth_password':'','auth_token':'','auth_header_name':''},separators=(',',':'))
    assert len(v.encode())<=999
    return v
def number_for(kind):
    return 'energy-'+hashlib.sha256(('calendrier-tempo\0ci-'+kind+'\0'+HOST+'\0/api/today').encode()).hexdigest()[:24]
def expected_at(kind,instant):
    local=instant.astimezone(PARIS);d=local.date()
    def at(day,h):
        return datetime.datetime.combine(day,datetime.time(h),PARIS).astimezone(datetime.timezone.utc)
    if local.hour<6:
        return RATES[kind]['BLEU']['hc'],at(d-datetime.timedelta(days=1),22),at(d,6)
    if local.hour<22:
        return RATES[kind]['BLANC']['hp'],at(d,6),at(d,22)
    return RATES[kind]['BLANC']['hc'],at(d,22),at(d+datetime.timedelta(days=1),6)
def model_fields():
    strings=('provider_id','source_id','metric','series_type','unit','source_timezone','market_timezone','series_json','fetched_at','observed_at','current_valid_from','current_valid_to','next_valid_from','next_valid_to','attribution','data_license','data_source_url','data_changes','region')
    for typ,keys in (('String',strings),('Boolean',('has_current','has_next')),('Number',('interval_count','gap_count','current_value','next_value'))):
        for k in keys:
            yield {'data_identifier':k,'data_name':k,'data_type':typ,'unit':'EUR/kWh' if k.endswith('_value') else '', 'read_write_flag':'R','description':'Synthetic D008 fixture'}
