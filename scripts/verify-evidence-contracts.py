#!/usr/bin/env python3
"""Validate the shared examples against their public interchange schemas."""
import json
from pathlib import Path

from jsonschema import Draft202012Validator, FormatChecker

ROOT = Path(__file__).resolve().parents[1] / "docs/contributor/mesh-conformance"

for stem, fixture in (
    ("mesh-test-report", "example-report.json"),
    ("protocol-test-report", "reticulum-example-report.json"),
    ("protocol-test-report", "yggdrasil-example-report.json"),
    ("transport-replay", "replay-example.json"),
    ("remote-evidence", "remote-evidence-example.json"),
):
    schema = json.loads((ROOT / f"{stem}.schema.json").read_text())
    instance = json.loads((ROOT / fixture).read_text())
    Draft202012Validator.check_schema(schema)
    validator = Draft202012Validator(schema, format_checker=FormatChecker())
    validator.validate(instance)
    if validator.is_valid({**instance, "schema_version": "unknown"}):
        raise ValueError(f"{stem} accepts an unsupported version")
    print(f"validated {fixture}")
