# High-Scale Distributed Rate Limiter & API Gateway

```text
Go Proxy  ·  Redis State Plane  ·  Lua Automation  ·  Docker Orchestrated  ·  k6 Load Tested
```

> A high-performance API gateway proxy built to shield downstream microservices from traffic spikes and resource exhaustion. This system offloads rate-limiting state to a centralized Redis tier, enforcing global tenant boundaries atomically while keeping proxy execution overhead sub-millisecond under high concurrency.

---

## 1: System Overview

### 1.1: The Horizontal Scale Paradigm
Scaling an API gateway vertically by adding raw CPU allocation and memory capacity to a single computing instance hits an operational ceiling under immense load. High-concurrency traffic conditions inevitably trigger operating system kernel bottlenecks, severe thread context-switching overhead, and physical network interface card (NIC) saturation. Once hardware network interfaces bottleneck, adding localized compute resources yields diminishing returns.

This architecture implements a horizontal deployment layout. The proxy workload is distributed across an elastic pool of lightweight, identical Go gateway nodes operating within an isolated virtual private cloud (VPC). Shifting compute requirements to a horizontal fleet ensures that ingress capacity scales linearly while minimizing the operational blast radius; a fatal failure or hardware outage on a single proxy node does not compromise cluster availability.

### 1.2: The Edge Load Balancing Layer
A public-facing network load balancer (NLB) occupies the network perimeter to distribute incoming traffic across the Go proxy tier via a Least Connections scheduling algorithm. This load balancing ingress layer abstracts the internal network topology and prevents direct exposure of private node IP addresses to the public internet.

The primary architectural trade-off introduced by this layer involves state visibility. Because the edge load balancer routes incoming requests dynamically based on real-time connection counts, consecutive HTTP requests originating from an identical tenant or API key frequently land on entirely separate physical servers. This behavior renders localized, in-memory state tracking ineffective. Without a shared data mechanism, individual gateway nodes remain blind to the global traffic profile, allowing malicious actors to bypass rate caps by cycling requests across separate proxy endpoints.

### 1.3: Stateless Compute vs. Stateful Cache Planes
To eliminate the visibility bottleneck without introducing complex, high-latency state synchronization mechanisms between gateway nodes, the architecture decouples application compute from database memory state:

* **Stateless Compute Tier:** The Go proxy instances do not store session flags, localized sync maps, or client counters within application memory. Because the instances are fully stateless, the gateway cluster can aggressively scale up or down via automation triggers based on real-time CPU and memory utilization without incurring data rebalancing penalties or initialization lag.
* **Stateful Cache Plane:** All global state tracking, tenant bucket quotas, and sliding-window timestamps are offloaded down to a centralized Redis cluster. The stateless Go proxies interact with this state layer via persistent, highly optimized TCP connection pools using the native Redis Serialization Protocol (RESP) to maintain sub-millisecond execution overhead.

---

## 2: Distributed Architecture & Visual Topology

### 2.1: Perimeter Ingress & State Evaluation Model
The sequence diagram below charts the runtime lifecycle of a high-throughput client payload navigating the distributed perimeter network. It models how stateless compute nodes isolate parsing while relying on a centralized data plane for atomic evaluation:

```mermaid
sequenceDiagram
    autonumber
    actor User as Client Application
    participant LB as Edge Load Balancer
    participant GW as Go Gateway Tier (Stateless)
    participant DB as Redis State Plane (Stateful)
    participant SVC as Downstream Service (VPC)

    User->>LB: Inbound HTTP Request
    LB->>GW: Forward TCP Connection (Least Conn Scheduling)
    Note over GW: Extract Tenant Token & Match Path Route
    GW->>DB: Execute Atomic Rate Check via EVALSHA (Lua)
    DB-->>GW: Return Budget Allocation State & Dynamic TTL
    
    alt Tokens Available (Request Allowed)
        GW->>SVC: Reverse Proxy Payload (Direct VPC Routing)
        SVC-->>GW: HTTP Response Stream
        GW-->>User: HTTP 200 OK + Target Data Payload
    else Rate Threshold Exceeded (Drop Traffic)
        GW-->>User: HTTP 429 Too Many Requests (Includes Retry-After Header)
    end
```

