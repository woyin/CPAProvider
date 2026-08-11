# Preserve live streaming with pre-output failover

Combo requests retain token-by-token streaming. A Combo may try another Member Model only until it has exposed generated output or a side effect; after that commitment point it returns a diagnosable error rather than buffering or replaying the request. This preserves interactive latency and prevents duplicate output, charges, or tool effects.
