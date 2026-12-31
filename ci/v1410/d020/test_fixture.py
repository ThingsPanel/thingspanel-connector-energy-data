import json,unittest,sys,pathlib
from fixture import *
sys.path.insert(0,str(pathlib.Path(__file__).resolve().parents[1]))
import verify_combined_package as gate
EXACT=('sha256:01276571aed57346059321d95cacbd3ccf9c6b207e7474cfc1bbed2610a41563','sha256:caf864537bfe3d8cbaa32212e50f7f3226aba605cca88afcff4b4ab90e8ff51d','sha256:3060431789ea2a3d8c7d9d9e96ca94907c036d685102d4652733e154814b236e','d40549b781d1acc0afdd7c5f5fddff7d0edfe7ab3d45532da0722707524df6c2','1.0.3')
class TestFixture(unittest.TestCase):
    def test_exact_public_voucher(self):
        original=(ROOT/'provider-configs/v1/api-examples/D020-DE.voucher.json').read_text().strip()
        body,headers=access_request('synthetic-service')
        self.assertEqual(body['voucher'],original)
        cfg=config()
        self.assertEqual(cfg['source_id'],'epex-predictor-DE')
        self.assertEqual(cfg['interval_seconds'],1800)
        self.assertEqual(cfg['rate_group'],'epex-predictor')
        self.assertEqual(cfg['min_request_gap_seconds'],60)
        self.assertNotIn('query_window',cfg)
        self.assertEqual(cfg['duration_seconds'],900)
        self.assertEqual(cfg['series_type'],'forecast')
        self.assertTrue(cfg['lock_auth'])
        self.assertEqual(cfg['endpoint'],'https://epexpredictor.batzill.com/prices?region=DE&unit=EUR_PER_KWH&timezone=UTC&hours=48')
        self.assertEqual(body['operation_key'],headers['Idempotency-Key'])
        self.assertLessEqual(len(body['voucher'].encode()),999)
        self.assertEqual(number_for(),'energy-'+hashlib.sha256(b'epex-predictor\0epex-predictor-DE\0epexpredictor.batzill.com\0/prices').hexdigest()[:24])
    def test_only_exact_published_digest_set(self):
        env=dict(zip(gate.FIELDS,EXACT));self.assertEqual(gate.inputs(env),env)
        for k in gate.FIELDS:
            with self.subTest(k=k):
                bad=dict(env);bad[k]='sha256:'+'f'*64 if k in gate.FIELDS[:3] else ('f'*64 if k==gate.FIELDS[3] else '1.0.2')
                with self.assertRaises(ValueError):gate.inputs(bad)
        with self.assertRaises(ValueError):gate.source_boundary(gate.SOURCE,gate.TREE,set(gate.PATHS)|{'config.go'})
        gate.source_boundary(gate.SOURCE,gate.TREE,gate.PATHS)
if __name__=='__main__':unittest.main()
