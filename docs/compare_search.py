"""Summarize two TestWorldQuality runs on the same database, in input order."""

import argparse
import csv
import sys
from collections import Counter


def groups(row):
    band, kind, lang = row["band"], row["kind"], row["lang"]
    panel = "DACH" if band == "DACH" else "World"
    yield panel, kind, lang
    if kind == "full" and lang == "de":
        yield panel, "full_de", row["country"] if panel == "DACH" else band


def compare(before, after):
    columns = ("band", "kind", "lang", "query", "id", "name", "country")
    totals = {}
    for i, (old, new) in enumerate(zip(before, after, strict=True), 1):
        if any(old[key] != new[key] for key in columns):
            raise ValueError(f"Different test inputs at case {i}")
        a, b = int(old["position"]), int(new["position"])
        for group in groups(new):
            counts = totals.setdefault(group, Counter())
            counts["n"] += 1
            for k in (1, 3, 10):
                counts[f"old{k}"] += 0 < a <= k
                counts[f"new{k}"] += 0 < b <= k
            counts["gain1"] += a != 1 and b == 1
            counts["loss1"] += a == 1 and b != 1
            counts["old_empty"] += int(old["found"]) == 0
            counts["new_empty"] += int(new["found"]) == 0
    if not totals:
        raise ValueError("No test cases")
    writer = csv.writer(sys.stdout, lineterminator="\n")
    fields = list(next(iter(totals.values())))
    writer.writerow(["panel", "query", "group", *fields])
    for key, counts in totals.items():
        writer.writerow([*key, *(counts[field] for field in fields)])


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("before")
    parser.add_argument("after")
    args = parser.parse_args()
    with open(args.before, encoding="utf-8", newline="") as a, open(
        args.after, encoding="utf-8", newline=""
    ) as b:
        compare(csv.DictReader(a), csv.DictReader(b))
