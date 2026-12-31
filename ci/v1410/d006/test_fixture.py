import json,unittest
from fixture import *
class TestFixture(unittest.TestCase):
    def test_only_test_identity_changes(self):
        original=json.loads((ROOT/'provider-configs/review/D006-brightsky-berlin.candidate.json').read_text())['energy_config']
        body,headers=access_request('synthetic-service')
        cfg=json.loads(json.loads(body['voucher'])['energy_config'])
        self.assertEqual({k for k in cfg.keys()|original.keys() if cfg.get(k)!=original.get(k)},{'source_id'})
        self.assertEqual(cfg['interval_seconds'],3600)
        self.assertEqual(cfg['rate_group'],'brightsky-dwd')
        self.assertEqual(cfg['min_request_gap_seconds'],60)
        self.assertEqual(cfg['query_window'],{'mode':'local_date','start_offset_days':0,'end_offset_days':2})
        self.assertEqual(body['operation_key'],headers['Idempotency-Key'])
        self.assertLessEqual(len(body['voucher'].encode()),999)
        self.assertEqual(number_for(),'energy-868bcc95f9e78b9de68ae99c')
if __name__=='__main__':unittest.main()
