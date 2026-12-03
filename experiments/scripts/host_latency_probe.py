#!/usr/bin/env python3
import argparse
import json
import time
import urllib.error
import urllib.request


def percentile(values, quantile):
    if not values:
        return 0.0
    values = sorted(values)
    return values[min(int((len(values) - 1) * quantile), len(values) - 1)]


def cpu_counters():
    with open("/proc/stat", encoding="ascii") as cpu_file:
        fields = cpu_file.readline().split()
    values = [int(value) for value in fields[1:]]
    idle = values[3] + (values[4] if len(values) > 4 else 0)
    return sum(values), idle


def cpu_percent(previous, current):
    total_delta = current[0] - previous[0]
    idle_delta = current[1] - previous[1]
    if total_delta <= 0:
        return 0.0
    return 100 * (1 - idle_delta / total_delta)


def main():
    parser = argparse.ArgumentParser(description="Probe localhost responsiveness and scheduler lag")
    parser.add_argument("--url", default="http://127.0.0.1:8080/healthz")
    parser.add_argument("--duration-seconds", type=float, default=20)
    parser.add_argument("--interval-ms", type=float, default=50)
    args = parser.parse_args()

    if not args.url.startswith("http://127.0.0.1:") and not args.url.startswith("http://localhost:"):
        raise SystemExit("probe target must be loopback")
    if not 0 < args.duration_seconds <= 300 or not 5 <= args.interval_ms <= 1000:
        raise SystemExit("duration must be <=300s and interval must be 5-1000ms")

    interval = args.interval_ms / 1000
    end = time.monotonic() + args.duration_seconds
    target = time.monotonic()
    request_ms = []
    scheduler_lag_ms = []
    cpu_usage_percent = []
    failures = 0
    previous_cpu = cpu_counters()

    while target < end:
        target += interval
        delay = target - time.monotonic()
        if delay > 0:
            time.sleep(delay)
        actual = time.monotonic()
        scheduler_lag_ms.append(max(0.0, actual - target) * 1000)
        started = time.monotonic()
        try:
            with urllib.request.urlopen(args.url, timeout=1) as response:
                response.read()
                if response.status != 200:
                    failures += 1
        except (OSError, urllib.error.URLError, TimeoutError):
            failures += 1
        request_ms.append((time.monotonic() - started) * 1000)
        current_cpu = cpu_counters()
        cpu_usage_percent.append(cpu_percent(previous_cpu, current_cpu))
        previous_cpu = current_cpu

    print(json.dumps({
        "samples": len(request_ms),
        "failures": failures,
        "cpu_usage_percent_p95": round(percentile(cpu_usage_percent, 0.95), 3),
        "cpu_usage_percent_max": round(max(cpu_usage_percent, default=0), 3),
        "health_latency_ms_p50": round(percentile(request_ms, 0.50), 3),
        "health_latency_ms_p95": round(percentile(request_ms, 0.95), 3),
        "health_latency_ms_p99": round(percentile(request_ms, 0.99), 3),
        "health_latency_ms_max": round(max(request_ms, default=0), 3),
        "scheduler_lag_ms_p95": round(percentile(scheduler_lag_ms, 0.95), 3),
        "scheduler_lag_ms_max": round(max(scheduler_lag_ms, default=0), 3),
    }, sort_keys=True))


if __name__ == "__main__":
    main()
