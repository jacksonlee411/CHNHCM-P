"""Summarize one real PostgreSQL extended-protocol call per synthetic HTTP arm.

Input stays in memory. Output includes fixed stage names, elapsed times and counts.
"""
from datetime import datetime
import json
import sys


def micros(text):
    stamp = datetime.fromisoformat(text.replace(" UTC", "+00:00"))
    return round(stamp.timestamp() * 1_000_000)


def ms(value):
    return round(value / 1000, 3)


def usable_clock(meta):
    a, b = meta["before"], meta["after"]
    if not (a["OK"] and b["OK"]):
        return None
    if max(a["Low"], b["Low"]) > min(a["High"], b["High"]):
        return None
    low, high = min(a["Low"], b["Low"]), max(a["High"], b["High"])
    if max(a["High"]-a["Low"], b["High"]-b["Low"]) > 5000:
        return None
    for arm in meta.get("arms",{}).values():
        for row in arm["Samples"] or []:
            left, right = row["Server"]-row["To"], row["Server"]-row["From"]
            if right < low or left > high:
                return None
            if right-left <= 5000:
                low, high = min(low,left), max(high,right)
    # A read spans two network legs. The union of several readings can be wider
    # than any one reading. Report the full width and reject ambiguous cycles.
    if high-low > 12000:
        return None
    return low, high


def delta_rows(left, right, kernel):
    if not left or not right or left is right or left["Birth"] != right["Birth"] or left["PID"] != right["PID"]:
        return None
    if left["To"] > right["From"] or right["Ticks"] < left["Ticks"]:
        return None
    result = {"span_ms":[ms(right["From"]-left["To"]), ms(right["To"]-left["From"])],
              "cpu_ticks":right["Ticks"]-left["Ticks"], "runtime_ms":None, "ready_ms":None}
    if (left["Sched"] and right["Sched"] and right["Run"] >= left["Run"]
            and right["Ready"] >= left["Ready"] and right["Slices"] >= left["Slices"]):
        result["runtime_ms"] = round((right["Run"]-left["Run"])/1e6, 6)
        result["slices"] = right["Slices"]-left["Slices"]
        result["raw_ready_delta_ms"] = round((right["Ready"]-left["Ready"])/1e6, 6)
        if kernel == "1" or (kernel == "unknown" and right["Ready"] > left["Ready"]):
            result["ready_ms"] = result["raw_ready_delta_ms"]
    return result


def cpu_window(rows, start, end, kernel):
    inside = [r for r in rows if r["From"] >= start and r["To"] <= end]
    if len(inside) < 2:
        return len(inside), None
    out = delta_rows(inside[0], inside[-1], kernel)
    if out:
        out["covered_offsets_ms"] = [ms(inside[0]["To"]-start), ms(inside[-1]["From"]-start)]
    return len(inside), out


def cpu_report(arm, start, end, meta):
    samples = [r for r in arm["Samples"] or [] if r["PID"] == arm["PID"]]
    births = {r["Birth"] for r in samples}
    report = {"samples":len(samples), "read_errors":arm["ReadErrors"], "pid_lifetimes":len(births),
              "schedstat_readable":any(r["Sched"] for r in samples), "sched_schedstats":meta["kernel"]}
    if samples:
        spans=[s["To"]-s["From"] for s in samples]
        report["observer_rtt_ms"]={"sum":ms(sum(spans)),"max":ms(max(spans))}
    if len(births) != 1:
        return report, []
    inside, inner = cpu_window(samples,start,end,meta["kernel"])
    before = next((r for r in reversed(samples) if r["To"] <= start),None)
    after = next((r for r in samples if r["From"] >= end),None)
    report.update(inside_samples=inside, inside=inner)
    if before and after and arm["End"]:
        bracket = delta_rows(before,after,meta["kernel"])
        if bracket:
            bracket["outside_offsets_ms"] = [ms(before["From"]-start),ms(after["To"]-end)]
            report["envelope_including_adjacent_work"] = bracket
    return report, samples


