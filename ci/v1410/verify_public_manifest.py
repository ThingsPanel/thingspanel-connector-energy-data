"""Anonymous GHCR index and both child digest verification, no credential output."""
import hashlib, json, urllib.parse, urllib.request

repo = 'thingspanel/thingspanel-connector-energy-data'
index_pin = 'sha256:4a5467b99abac8c6109ad3da276e8bdfa28c7c8afe87981f955c58d0f574dd01'
expected = {
    'amd64': ('sha256:33ab99c1d3f68b8e2b58243e41af28a9267e3ac64f5899ef6e5da361f0f9f710','sha256:64fab3c7e45f28669f549ea968347483160cda212a8dd0f220b9871e3cf701c8'),
    'arm64': ('sha256:70e27b1d446f2025bc3c257499c32185c458335287d5aa78e0d76601eee87ef3','sha256:afc560759e5c147c4489228fe5e9dd43a5cc05d93c94b39c823b86d028ba296c'),
}
class NoRedirect(urllib.request.HTTPRedirectHandler):
    def redirect_request(self,*args,**kwargs):
        raise ValueError('unexpected registry redirect')
opener=urllib.request.build_opener(NoRedirect)
query=urllib.parse.urlencode({'service':'ghcr.io','scope':'repository:'+repo+':pull'})
with opener.open('https://ghcr.io/token?'+query,timeout=30) as response:
    token=json.load(response)['token']
def manifest(digest):
    request=urllib.request.Request(f'https://ghcr.io/v2/{repo}/manifests/{digest}',headers={
        'Authorization':'Bearer '+token,
        'Accept': 'application/vnd.oci.image.index.v1+json, application/vnd.oci.image.manifest.v1+json, application/vnd.docker.distribution.manifest.list.v2+json, application/vnd.docker.distribution.manifest.v2+json',
    })
    with opener.open(request,timeout=30) as response: content=response.read()
    assert 'sha256:'+hashlib.sha256(content).hexdigest()==digest
    return json.loads(content)
index=manifest(index_pin)
for arch,(child,config) in expected.items():
    match=[m for m in index['manifests'] if m.get('platform',{}).get('architecture')==arch and m.get('platform',{}).get('os')=='linux']
    assert len(match)==1 and match[0]['digest']==child
    assert manifest(child)['config']['digest']==config
    print('PASS public linux/'+arch+' child manifest and config pin')
