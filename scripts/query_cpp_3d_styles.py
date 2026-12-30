#!/usr/bin/env python3
"""Queries the local MIT cpp-3d-styles SQLite catalog safely (parameterized)."""
from __future__ import annotations
import json
import sqlite3
import sys
from pathlib import Path


def main() -> None:
    if len(sys.argv) < 2:
        print(json.dumps({"families": [], "items": [], "total": 0}))
        return
    db_path = Path(sys.argv[1])
    q = sys.argv[2].strip() if len(sys.argv) > 2 else ""
    family = sys.argv[3].strip() if len(sys.argv) > 3 else ""
    limit = int(sys.argv[4]) if len(sys.argv) > 4 else 120
    limit = max(1, min(630, limit))

    con = sqlite3.connect(f"file:{db_path}?mode=ro", uri=True)
    con.row_factory = sqlite3.Row
    cur = con.cursor()

    fams = [
        {"family": r[0], "count": r[1]}
        for r in cur.execute("SELECT family, COUNT(*) FROM look GROUP BY family ORDER BY COUNT(*) DESC").fetchall()
    ]
    where = []
    params = []
    if family and family.lower() != "all":
        where.append("family = ?")
        params.append(family)
    if q:
        like = f"%{q}%"
        where.append("(CAST(n AS TEXT) = ? OR name LIKE ? OR title LIKE ? OR mood LIKE ? OR light LIKE ? OR colour LIKE ? OR signature LIKE ?)")
        params.extend([q, like, like, like, like, like, like])

    sql_where = ("WHERE " + " AND ".join(where)) if where else ""
    total = cur.execute(f"SELECT COUNT(*) FROM look {sql_where}", params).fetchone()[0]
    rows = cur.execute(
        f"SELECT n, name, title, family, mood, light, movement, colour FROM look {sql_where} ORDER BY n ASC LIMIT ?",
        [*params, limit],
    ).fetchall()

    items = [
        {
            "id": r["n"],
            "name": r["name"],
            "title": r["title"],
            "family": r["family"],
            "mood": r["mood"] or "",
            "light": r["light"] or "",
            "movement": r["movement"] or "",
            "colour": r["colour"] or "",
            "still": f"/api/v1/pipeline/cpp3d/still/{r['n']}",
        }
        for r in rows
    ]
    con.close()
    print(json.dumps({"families": fams, "items": items, "total": total}, ensure_ascii=False))


if __name__ == "__main__":
    main()