def protocol(arm, data, clock, meta, samples):
    start = arm["Start"]
    end = min(arm["End"] or arm["Observed"], meta["server_cut"])
    lo, hi = clock
    window = [(t, r) for t, r in data if t + 1000 >= start + lo]
    if not arm["Name"]:
        return {"status":"statement_name_unavailable"}
    sessions = {r.get("session_id") for _, r in window}
    if len(sessions) != 1 or not all(sessions):
        return {"status":"missing_or_ambiguous_session"}

    phases, periods, planner = {}, {}, []
    current = last = first = previous_line = None
    partial = canceled = fatal = disconnected = False
    bare_allowed = False

    def offset(t):
        return [ms(max(0,t-start-hi)), ms(max(0,t+1000-start-lo))]

    for t, r in window:
        line = r.get("line_num")
        if not isinstance(line, int) or line <= 0 or (previous_line is not None and line != previous_line+1):
            return {"status":"log_gap"}
        previous_line = line
        kind = r["kind"]
        if kind in ("disconnect","session_fatal"):
            if last:
                disconnected |= kind=="disconnect"
                fatal |= kind=="session_fatal"
            if current or (last and last[0] in ("parse_end","bind_end")):
                partial, bare_allowed = True, False
            continue
        if kind in ("parse_begin","bind_begin","execute_begin"):
            stage = kind.split("_")[0]
            if t > end+hi:
                if current:
                    partial, current, bare_allowed = True, None, False
                continue
            if stage in phases or (last and (last[0]=="execute_end" or last[0].endswith("_server_cancel"))):
                return {"status":"ambiguous_sequence"}
            if current or (stage=="parse" and phases):
                partial = True
            if stage=="execute" and "duration_ms" not in phases.get("bind",{}):
                partial = True
            if stage=="bind" and arm.get("PrepStart") and not arm.get("CachedPrepare") and "duration_ms" not in phases.get("parse",{}):
                partial = True
            phases[stage] = {"start_offset_ms":offset(t)}
            periods[stage] = [t,None]
            current = stage
            first = t if first is None else first
            last = (kind,t)
            bare_allowed = stage=="execute" and not partial
        elif kind in ("parse_end","bind_end","execute_end","bare_duration"):
            stage = "execute" if kind=="bare_duration" else kind.split("_")[0]
            if kind=="bare_duration" and not bare_allowed:
                continue
            if current != stage:
                if current or (kind!="bare_duration" and t<=end+hi):
                    partial, current, bare_allowed = True, None, False
                continue
            phases[stage].update(end_offset_ms=offset(t),duration_ms=r["duration"])
            periods[stage][1] = t
            last = (stage+"_end",t)
            current, bare_allowed = None, False
        elif kind=="target_cancel" and current:
            canceled = True
            phases[current]["server_cancel_offset_ms"] = offset(t)
            periods[current][1] = t
            last = (current+"_server_cancel",t)
            current, bare_allowed = None, False
        elif kind=="planner" and current=="bind" and r.get("planner"):
            user,system,elapsed = map(float, r["planner"])
            planner.append({"wall_ms":round(elapsed*1000,3),"cpu_ms":round((user+system)*1000,3)})
        elif kind in ("other_start","other_end","other_error") and (current or (last and last[0] in ("parse_end","bind_end"))):
            partial, current, bare_allowed = True, None, False
    if not last:
        return {"status":"no_paired_server_marker"}
    terminal = last[0]=="execute_end" or canceled
    status = "partial_sequence" if partial else ("observed" if terminal else "open_at_capture")
    answer = {"status":status,"stages":phases,"last_marker":last[0],"last_marker_offset_ms":offset(last[1]),
              "server_cancel_seen":canceled,"session_fatal_seen":fatal,"session_disconnect_seen":disconnected,
              "clock_offset_width_ms":ms(hi-lo),"log_precision_ms":1,"bind_planner":planner}
    if not partial:
        for stage,(a,b) in periods.items():
            if b is not None:
                _, cpu = cpu_window(samples,a+1000-lo,b-hi,meta["kernel"])
                if cpu:
                    phases[stage]["interior_cpu"] = cpu
        # An active sample bounds the whole SQL, never an unfinished phase.
        active = [r["From"] for r in samples if r["Active"] and r["From"]>=start and r["To"]<=end]
        lower = max(0,last[1]-first-1000)
        if active and not terminal:
            lower = max(lower,max(active)+lo-first-1000)
        answer["server_call_lower_bound_ms"] = ms(lower)
    if current:
        answer["unclosed_stage"] = current
    return answer



def main():
    meta=json.load(sys.stdin)
    projected=meta["pg_log"]
    records=[(micros(r["timestamp"]),r) for r in projected["records"]]
    fence=projected["fence"]
    malformed=projected["invalid"]

    clock=usable_clock(meta)
    for name in ("first","second"):
        arm=meta["arms"][name]
        t, end=arm["Start"],arm["End"] or arm["Observed"]
        out={"ordinal":arm["Ordinal"],"log_enabled":meta["enabled"],"log_reset":meta["reset"],"log_fence":fence,"clock_ok":bool(clock),"collection_ms":ms(meta["collection_us"]),"log_bytes_examined":projected.get("bytes_examined")}
        if t:
            cpu,samples=cpu_report(arm,t,end,meta)
            prep=None
            if arm["PrepStart"]:
                prep={"start_ms":ms(arm["PrepStart"]-t),"status":arm["PrepStatus"] or "open",
                      "already_prepared":arm["CachedPrepare"]}
                if arm["PrepEnd"]: prep.update(end_ms=ms(arm["PrepEnd"]-t),duration_ms=ms(arm["PrepEnd"]-arm["PrepStart"]))
                elif not arm["End"]: prep["lower_bound_ms"]=ms(arm["Observed"]-arm["PrepStart"])
            out.update(pgx_ms=ms(end-t),pgx_status=arm["Status"] or "open_at_collection",pgx_duration_is_lower_bound=not bool(arm["End"]),pgx_prepare=prep,cpu=cpu)
            if arm["Ordinal"]!=16:
                out["pg"]={"status":"unexpected_query_ordinal"}
            elif clock and fence and meta["enabled"] and not malformed:
                out["pg"]=protocol(arm,[(ts,r) for ts,r in records if r["pid"]==arm["PID"]],clock,meta,samples)
            else:
                out["pg"]={"status":"uncalibrated_or_incomplete_capture"}
        print("offer-phases arm="+name+" "+json.dumps(out,ensure_ascii=True,separators=(",",":")))


if __name__=="__main__":
    main()
