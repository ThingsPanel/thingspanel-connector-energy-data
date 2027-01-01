#!/usr/bin/env bash
set -Eeuo pipefail
umask 077
# Do not run on a workstation. This job uses a disposable GitHub-hosted runner.
[[ "${GITHUB_ACTIONS:-}" == true && "${RUNNER_OS:-}" == Linux && "${RUNNER_ARCH:-}" == X64 ]]
[[ "$(id -u)" == 0 ]]
[[ "$TP819_PROJECT" =~ ^tp819-ci-[0-9]+-[0-9]+$ ]]
[[ "$TP819_LAB_DIR" == "$RUNNER_TEMP/$TP819_PROJECT/stack" && "$TP819_EVIDENCE" == "$RUNNER_TEMP/$TP819_PROJECT/evidence" ]]
# Exact manual artifact verification only; no source build or mutable tag fallback.
[[ "${GITHUB_REPOSITORY:-}" == ThingsPanel/thingspanel-connector-energy-data && "${GITHUB_REF:-}" == refs/heads/tp819/p014-v105-packaged-d033-smoke && "${GITHUB_EVENT_NAME:-}" == workflow_dispatch && "${RUNNER_ENVIRONMENT:-}" == github-hosted ]]
case "${TP819_LANE:-}" in
  raw) RAW_ONLY=1; export TP819_RAW_PACKAGE_ONLY=true ;;
  reviewed|national|region13|RG41) RAW_ONLY=0; export TP819_RAW_PACKAGE_ONLY=false ;;
  *) exit 1 ;;
esac
[[ "${TP819_AMD64_CHILD:-}" =~ ^sha256:[0-9a-f]{64}$ ]]
export TP819_CANDIDATE_REF="ghcr.io/thingspanel/thingspanel-connector-energy-data@$TP819_AMD64_CHILD"
export PYTHONPATH="$PWD/ci/v1410"
REPO=$(pwd -P)
CI="$REPO/ci/v1410"
BASE=$(dirname "$TP819_LAB_DIR")
mkdir -m 700 -p "$TP819_LAB_DIR" "$TP819_EVIDENCE" "$BASE/private"
# Only fixed stage statements and validated identifiers reach the uploaded artifact.
E="$TP819_EVIDENCE/acceptance.txt"
: > "$E"
STAGE=initialization
printf "%s\n" "PASS P014 startup isolated package lane" >> "$E"
note(){ printf '%s\n' "$*" | tee -a "$E"; }
step(){ STAGE="$1"; shift; note "START $STAGE"; "$@" > "$BASE/private/$STAGE.log" 2>&1; note "PASS $STAGE"; }
finish(){
  rc=$?; set +e
  if ((rc)); then note "FAIL $STAGE exit=$rc (private logs withheld; no later acceptance gates claimed)"; fi
  if [[ -f "$TP819_LAB_DIR/docker-compose.yml" && -f "$TP819_LAB_DIR/.env" ]]; then
    if [[ "$STAGE" == start-official-stack ]]; then
      (cd "$TP819_LAB_DIR" && python3 - <<'PYDIAG'
import subprocess,re
# Classify only fixed error categories. Do not echo log lines or payloads.
for service in ('broker-owner','notification-core','notification-smtp','notification-gateway','encore-api','backend','mosquitto','thingsvis-studio'):
 p=subprocess.run(['docker','compose','logs','--no-color','--tail','100',service],stdout=subprocess.PIPE,stderr=subprocess.DEVNULL,text=True,timeout=12)
 for category,pattern in [('file-permission-denied',r'permission denied|operation not permitted'),('file-missing',r'no such file or directory'),('db-auth-failure',r'password authentication failed'),('connection-refused',r'connection refused'),('tls-error',r'x509:|tls:')]:
  if re.search(pattern,p.stdout,re.I): print(f'DIAG {service} {category}')
PYDIAG
      ) 2>/dev/null >> "$E" || true
    fi
    (cd "$TP819_LAB_DIR" && docker compose ps --format '{{.Service}} {{.State}} {{.Health}}') 2>/dev/null >> "$E"
  fi
  # Runner is ephemeral; stopping only this uniquely named disposable stack.
  docker rm -f "$TP819_PROJECT-simulator" > /dev/null 2>&1 || true
  docker rm -f "tp-agent-$TP819_PROJECT" > /dev/null 2>&1 || true
  if [[ -f "$TP819_LAB_DIR/docker-compose.yml" && -f "$TP819_LAB_DIR/.env" ]]; then
    (cd "$TP819_LAB_DIR" && docker compose down --volumes --remove-orphans) > /dev/null 2>&1 || true
  fi
  rm -rf -- "$BASE/private" "$TP819_LAB_DIR"
  exit "$rc"
}
trap finish EXIT
note "P014 real platform acceptance: Linux x86_64 GitHub-hosted Docker Engine, no registry/market publication, synthetic fixtures only"
STAGE=combined-exact-package-preflight
python3 "$CI/verify_combined_package.py" >> "$E" 2> "$BASE/private/package-preflight.log"
note "PASS $STAGE"
note "test source $(git rev-parse HEAD)"
note "installer v1.4.10 commit a2c8b50b8caea78b704056494ee2a0445151c03b (frontend 1.4.10; backend/encore/broker 1.4.9)"
# codeload gzip bytes can differ across regions; verify the actual immutable Git
# object and release tag, then archive just the verified tree.
STAGE=release-source
git init -q "$BASE/private/installer-source"
git -C "$BASE/private/installer-source" remote add origin https://github.com/ThingsPanel/thingspanel-installer.git
step fetch-official-release git -C "$BASE/private/installer-source" fetch --depth=1 origin refs/tags/v1.4.10
STAGE=release-commit
actual=$(git -C "$BASE/private/installer-source" rev-parse 'FETCH_HEAD^{commit}')
[[ "$actual" == 'a2c8b50b8caea78b704056494ee2a0445151c03b' ]]
git -C "$BASE/private/installer-source" archive --format=tar "$actual" | tar -xf - -C "$TP819_LAB_DIR"
note "PASS pinned release tag/commit $actual"
cd "$TP819_LAB_DIR"
step prepare-isolated-stack python3 "$CI/prepare_stack.py" "$PWD"
step native-prepare python3 config/native/prepare.py
# Rendered Compose includes credentials, never write it into evidence.
STAGE=compose-isolation
python3 - <<'PY' > "$BASE/private/compose-isolation.log" 2>&1
import json,subprocess
x=json.loads(subprocess.check_output(['docker','compose','config','--format','json']))
assert not x['services']['postgres'].get('ports') and not x['services']['redis'].get('ports')
for service in x['services'].values():
 for p in service.get('ports',[]): assert p.get('host_ip')=='127.0.0.1'
