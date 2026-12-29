import datetime,unittest,json
from tempo_fixture import *
class TempoFixtureTest(unittest.TestCase):
 def test_exact_boundaries(self):
    z=datetime.timezone.utc
    for stamp,rate,duration in [('2026-03-29T00:30:00+00:00',.11,7),('2026-10-25T00:30:00+00:00',.11,9),('2026-12-01T11:00:00+00:00',.42,16)]:
       val,a,b=expected_at('tempo-a',datetime.datetime.fromisoformat(stamp))
       self.assertEqual(val,rate);self.assertEqual((b-a).total_seconds()/3600,duration)
    self.assertNotEqual(number_for('tempo-a'),number_for('tempo-b'))
    for kind in TEMPO_KINDS:
       v=voucher_for(kind,datetime.datetime(2026,12,1,10,tzinfo=z));self.assertLessEqual(len(v.encode()),999)
       self.assertEqual(json.loads(json.loads(v)['energy_config'])['tempo_contract']['prices'],RATES[kind])
if __name__=='__main__':unittest.main()