### 2.2: Component Directory Mapping & Workspace Layout
├── cmd/
│   └── gateway/
│       └── main.go          # System entry point, flag parsing, and dependency wiring
├── internal/
│   ├── config/
│   │   └── config.go        # Environment variable parsing and configuration structs
│   ├── limiter/
│   │   ├── sliding_window.go # Go wrapper managing Redis state evaluation
│   │   └── script.lua        # Atomic evaluation engine executed inside Redis RAM
│   ├── middleware/
│   │   └── ratelimit.go      # Intercepts inbound HTTP traffic & manages local backstops
│   └── proxy/
│       └── reverse.go        # Low-latency path-based HTTP reverse proxy engine
├── scripts/
│   └── stress-test.js        # High-concurrency performance benchmark script using k6
├── docker-compose.yml        # Multi-container cluster orchestration layout
└── README.md

---

## 3: The State Plane & Concurrency Control

### 3.1: The Distributed Data Synchronicity Problem
Because the compute tier scales horizontally across decoupled node instances, maintaining an accurate, global count of client requests introduces a classic distributed data synchronization challenge. If a client fires consecutive, concurrent API requests that land on separate gateway instances simultaneously, both gateways will read the historical state from Redis at the exact same millisecond. 

If the tracking logic relies on standard application-level read-then-mutate operations, both nodes will independently pull the same counter value, determine that the client is under their quota limit, increment the value locally, and write it back. This results in an uncoordinated overwrite—silently allowing the client to exceed their structural traffic allocation due to a stale read synchronization lag.

### 3.2: Atomic Evaluation via Cached Redis Lua Scripts
To eliminate network round-trip overhead and enforce strict isolation boundaries, this architecture offloads the entire rate-limiting decision engine directly into Redis memory via embedded Lua scripts. Instead of executing multiple read, compute, and write operations across separate network dispatches, the Go proxy bundles these operations and transmits them to the state plane in a single `EVALSHA` transaction block.

Redis executes Lua scripts deterministically and atomically within a single-threaded execution loop. While a script runs inside the Redis data plane, all other inbound commands are paused. This guarantees that the entire sliding-window calculation—fetching timestamps, purging expired logs, counting active tokens, and incrementing metrics—occurs as a single, uninterrupted transaction inside RAM before returning the final allowance boolean back to the Go node.

### 3.3: Mitigation of Concurrency Race Conditions (Check-Then-Set Faults)
By shifting the state evaluation logic into an isolated database transaction, the system structurally mitigates **Check-Then-Set (CTS)** faults. 

In a traditional database setup, a Time-of-Check to Time-of-Use (TOCTOU) vulnerability exists: a window of vulnerability between the moment a resource availability check occurs and the moment the state modification is committed. Under high-concurrency stress testing, this gap allows racing requests to slip past the rate limiter unpenalized. Running the check and set phases natively within an atomic Lua script collapses this temporal gap entirely. The state cannot be modified by any concurrent thread or external application instance mid-evaluation, ensuring absolute transactional integrity down to the microsecond level under extreme throughput profiles.

---

## 4: Fault Tolerance & Resiliency Engines

### 4.1: Downstream Isolation via Circuit Breaking
To prevent cascading systemic failures across the internal network cluster, the reverse proxy engine integrates a structural circuit breaker pattern. When a downstream microservice experiences resource exhaustion and begins returning consistent HTTP 5xx errors or exceeding timeout thresholds, the circuit breaker trips from a Closed to an Open state. 

Once open, the gateway short-circuits subsequent traffic targeting that specific service route immediately at the perimeter—returning an instantaneous HTTP 503 Service Unavailable directly to the client. This defensive cutoff completely isolates the failing service, cutting off incoming request volume so the downstream dependency can recover its thread pools and memory capacity without being continuously crushed by traffic.

### 4.2: Local In-Memory Fallbacks & Graceful Degradation
If the centralized Redis State Plane becomes completely unreachable due to an unexpected network partition, hardware failover, or cluster election delay, the gateway cluster drops back to a highly resilient fail-open local fallback mode. Instead of failing blindly or rejecting legitimate client requests, individual Go proxy nodes dynamically initialize localized emergency fallbacks.

The middleware instantly switches to tracking basic request cadences using a thread-safe, memory-bounded local `sync.Map` cache. While this emergency local configuration cannot track global boundaries across separate machines perfectly due to the state horizon, it serves as a critical resiliency backstop. It preserves basic, high-threshold rate protection on a per-node basis, ensuring the gateway maintains continuous system uptime and traffic processing capabilities during catastrophic infrastructure outages.

