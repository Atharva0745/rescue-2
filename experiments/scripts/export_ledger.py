#!/usr/bin/env python3
import argparse
import csv
import json
from pathlib import Path


def main():
    parser = argparse.ArgumentParser(description="Export JSONL ledger events to CSV or JSON")
    parser.add_argument("--input", required=True, help="ledger JSONL file")
    parser.add_argument("--output", required=True, help="destination .csv or .json")
    args = parser.parse_args()

    input_path = Path(args.input)
    output_path = Path(args.output)
    events = []
    with input_path.open("r", encoding="utf-8") as source:
        for line_number, line in enumerate(source, 1):
            if not line.strip():
                continue
            try:
                events.append(json.loads(line))
            except json.JSONDecodeError as error:
                raise SystemExit(f"{input_path}:{line_number}: invalid JSON: {error}")

    if output_path.suffix.lower() == ".json":
        output_path.write_text(json.dumps(events, indent=2) + "\n", encoding="utf-8")
    elif output_path.suffix.lower() == ".csv":
        columns = sorted({key for event in events for key in event})
        with output_path.open("w", newline="", encoding="utf-8") as destination:
            writer = csv.DictWriter(destination, fieldnames=columns)
            writer.writeheader()
            for event in events:
                row = {
                    key: json.dumps(value, separators=(",", ":")) if isinstance(value, (dict, list)) else value
                    for key, value in event.items()
                }
                writer.writerow(row)
    else:
        raise SystemExit("output extension must be .csv or .json")


if __name__ == "__main__":
    main()
