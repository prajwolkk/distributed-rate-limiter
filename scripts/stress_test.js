import http from 'k6/http';
import { sleep, check } from 'k6';

export const options = {
    scenarios: {
        // Multi-stage ramping configuration matching our FAANG benchmark requirements
        tenant_stress_profile: {
            executor: 'ramping-arrival-rate',
            startRate: 0,
            timeUnit: '1s',
            preAllocatedVUs: 200,
            maxVUs: 2000,
            stages: [
                { duration: '30s', target: 1000 }, // Stage 1: Ramp up from 0 to 1,000 RPS
                { duration: '2m', target: 5000 },  // Stage 2: Hold a steady-state load of 5,000 RPS
                { duration: '10s', target: 10000 }, // Stage 3: Sharp, sudden spike to 10,000 RPS
                { duration: '20s', target: 0 },     // Cool down phase
            ],
        },
    },
    thresholds: {
        // Assert that the gateway proxy layer doesn't introduce massive tail latency
        'http_req_duration': ['p(99)<20'],
    },
};

export default function () {
    const url = 'http://localhost:8080/api/v1/resource';

    // Alternate traffic simulating a mix of premium and anonymous consumer clients
    const tiers = ['anonymous', 'premium'];
    const selectedTier = tiers[Math.floor(Math.random() * tiers.length)];

    const params = {
        headers: {
            'X-Tier': selectedTier,
            'Content-Type': 'application/json'
        },
        responseCallback: http.expectedStatuses(200, 429)
    };

    const res = http.get(url, params);

    // Validate that our engine accurately issues approvals or rate limits cleanly
    check(res, {
        'transaction completed smoothly (200 or 429)': (r) => r.status === 200 || r.status === 429,
    });
}