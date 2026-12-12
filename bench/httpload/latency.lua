done = function(summary, latency, requests)
  io.write(string.format("RESULT req=%d rps=%.0f err=%d p50=%.0f p90=%.0f p99=%.0f p999=%.0f p9999=%.0f max=%.0f mean=%.0f stdev=%.0f\n",
    summary.requests, summary.requests / (summary.duration / 1e6),
    summary.errors.connect + summary.errors.read + summary.errors.write + summary.errors.status + summary.errors.timeout,
    latency:percentile(50), latency:percentile(90), latency:percentile(99),
    latency:percentile(99.9), latency:percentile(99.99), latency.max, latency.mean, latency.stdev))
end