assert x['networks']['thingspanel_network']['ipam']['config'][0]['subnet']=='172.31.219.0/24'
PY
note 'PASS Compose isolation (loopback only; private DB/Redis/network)'
STAGE=native-private-file-ownership
python3 - <<'PYOWN' > "$BASE/private/native-private-file-ownership.log" 2>&1
import pathlib, stat
root=pathlib.Path('config/native')
b=root/'broker'
s=b.stat()
assert s.st_uid==0 and s.st_gid==1883 and stat.S_IMODE(s.st_mode)==0o750
for name in ('owner.pem','plugin-token','services.json','owner-tokens.json'):
 s=(b/name).stat()
 assert (s.st_uid,s.st_gid,stat.S_IMODE(s.st_mode))==(1883,1883,0o440), name
for p in [*root.glob('notification-*.pem'),root/'internal.key']:
 s=p.stat()
 assert s.st_uid==0 and stat.S_IMODE(s.st_mode)==0o600,p.name
PYOWN
note 'PASS native Linux private file ownership (broker 1883:1883; root-only notification identities)'
STAGE=pull-official-images
note "START $STAGE"
python3 "$CI/pull_serial.py" >> "$E" 2> "$BASE/private/pull-serial-stderr.log"
note "PASS $STAGE"
step native-bootstrap python3 config/native/prepare.py --bootstrap
step start-official-stack docker compose up -d --pull never --wait --wait-timeout 360
step verify-official-platform python3 config/native/prepare.py --verify
STAGE=platform-version
python3 - <<'PY' > "$BASE/private/platform-version.log" 2>&1
import json,urllib.request
p='http://127.0.0.1:58140'
op=urllib.request.build_opener(urllib.request.ProxyHandler({}))
with op.open(p+'/api/v1/sys_version',timeout=15) as r: v=json.load(r)
assert v.get('data',v).get('version')=='v1.4.9'
with op.open(p+'/automation-core/v1/health',timeout=15) as r: h=json.load(r)
assert h['status']=='ok' and h['database']=='ok'
PY
note 'PASS actual platform Web/native APIs, scheduler, notification authentication, backend API v1.4.9'
# Validate the exact official AMD64 Agent binary against the signed release catalog, not a patched candidate.
mkdir -m 700 "$BASE/private/trust" "$BASE/private/catalog"
STAGE=official-agent-verification
python3 - <<'PY' > "$BASE/private/trust-material.log" 2>&1
import pathlib,sys
sys.path.insert(0,str(pathlib.Path('config/native').resolve()))
import update
p=pathlib.Path('../private/trust/official.pem').resolve(); p.write_bytes(update.PLUGIN_TRUST_PEM)
PY
OFFICIAL_CATALOG="$PWD/plugins/connectors/catalog-linux-amd64.json"
step official-signed-catalog python3 tools/plugin_catalog.py verify --trust-root "$BASE/private/trust/official.pem" --catalog "$OFFICIAL_CATALOG"
STAGE=official-catalog-pin
python3 - "$OFFICIAL_CATALOG" <<'PY' > "$BASE/private/catalog-pin.log" 2>&1
import json,sys
c=json.load(open(sys.argv[1])); assert c['release_tag']=='plugin-connectors-v1.0.2' and c['target_platform']=='linux/amd64'
assert c['agent_sha256']=='baf9c6f92c012e97fe4797d029ffd16b3484ccbbcb097ff580699ccd08473656'
PY
step official-agent-download curl --proto '=https' --tlsv1.2 -fLsS --retry 3 --max-time 180 'https://github.com/ThingsPanel/thingspanel-installer/releases/download/plugin-connectors-v1.0.2/tp-agent-linux-amd64' -o "$BASE/private/tp-agent-linux-amd64"
STAGE=official-agent-checksum
printf '%s  %s\n' 'baf9c6f92c012e97fe4797d029ffd16b3484ccbbcb097ff580699ccd08473656' "$BASE/private/tp-agent-linux-amd64" | sha256sum -c --status
chmod 700 "$BASE/private/tp-agent-linux-amd64"
note 'PASS official unmodified linux/amd64 Agent SHA256 baf9c6f92c012e97fe4797d029ffd16b3484ccbbcb097ff580699ccd08473656 (release plugin-connectors-v1.0.2; architecture-specific binary, no embedded VCS revision)'
# Build only a local image. No login, push, registry publication, or marketplace calls.
# Ephemeral private fixture CA; production build stays unmodified. Only a
# lab-only image adds the public CA to the normal trust store.
if ((!RAW_ONLY)); then
STAGE=prepare-synthetic-tls
mkdir -m 700 "$BASE/private/cert" "$BASE/private/lab-image"
mkdir -m 755 "$BASE/private/fixture"
step fixture-ca openssl req -x509 -newkey rsa:2048 -nodes -keyout "$BASE/private/cert/ca.key" -out "$BASE/private/lab-image/ca.crt" -days 2 -subj /CN=TP819-P014-CI-Only
step fixture-csr openssl req -newkey rsa:2048 -nodes -keyout "$BASE/private/fixture/server.key" -out "$BASE/private/cert/server.csr" -subj /CN=172.31.219.240
if [[ "$TP819_LANE" == reviewed ]]; then
  printf 'subjectAltName=IP:172.31.219.240,DNS:www.calendrier-tempo.fr,DNS:api.energidataservice.dk,DNS:api.energy-charts.info\nextendedKeyUsage=serverAuth\n' > "$BASE/private/cert/server.ext"
