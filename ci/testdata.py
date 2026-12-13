#!/usr/bin/env python3
"""Turn the data of nerdz-test-db's testdb.sql (a 2016 pg_dump) into SQL for the current schema.

    testdata.py testdb.sql columns.txt > data.sql

columns.txt lists the columns of the current schema, one "table column" per line. Each COPY
block keeps the columns the table still has (renamed ones are mapped, dropped ones are cut from
every row); the sequences are set as in the dump. The output loads with the triggers off:
the rows are a snapshot, not new activity (no notifications, no flood limits).
"""
import re
import sys

RENAMED = {("profiles", "yahoo"): "telegram"}
# columns added since 2016 that have no default: the value of every row
ADDED = {("oauth2_clients", "scope"): "base:read,write"}


def main(dump_path, columns_path):
    current = {}
    with open(columns_path, encoding="utf-8") as f:
        for line in f:
            if line.strip():
                table, column = line.split()
                current.setdefault(table, set()).add(column)

    out = ["SET session_replication_role = replica;"]
    with open(dump_path, encoding="utf-8") as f:
        lines = iter(f.read().split("\n"))
    for line in lines:
        if line.startswith("SELECT pg_catalog.setval("):
            out.append(line)
            continue
        m = re.match(r'COPY (\w+) \((.*)\) FROM stdin;$', line)
        if not m:
            continue
        table = m.group(1)
        names = [c.strip().strip('"') for c in m.group(2).split(",")]
        names = [RENAMED.get((table, c), c) for c in names]
        if table not in current:
            raise SystemExit(f"table {table} is not in the current schema")
        keep = [i for i, c in enumerate(names) if c in current[table]]
        added = [(c, v) for (t, c), v in ADDED.items() if t == table and c not in names]
        columns = [names[i] for i in keep] + [c for c, _ in added]
        out.append(f"COPY public.{table} ({', '.join(chr(34) + c + chr(34) for c in columns)}) FROM stdin;")
        for row in lines:
            if row == "\\.":
                break
            fields = row.split("\t")
            out.append("\t".join([fields[i] for i in keep] + [v for _, v in added]))
        out.append("\\.")
    out.append("SET session_replication_role = DEFAULT;")
    print("\n".join(out))


if __name__ == "__main__":
    main(*sys.argv[1:])
