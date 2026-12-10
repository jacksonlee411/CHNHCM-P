-- Extract only typed timing evidence from the disposable database's own log.
-- Neither protocol text, parameter values nor the server error detail leaves it.
WITH raw AS MATERIALIZED (
    SELECT pg_read_binary_file($1, $2, $3, true) AS bytes
), lines AS MATERIALIZED (
    SELECT line, seq
    FROM raw CROSS JOIN LATERAL string_to_table(
        CASE WHEN octet_length(bytes) < $3 THEN convert_from(bytes, 'UTF8') END, chr(10)
    ) WITH ORDINALITY AS parts(line,seq)
    WHERE line <> ''
), decoded AS MATERIALIZED (
    SELECT seq, CASE WHEN line IS JSON OBJECT THEN line::jsonb END AS item FROM lines
), fence AS (
    SELECT min(seq) AS seq FROM decoded WHERE item->>'message'='E126_PHASE_END'
), targets AS (
    SELECT DISTINCT * FROM unnest($4::integer[], $5::text[], $6::text[]) AS t(pid,stmt,sql)
), entries AS MATERIALIZED (
    SELECT d.seq,t.pid,t.stmt,t.sql,d.item,d.item->>'message' AS msg,
        substring(d.item->>'message' from '^duration: ([0-9.]+) ms') AS duration,
        regexp_replace(d.item->>'message', '^duration: [0-9.]+ ms[[:space:]]+', '') AS after_duration
    FROM decoded d CROSS JOIN fence f JOIN targets t ON true
    WHERE (d.item->>'pid')::integer=t.pid AND t.pid>0 AND (f.seq IS NULL OR d.seq<f.seq)
), typed AS (
    SELECT *,
        CASE
          WHEN msg='parse '||stmt||': '||sql THEN 'parse_begin'
          WHEN msg='bind <unnamed> to '||stmt THEN 'bind_begin'
          WHEN msg='execute '||stmt||': '||sql THEN 'execute_begin'
          WHEN duration IS NOT NULL AND after_duration='parse '||stmt||': '||sql THEN 'parse_end'
          WHEN duration IS NOT NULL AND after_duration='bind '||stmt||': '||sql THEN 'bind_end'
          WHEN duration IS NOT NULL AND after_duration='execute '||stmt||': '||sql THEN 'execute_end'
          WHEN msg ~ '^duration: [0-9.]+ ms$' THEN 'bare_duration'
          WHEN item->>'state_code'='57014' AND item->>'statement'=sql THEN 'target_cancel'
          WHEN msg='PLANNER STATISTICS' AND item->>'statement'=sql THEN 'planner'
          WHEN starts_with(msg,'disconnection:') THEN 'disconnect'
          WHEN item->>'error_severity'='FATAL' THEN 'session_fatal'
          WHEN msg ~ '^(parse |bind |execute |statement: )' THEN 'other_start'
          WHEN duration IS NOT NULL THEN 'other_end'
          WHEN item->>'error_severity' IN ('ERROR','FATAL','PANIC') THEN 'other_error'
          ELSE 'other'
        END AS kind
    FROM entries
), evidence AS (
    SELECT seq, jsonb_build_object(
        'timestamp',item->>'timestamp','pid',pid,'session_id',item->>'session_id',
        'line_num',(item->>'line_num')::integer,'kind',kind,
        'duration',CASE WHEN kind IN ('parse_end','bind_end','execute_end','bare_duration') THEN duration::numeric END,
        'planner',CASE WHEN kind='planner' THEN
            regexp_match(item->>'detail','([0-9.]+) s user, ([0-9.]+) s system, ([0-9.]+) s elapsed') END
    ) AS event FROM typed
)
SELECT jsonb_build_object(
    'bytes_examined',(SELECT octet_length(bytes) FROM raw),
    'fence', (SELECT seq IS NOT NULL FROM fence),
    'hardStop',(SELECT bytes IS NULL OR octet_length(bytes)>=$3 FROM raw),
    'invalid', (SELECT bytes IS NULL OR octet_length(bytes)>=$3 FROM raw) OR
        EXISTS (SELECT 1 FROM decoded d CROSS JOIN fence f WHERE d.item IS NULL AND (f.seq IS NULL OR d.seq<f.seq)),
    'records', coalesce((SELECT jsonb_agg(event ORDER BY seq) FROM evidence), '[]'::jsonb)
)::text