else
  printf 'subjectAltName=DNS:api.carbonintensity.org.uk\nextendedKeyUsage=serverAuth\n' > "$BASE/private/cert/server.ext"
fi
step fixture-cert openssl x509 -req -in "$BASE/private/cert/server.csr" -CA "$BASE/private/lab-image/ca.crt" -CAkey "$BASE/private/cert/ca.key" -CAserial "$BASE/private/cert/ca.srl" -CAcreateserial -out "$BASE/private/fixture/server.crt" -days 2 -extfile "$BASE/private/cert/server.ext"
# Read permissions are limited by the private outer directory and isolated
# read-only fixture mount. No private key enters the build context.
chmod 444 "$BASE/private/fixture/"{server.key,server.crt}
printf '{"anchor":%s,"phase":"baseline"}\n' "$(( $(date +%s)-60 ))" > "$BASE/private/fixture/state.json"
chmod 444 "$BASE/private/fixture/state.json"
printf invalid > "$BASE/private/fixture/reviewed-phase"
chmod 444 "$BASE/private/fixture/reviewed-phase"
fi
# Insist on exact approved child bytes; never compile the runtime in this lane.
PACKAGED=1
step pull-exact-p014-candidate docker pull --platform linux/amd64 "$TP819_CANDIDATE_REF"
STAGE=verify-exact-package
[[ "$(docker image inspect "$TP819_CANDIDATE_REF" --format '{{.Id}}')" == "$TP819_CANDIDATE_CONFIG" ]]
[[ "$(docker image inspect "$TP819_CANDIDATE_REF" --format '{{.Os}}/{{.Architecture}}')" == linux/amd64 ]]
[[ "$(docker image inspect "$TP819_CANDIDATE_REF" --format '{{.Config.User}}')" == 65534:65534 ]]
docker tag "$TP819_CANDIDATE_REF" "$TP819_PROJECT-p014:base"
note "PASS exact immutable P014 packaged candidate $TP819_CANDIDATE_REF config $TP819_CANDIDATE_CONFIG"
STAGE=base-app-proof
BASE_CID=$(docker create "$TP819_PROJECT-p014:base")
[[ "$BASE_CID" =~ ^[0-9a-f]{64}$ ]]
docker cp "$BASE_CID:/app" "$BASE/private/base-app.bin"
docker rm "$BASE_CID" >/dev/null
APP_SHA=$(sha256sum "$BASE/private/base-app.bin" | awk '{print $1}')
[[ "$APP_SHA" =~ ^[0-9a-f]{64}$ ]]
[[ "$APP_SHA" == "$TP819_CANDIDATE_APP_SHA256" ]]
if ((RAW_ONLY)); then
  # No fixture CA, no simulator, no provider requests or access records.
  [[ "$PACKAGED" == 1 ]]
  docker tag "$TP819_PROJECT-p014:base" "$TP819_PROJECT-p014:local"
  [[ "$(docker image inspect "$TP819_PROJECT-p014:local" --format '{{.Id}}')" == "$TP819_CANDIDATE_CONFIG" ]]
  note "PASS original package unchanged (no CA derivative) config $TP819_CANDIDATE_CONFIG app SHA256 $APP_SHA"
