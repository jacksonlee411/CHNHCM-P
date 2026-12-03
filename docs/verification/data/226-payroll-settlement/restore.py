import hashlib,json,os,pathlib,subprocess,time
import sys
root=pathlib.Path(sys.argv[1]).resolve(strict=True)
upgrader=pathlib.Path(sys.argv[2]).resolve(strict=True)
image=pathlib.Path('deploy/local/postgres-image.txt').read_text().strip()
box='chnhcm-226-restore-'+str(os.getpid())
def db(cmd,**kw):
 return subprocess.run(['docker','exec','-i',box,*cmd],check=True,**kw)
def sql(query):
 return db(['psql','-qXAt','-v','ON_ERROR_STOP=1','-U','postgres','-d','chnhcm','-c',query],capture_output=True,text=True).stdout.strip()
def facts(tables):
 return {table: sql("SELECT count(*),md5(string_agg(to_jsonb(r)::text,',' ORDER BY to_jsonb(r)::text)) FROM "+table+" r") for table in tables}
subprocess.run(['docker','run','--rm','-d','--name',box,'--network','none','-e','POSTGRES_HOST_AUTH_METHOD=trust',image],check=True,stdout=subprocess.DEVNULL)
try:
 for _ in range(60):
  v=subprocess.run(['docker','exec',box,'pg_isready','-h','127.0.0.1','-q','-U','postgres'])
  if v.returncode==0:break
  time.sleep(1)
 roles=b'\n'.join(l for l in (root/'roles.sql').read_bytes().splitlines() if l.strip()!=b'CREATE ROLE postgres;')
 db(['psql','-qX','-v','ON_ERROR_STOP=1','-U','postgres'],input=roles,stdout=subprocess.DEVNULL,stderr=subprocess.DEVNULL)
 db(['createdb','-U','postgres','chnhcm'])
 with (root/'database.dump').open('rb') as dump:db(['pg_restore','--exit-on-error','-U','postgres','-d','chnhcm'],stdin=dump)
 tables=sql("SELECT format('%I.%I',schemaname,tablename) FROM pg_tables WHERE schemaname IN ('compensation','payroll','configuration') ORDER BY 1").splitlines()
 before=facts(tables)
 assert sql("SELECT max(version_id) FROM public.goose_db_version")=='74'
 subprocess.run(['docker','cp',str(upgrader),box+':/tmp/upgrader'],check=True,stdout=subprocess.DEVNULL)
 def upgrade():
  return subprocess.run(['docker','exec','-e','CHNHCM_ADMIN_DATABASE_URL=postgresql://postgres@/chnhcm?host=/var/run/postgresql',box,'/tmp/upgrader','-mode','migrate'],capture_output=True,text=True)
 sql("CREATE FUNCTION public.stop226() RETURNS event_trigger LANGUAGE plpgsql AS $$ BEGIN IF to_regclass('payment.attempt') IS NOT NULL THEN RAISE EXCEPTION '226 simulated interruption'; END IF; END $$; CREATE EVENT TRIGGER stop226 ON ddl_command_end WHEN TAG IN ('CREATE TABLE') EXECUTE FUNCTION public.stop226()")
 fail=upgrade()
 assert fail.returncode and '226 simulated interruption' in fail.stderr,fail.stderr
 assert sql("SELECT to_regclass('worktime.publication') IS NULL AND NOT EXISTS(SELECT FROM public.goose_db_version WHERE version_id=75)")=='t'
 assert facts(tables)==before
 sql("DROP EVENT TRIGGER stop226; DROP FUNCTION public.stop226()")
 for i in range(2):
  run=upgrade()
  assert run.returncode==0,run.stderr
  assert sql("SELECT count(*) FROM public.goose_db_version WHERE version_id=75 AND is_applied")=='1'
  assert facts(tables)==before
 print(json.dumps(dict(archive=root.name,archiveSha256=hashlib.sha256((root/'database.dump').read_bytes()).hexdigest(),oldTables=len(tables),originalTrials=before['payroll.trial'],interruption='rolled back',upgradeAndRetry=2,allOriginalDigestsEqual=True),indent=2))
finally:
 subprocess.run(['docker','rm','-f',box],stdout=subprocess.DEVNULL,check=True)
