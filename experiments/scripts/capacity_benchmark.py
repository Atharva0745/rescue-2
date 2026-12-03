#!/usr/bin/env python3
import argparse
import concurrent.futures
import json
import threading
import time
import urllib.error
import urllib.request
from collections import Counter


def make_request_id(run_id, level, sequence):
    return f"{run_id}-{level}-{sequence}"


def send_request(url, request_id, cost_ms, timeout):
    body = json.dumps({
        "request_id": request_id,
        "method": "report_location",
        "cost_ms": cost_ms,
    }).encode("utf-8")
    request = urllib.request.Request(
        url,
        data=body,
        headers={"Content-Type": "application/json"},
        method="POST",
    )
    start = time.perf_counter()
    try:
        with urllib.request.urlopen(request, timeout=timeout) as response:
            response.read()
            return response.status, time.perf_counter() - start
    except urllib.error.HTTPError as exc:
        exc.read()
        return exc.code, time.perf_counter() - start
    except Exception:
        return 0, time.perf_counter() - start


def run_level(url, run_id, level, rate, duration, cost_ms, timeout, workers):
    sent = 0
    statuses = Counter()
    latencies = []
    lock = threading.Lock()
    executor = concurrent.futures.ThreadPoolExecutor(max_workers=workers)
    futures = []
    started = time.perf_counter()
    interval = 1.0 / rate

    while time.perf_counter() - started < duration:
        sent += 1
        futures.append(executor.submit(
            send_request, url, make_request_id(run_id, level, sent),
            cost_ms, timeout
        ))
        target = started + sent * interval
        delay = target - time.perf_counter()
        if delay > 0:
            time.sleep(delay)

    for future in concurrent.futures.as_completed(futures):
        status, latency = future.result()
        with lock:
            statuses[status] += 1
            latencies.append(latency)
    executor.shutdown()

    latencies.sort()
    p95 = latencies[int(0.95 * (len(latencies) - 1))] if latencies else 0
    successful = statuses[200]
    print(
        f"{run_id},{level},{rate},{duration},{cost_ms},{sent},{successful},"
        f"{successful / sent:.4f},{p95:.4f}"
    )


def main():
    parser = argparse.ArgumentParser()
    parser.add_argument("--url", default="http://127.0.0.1:8080/v1/requests")
    parser.add_argument("--duration", type=float, default=10)
    parser.add_argument("--cost-ms", type=int, default=20)
    parser.add_argument("--timeout", type=float, default=15)
    parser.add_argument("--workers", type=int, default=32)
    parser.add_argument("--rates", type=int, nargs="+", default=[10, 20, 40, 80, 160])
    parser.add_argument("--run-id", default="")
    args = parser.parse_args()

    if not args.url.startswith("http://127.0.0.1:"):
        raise SystemExit("refusing target outside 127.0.0.1")

    run_id = args.run_id or f"capacity-{time.time_ns()}"
    print("run_id,level,rate,duration_s,cost_ms,sent,successful,success_ratio,p95_s")
    for level, rate in enumerate(args.rates, start=1):
        run_level(
            args.url, run_id, level, rate, args.duration, args.cost_ms,
            args.timeout, args.workers,
        )


if __name__ == "__main__":
    main()