else
chmod 644 "$BASE/private/lab-image/ca.crt"
cat > "$BASE/private/lab-image/Dockerfile" <<DOCKERFILE
FROM $TP819_PROJECT-p014:base
USER 0
COPY ca.crt /tmp/lab-ca.crt
RUN cat /tmp/lab-ca.crt >> /etc/ssl/certs/ca-certificates.crt && rm /tmp/lab-ca.crt
USER 65534:65534
DOCKERFILE
step build-local-image docker build --platform linux/amd64 -t "$TP819_PROJECT-p014:local" "$BASE/private/lab-image"
STAGE=verify-test-ca-app-identity
CA_CID=$(docker create "$TP819_PROJECT-p014:local")
[[ "$CA_CID" =~ ^[0-9a-f]{64}$ ]]
docker cp "$CA_CID:/app" "$BASE/private/ca-app.bin"
docker rm "$CA_CID" >/dev/null
cmp "$BASE/private/base-app.bin" "$BASE/private/ca-app.bin"
note "PASS fixture CA derived image retains exact base app SHA256 $APP_SHA; not release image"
fi
STAGE=image-policy
IMAGE=$(docker image inspect "$TP819_PROJECT-p014:local" --format '{{.Id}}')
[[ "$IMAGE" =~ ^sha256:[0-9a-f]{64}$ ]]
python3 - "$IMAGE" <<'PY' > "$BASE/private/image-policy.log" 2>&1
import json,subprocess,sys
x=json.loads(subprocess.check_output(['docker','image','inspect',sys.argv[1]]))[0]; assert x['Os']=='linux' and x['Architecture']=='amd64'
c=x['Config']; assert c['User']=='65534:65534' and not c.get('Labels') and not c.get('Volumes') and not c.get('OnBuild')
PY
note "PASS local image $IMAGE linux/amd64; no labels/volumes/onbuild"
# Signed operator catalog with a unique key for this disposable runner only.
step lab-signing-key openssl genpkey -algorithm EC -pkeyopt ec_paramgen_curve:P-256 -out "$BASE/private/trust/lab-only-key.pem"
step lab-public-root openssl pkey -in "$BASE/private/trust/lab-only-key.pem" -pubout -out "$BASE/private/trust/lab-only-root.pem"
python3 - "$CI/catalog-entry.json" "$BASE/private/catalog-entry.json" "$IMAGE" "$PACKAGED" <<'PY'
import json,sys
p=json.load(open(sys.argv[1])); p['image_id']=sys.argv[3]
assert sys.argv[4]=='1'
import os
p['version']=os.environ['TP819_CANDIDATE_VERSION']
assert p['version']=='1.0.5'
p['env']=['SERVICE_SYNC_INTERVAL=10s' if e.startswith('SERVICE_SYNC_INTERVAL=') else e for e in p['env']]
json.dump(p,open(sys.argv[2],'w'))
PY
step lab-sign-catalog python3 tools/plugin_catalog.py publish --key "$BASE/private/trust/lab-only-key.pem" --out "$BASE/private/catalog" --version "$TP819_PROJECT" --plugin-file "$BASE/private/catalog-entry.json"
step lab-verify-catalog python3 tools/plugin_catalog.py verify --trust-root "$BASE/private/trust/lab-only-root.pem" --catalog "$BASE/private/catalog/plugin-catalog.json"
if ((!RAW_ONLY)); then
# Simulator has no exposed port; P014's egress allowlist is this one /32 fixture.
if [[ "$TP819_LANE" == reviewed ]]; then
step build-simulator bash -c 'cd "$1" && CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -trimpath -o "$2" ./lab/simulator' -- "$REPO" "$BASE/private/simulator"
# Container runs nonroot, so make only binary and synthetic fixture directory readable. Mount the binary itself, not private root.
chmod 755 "$BASE/private/simulator"
step start-simulator docker run -d --name "$TP819_PROJECT-simulator" --network "${TP819_PROJECT}_thingspanel_network" --ip 172.31.219.240 --network-alias www.calendrier-tempo.fr --network-alias api.energidataservice.dk --network-alias api.energy-charts.info --env P014_TEMPO_FIXTURE_ADDR=:443 --user 65534:65534 --read-only --cap-drop ALL --security-opt no-new-privileges --mount "type=bind,source=$BASE/private/simulator,target=/app,readonly" --mount "type=bind,source=$BASE/private/fixture,target=/fixture,readonly" --entrypoint /app alpine@sha256:bc21487101ae47172509130ee1092cc273a831968d64b617776d1f69c81e42ab
else
step build-simulator bash -c 'cd "$1" && CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -trimpath -o "$2" ./lab/d033-simulator' -- "$REPO" "$BASE/private/simulator"
# Container runs nonroot, so make only binary and synthetic fixture directory readable. Mount the binary itself, not private root.
chmod 755 "$BASE/private/simulator"
step start-simulator docker run -d --name "$TP819_PROJECT-simulator" --network "${TP819_PROJECT}_thingspanel_network" --ip 172.31.219.240 --network-alias api.carbonintensity.org.uk --env TP819_D033_KIND="$TP819_LANE" --user 65534:65534 --read-only --cap-drop ALL --security-opt no-new-privileges --mount "type=bind,source=$BASE/private/simulator,target=/app,readonly" --mount "type=bind,source=$BASE/private/fixture,target=/fixture,readonly" --entrypoint /app alpine@sha256:bc21487101ae47172509130ee1092cc273a831968d64b617776d1f69c81e42ab
fi
fi
step start-official-agent python3 tools/agent_host.py up --stack-dir "$PWD" --agent-dir "$PWD/.tp-agent" --agent-bin "$BASE/private/tp-agent-linux-amd64" --catalog "$BASE/private/catalog/plugin-catalog.json" --trust-root "$BASE/private/trust/lab-only-root.pem" --agent-image 'registry.cn-hangzhou.aliyuncs.com/thingspanel/thingspanel-go@sha256:eb1409e8804845420f634a74c314ffc6debd580e52c19d4e6ce8cb8d8e7b0281' --network "${TP819_PROJECT}_thingspanel_network" --defer-scope-watcher
STAGE=actual-install
# Capture only fixed, non-secret install fields even on a failing activation.
set +e
python3 "$CI/install.py" > "$BASE/private/install.log" 2>&1
install_rc=$?
set -e
python3 "$CI/install_evidence.py" "$BASE/private/install.log" >> "$E"
python3 "$CI/activation_evidence.py" >> "$E"
if ((install_rc)); then exit "$install_rc"; fi
note 'PASS official API install state enabled; not merely a health probe'
STAGE=packaged-running-policy
python3 - "$IMAGE" "$APP_SHA" <<'PYPOLICY' >> "$E" 2>"$BASE/private/running-policy-identity.log"
import json,subprocess,os,sys,re,hashlib,tempfile
from pathlib import Path
def cmd(*a):return subprocess.check_output(a,text=True,stderr=subprocess.DEVNULL,timeout=30)
ledger=json.loads(cmd('docker','exec','tp-agent-'+os.environ['TP819_PROJECT'],'cat','/run/agent/state/state.json.activation'))
cid=ledger['instances']['energy-data']['container_id'];assert re.fullmatch('[0-9a-f]{64}',cid)
x=json.loads(cmd('docker','inspect',cid))[0]
assert x['Id']==cid and x['Image']==sys.argv[1] and x['State']['Running'] and x['Config']['User']=='65534:65534' and x['HostConfig']['ReadonlyRootfs'] is True
assert x['HostConfig']['PortBindings'] in (None,{})
assert set(x['NetworkSettings']['Networks'])=={os.environ['TP819_PROJECT']+'_thingspanel_network'}
with tempfile.TemporaryDirectory(dir=Path.cwd().parent/'private') as d:
 p=Path(d)/'app';cmd('docker','cp',cid+':/app',str(p));assert hashlib.sha256(p.read_bytes()).hexdigest()==sys.argv[2]
