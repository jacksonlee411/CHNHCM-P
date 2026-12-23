"""Register only the two synthetic public issuers of a verified test profile."""
import base64
import json
import os
from pathlib import Path
import sys
import uuid

sys.path.insert(0, str(Path(__file__).resolve().parents[2] / "scripts"))
import local_runtime as runtime


def unique(pairs):
    if len(dict(pairs)) != len(pairs):
        raise ValueError("机构登记字段重复")
    return dict(pairs)


def registration(data, instance):
    book = json.loads(data, object_pairs_hook=unique)
    if list(book) != ["Instance", "Bank", "Withholding"] or book["Instance"] != instance:
        raise ValueError("机构登记与验证实例不符")
    ids, keys = [], []
    for role in ("Bank", "Withholding"):
        office = book[role]
        if list(office) != ["Issuer", "Key"]:
            raise ValueError("登记仅接受公钥及机构原号")
        issuer = str(uuid.UUID(office["Issuer"]))
        key = base64.b64decode(office["Key"], validate=True)
        if (issuer != office["Issuer"] or uuid.UUID(issuer).version not in range(1, 6) or len(key) != 32
                or base64.b64encode(key).decode() != office["Key"] or issuer in ids or key in keys):
            raise ValueError("出具方及用途应独立")
        ids.append(issuer)
        keys.append(key)
    return book, ids, keys


def register(data):
    if not runtime.temporary_profile() or os.environ.get("CHNHCM_LOCAL_PROFILE") != runtime.PROFILE:
        raise ValueError("仅本树临时渠道可登记")
    with runtime.lifecycle_lock():
        db = runtime.database_container()
        if not db or not db["running"]:
            raise ValueError("临时实例未运行")
        runtime.verify_api(runtime.connection())
        instance = runtime.read_private(runtime.CONFIG)["instance"]
        book, ids, keys = registration(data, instance)
        root = runtime.STATE / "channel"
        root.mkdir(mode=0o700, exist_ok=True)
        if root.is_symlink() or root.stat().st_uid != os.getuid() or root.stat().st_mode & 0o077:
            raise ValueError("请核对私有渠道目录")
        for path in root.glob("offices_*.json"):
            if (path.is_symlink() or not path.is_file() or path.stat().st_uid != os.getuid()
                    or path.stat().st_mode & 0o077):
                raise ValueError("出具方登记不可用")
            _, prior, public = registration(path.read_bytes(), instance)
            if set(ids).intersection(prior) or set(keys).intersection(public):
                raise ValueError("机构原号或公钥已经登记")
        file = root / ("offices_" + "_".join(ids) + ".json")
        with file.open("x", encoding="utf8") as out:
            os.fchmod(out.fileno(), 0o600)
            json.dump(book, out, separators=(",", ":"))
        return root


if __name__ == "__main__":
    try:
        print(register(sys.stdin.buffer.read()))
    except (ValueError, KeyError, TypeError, AttributeError) as err:
        raise SystemExit("未登记，须核对实例和两家出具方的公钥及原号") from err
