import datetime,os,unittest
from pathlib import Path
os.environ.setdefault('TP819_LAB_DIR',str(Path(__file__).resolve().parent))
from tempo_stock import classify_current
from tempo_scope_evidence import scope_membership
from tempo_fixture import expected_at,TEMPO_KINDS

class CurrentDiagnostic(unittest.TestCase):
 def rows(self,kind,stamp):
    time=datetime.datetime.fromisoformat(stamp)
    expected,a,b=expected_at(kind,time)
    stamp=lambda d:d.isoformat().replace('+00:00','Z')
    vals={'provider_id':'calendrier-tempo','source_id':'ci-'+kind,'metric':'price','series_type':'scheduled','unit':'EUR/kWh','source_timezone':'Europe/Paris','market_timezone':'Europe/Paris','region':'FR','data_source_url':'https://www.calendrier-tempo.fr/api-tempo','has_current':True,'attribution':'calendrier-tempo.fr; operator-confirmed TTC rates','data_license':'CC BY 4.0 color calendar','data_changes':'no interpolation or billing claim','observed_at':stamp(time),'fetched_at':stamp(time),'current_value':expected,'current_valid_from':stamp(a),'current_valid_to':stamp(b),'interval_count':1,'series_json':[{'start':stamp(a),'end':stamp(b),'value':expected}]}
    return time.timestamp()+1,[{'device_id':'fixture-'+kind,'key':k,'value':v,'ts':stamp(time)} for k,v in vals.items()]
 def test_exact_pair_time(self):
    for kind in TEMPO_KINDS:
     for ts in ('2026-12-29T01:16:17+00:00','2026-10-25T00:30:00+00:00','2026-03-29T00:30:00+00:00'):
      now,rows=self.rows(kind,ts)
      self.assertEqual(classify_current(kind,'fixture-'+kind,rows,now)[0],'valid')
 def test_fixed_categories(self):
    now,rows=self.rows('tempo-b','2026-12-29T01:16:17+00:00')
    def mutate(key,val):
      return [dict(r,value=val) if r['key']==key else dict(r) for r in rows]
    for expected,r in [('wrong-response-shape',{}),('no-current-telemetry',[]),('provenance-mismatch',mutate('source_id','ci-tempo-a')),('current-unavailable',mutate('has_current',False)),('attribution-mismatch',mutate('data_license','wrong')),('owner-rate-mismatch',mutate('current_value',.11)),('current-interval-mismatch',mutate('current_valid_to','2026-12-29T06:00:00Z')),('series-mismatch',mutate('series_json',[])),('invalid-current-field',mutate('current_valid_to','invalid'))]:
      self.assertEqual(classify_current('tempo-b','fixture-tempo-b',r,now),(expected,None))
    self.assertEqual(classify_current('tempo-b','fixture-tempo-b',rows,now+3600),('observation-time-mismatch',None))

 def test_exact_scope_membership_no_secrets(self):
    p={k:{'device_id':'fixture-'+k} for k in TEMPO_KINDS}
    records=[{'principal':{'device_id':'community-backend'},'allowed_device_ids':['fixture-tempo-a','fixture-tempo-b'],'password':'synthetic-not-output'},{'principal':{'device_id':'community-protocols'},'allowed_device_ids':['fixture-tempo-a']}]
    self.assertEqual(scope_membership(p,records),{('tempo-a','platform'):True,('tempo-b','platform'):True,('tempo-a','protocol'):True,('tempo-b','protocol'):False})
    with self.assertRaises(ValueError):scope_membership(p,records+records)