health=json.loads(cmd('docker','exec',cid,'wget','-qO-','http://127.0.0.1:9001/health'));assert health['status']=='ok' and health['serviceIdentifier']=='energy-data'
print('PASS installed exact tested image and app bytes rootless readonly private network')
PYPOLICY
if ((RAW_ONLY)); then
  STAGE=raw-package-running-identity
  python3 "$CI/activation_evidence.py" --require-raw "$TP819_CANDIDATE_CONFIG" "$TP819_CANDIDATE_APP_SHA256" >> "$E" 2>"$BASE/private/raw-running-identity.log"
  note 'PASS original exact candidate stock install and health; no simulator, no provider binding, no external data access'
  exit 0
fi
if [[ "$TP819_LANE" != reviewed ]]; then
export TP819_D033_KIND="$TP819_LANE"
save_d033_diag(){
  grep -E '^DIAG D033 '"$TP819_D033_KIND"' (current-category=(no-current|response-shape|readback-error|provenance|period-value|time|series|pass)|fixture-(accepted|rejected)-count=(zero|one|multiple|unavailable)|runtime-(publish|upstream)-warning=(seen-in-tail|not-seen-in-tail|unavailable)|mqtt-stage=not-instrumented|stock-(current|history)=(matched-rows|no-matched-rows|unavailable)|stock-online=(online|not-online|unavailable)|stock-scope=(matching-bound|not-matching|unavailable))$' "$1" >> "$E" || true
}
STAGE=actual-d033-bind
note "START $STAGE"
rc=0
TP819_D033_IMAGE="$IMAGE" TP819_D033_APP_SHA="$APP_SHA" PYTHONPATH="$CI" python3 "$CI/d033/acceptance.py" bind > "$BASE/private/d033-bind.log" 2>&1 || rc=$?
grep -E '^PASS D033 '"$TP819_D033_KIND"' (running exact local app and fixture DNS|tenant role|voucher form|access created|access voucher and tenant persisted|native model config|unbound access empty|external identity discovery|actual binding|bound service filter|official single scope refresh)$' "$BASE/private/d033-bind.log" >> "$E" || true
if ((rc)); then
  PYTHONPATH="$CI" python3 "$CI/d033/acceptance.py" diagnostics > "$BASE/private/d033-bind-diagnostics.log" 2>&1 || true
  save_d033_diag "$BASE/private/d033-bind-diagnostics.log"
  exit "$rc"
