#!/usr/bin/env python3
"""Minimal Cairn ask client. Stdlib only."""

import json
import sys
import urllib.request

def main() -> None:
    question = " ".join(sys.argv[1:]) or "How do I fail over the payments database?"
    req = urllib.request.Request(
        "http://127.0.0.1:8080/v1/ask",
        data=json.dumps({"question": question}).encode(),
        headers={"Content-Type": "application/json"},
        method="POST",
    )
    with urllib.request.urlopen(req) as resp:
        payload = json.load(resp)
    print(payload["answer"])
    for cite in payload.get("citations") or []:
        print(f"  [{cite['n']}] {cite['path']} lines {cite['lines']}")

if __name__ == "__main__":
    main()