### 4.3: Connection Pooling & TCP Failover Management
To completely eliminate the processing and latency penalties of continuously opening and closing raw network sockets for every inbound transaction, the system implements persistent TCP connection pooling to the Redis tier. The Go application pre-allocates an optimized pool of keep-alive network connections during the initial system boot phase.

Inbound worker routines check out an active connection handle, transmit their atomic payloads, and instantly return the handle back to the pool. This arrangement limits execution latency to raw memory and RAM processing speeds. If an established TCP connection drops or suffers an unrecoverable timeout, the pool's network monitoring layer flags the socket as dead, drops it from rotation, and opens a fresh connection asynchronously without blocking active application runtime threads.

---

## 5: High-Concurrency Benchmarks & Performance Analysis

### 5.1: Automated Stress Suite Architecture (k6)
Validating system limits under sustained load requires an isolated, automated stress-testing engine. The evaluation suite utilizes an optimized k6 load-testing script engineered to simulate high-concurrency client traffic patterns. The execution runner spins up thousands of concurrent virtual users (VUs) within a controlled loop, targeting the proxy's rate-limited endpoints with highly concentrated burst traffic profiles.

The k6 instrumentation script tracks real-time data shapes—specifically request rates, HTTP status error percentages, and network data throughput configurations. By decoupling the test runner execution onto a separate compute thread, the suite guarantees that client-side resource constraints do not skew or artificially inflate the processing latency metrics recorded at the gateway perimeter.

### 5.2: Tail Latency Distribution Profiles under Load ($p50$, $p95$, $p99$)
Evaluating high-scale infrastructure performance using raw averages is fundamentally flawed, as arithmetic means mask critical worst-case latency spikes. This performance profile explicitly isolates tail latency distributions to analyze performance across the outer edges of the traffic spectrum:

* **$p50$ (Median Latency):** Represents the typical runtime execution speed, reflecting the standard processing path where requests execute under nominal network and memory condition thresholds.
* **$p95$ (95th Percentile):** Highlights the performance boundary for the majority of concurrent traffic, capturing variations introduced by transient network fluctuations or thread orchestration delays.
* **$p99$ (Tail Latency Boundary):** The primary benchmark metric for FAANG-scale infrastructure. This profile isolates the absolute worst-case performance bounds, capturing the cumulative impacts of operating system thread scheduling latencies, socket connection pool contention, and Redis Lua execution limits during peak saturation windows.

### 5.3: Resource Saturation & Proxy Execution Overhead Metrics
Beyond external latency timers, system profiling monitors internal resource footprint metrics under maximum load conditions to establish efficiency boundaries:

* **Gateway Proxy Overhead:** Measures the strict internal execution delta introduced exclusively by the Go routing engine and Lua logic—calculated by subtracting downstream service response times from the total perimeter ingress duration. This overhead consistently tracks sub-millisecond profiles under intense thread concurrency.
* **CPU Utilization Efficiency:** Monitors core Go runtime scheduling patterns (`runtime.GOMAXPROCS`), validating that the multi-threaded proxy engine scales work across available silicon without triggering excessive kernel thread lockups or garbage collection (GC) pauses.
* **Memory Footprint Stability:** Tracks heap allocation behaviors during long-running stress tests, proving that the stateless architecture maintains a stable, low-kilobyte memory footprint per active connection with zero memory leaks or uncollected allocations.

---

## 6: Local Deployment & Environment Setup

### 6.1: Multi-Container Cluster Orchestration (Docker Compose)
To emulate the distributed topology locally, the architecture defines a multi-container deployment plane utilizing Docker Compose. This configuration isolates the separate stateless compute nodes and the stateful cache engine within a unified, dedicated internal network bride. This local layout ensures realistic socket connectivity, network interface boundaries, and container-name DNS resolution patterns that mirror production cloud environments.

### 6.2: Step-by-Step Initialization Protocol
Spinning up the complete gateway infrastructure requires strict sequence management to ensure the state plane is fully operational before the stateless compute proxies attempt to initialize their persistent TCP connection pools.

1. **Clone the Source Repository:**
   ```bash
   git clone [https://github.com/your-username/distributed-rate-limiter.git](https://github.com/your-username/distributed-rate-limiter.git)
   cd distributed-rate-limiter