fi
note "PASS $STAGE"
STAGE=actual-d033-readback
note "START $STAGE"
rc=0
PYTHONPATH="$CI" python3 "$CI/d033/acceptance.py" readback > "$BASE/private/d033-readback.log" 2>&1 || rc=$?
grep -E '^(PASS|FAIL) D033 '"$TP819_D033_KIND"' (bound discovery|current forecast and provenance|history current value|online|unbound discovery|unbound service filter|access deleted|single source GET)$' "$BASE/private/d033-readback.log" >> "$E" || true
save_d033_diag "$BASE/private/d033-readback.log"
if ((rc)); then
  PYTHONPATH="$CI" python3 "$CI/d033/acceptance.py" diagnostics > "$BASE/private/d033-readback-diagnostics.log" 2>&1 || true
  save_d033_diag "$BASE/private/d033-readback-diagnostics.log"
  exit "$rc"
fi
note "PASS $STAGE"
note "PASS D033 exact immutable package single-scope synthetic stock first-sequence acceptance $TP819_D033_KIND; NOT 503/recovery or real provider"
exit 0
fi
[[ "$TP819_LANE" == reviewed ]]
STAGE=actual-tempo-discovery-bind
note "START $STAGE"
set +e
python3 "$CI/tempo_stock.py" bind > "$BASE/private/$STAGE.log" 2>&1
tempo_bind_rc=$?
set -e
grep -E '^PASS tempo fixture DNS exact isolated IP$|^PASS (tempo-a|tempo-b) (access create|external identity discovery|native model config create|real discovery and bind API)$' "$BASE/private/$STAGE.log" >> "$E" || true
if ((tempo_bind_rc)); then exit "$tempo_bind_rc"; fi
note "PASS $STAGE"
tempo_scope_readback(){
  local phase="$1"
  python3 "$CI/tempo_scope_evidence.py" "$phase" 2>"$BASE/private/tempo-scope-$phase.log" |
    grep -E '^DIAG (before|after|failure) ((tempo-a|tempo-b) scope-(platform|protocol)=(present|absent)|(broker-owner|mosquitto) epoch=(changed|same)|scope-restart=(pending|clear)|scope-observer=unavailable)$' >> "$E" || true
}
tempo_scope_readback before
step refresh-broker-scope python3 tools/scope_sync.py once --stack-dir "$PWD"
tempo_scope_readback after
STAGE=actual-tempo-readback-unbind
note "START $STAGE"
set +e
python3 "$CI/tempo_stock.py" readback > "$BASE/private/$STAGE.log" 2>&1
tempo_readback_rc=$?
set -e
grep -E '^(PASS|FAIL) (tempo-a|tempo-b) (bound device discovery|current owner tariff|history owner tariff|online state|unbound device discovery)$|^PASS tempo shared feed role/day no duplicate$|^DIAG (tempo-a|tempo-b) current-category=(api-unavailable|wrong-response-shape|no-current-telemetry|provenance-mismatch|current-unavailable|attribution-mismatch|observation-time-mismatch|owner-rate-mismatch|current-interval-mismatch|series-mismatch|series-invalid|invalid-current-field)$' "$BASE/private/$STAGE.log" >> "$E" || true
if ((tempo_readback_rc)); then tempo_scope_readback failure; exit "$tempo_readback_rc"; fi
note "PASS $STAGE"
note 'PASS D008 two synthetic contracts: actual tenant discovery/bind/current/history/online/unbind and shared fixture feed'
STAGE=actual-reviewed-discovery-bind
note "START $STAGE"
set +e
python3 "$CI/reviewed_stock.py" bind > "$BASE/private/$STAGE.log" 2>&1
reviewed_rc=$?
set -e
grep -E '^PASS reviewed (DNS exact isolated IP|invalid license rejected|compact FormConfig|((DK1|DK2|DE-LU) (access create|external identity discovery|native model config create|real discovery and bind API)))$' "$BASE/private/$STAGE.log" >> "$E" || true
if ((reviewed_rc)); then exit "$reviewed_rc"; fi
note "PASS $STAGE"
step refresh-reviewed-broker-scope python3 tools/scope_sync.py once --stack-dir "$PWD"
STAGE=actual-reviewed-readback-unbind
set +e
python3 "$CI/reviewed_stock.py" readback > "$BASE/private/$STAGE.log" 2>&1
reviewed_rc=$?
set -e
grep -E '^PASS reviewed (DK1|DK2|DE-LU) (bound device discovery|current telemetry and provenance|history confirmed|online state|unbound device discovery)$' "$BASE/private/$STAGE.log" >> "$E" || true
if ((reviewed_rc)); then exit "$reviewed_rc"; fi
note "PASS $STAGE"
note 'PASS exact combined 1.0.5 candidate existing Tempo/D012/D014 synthetic stock regression; real suppliers, hardware and formal release NOT tested'
