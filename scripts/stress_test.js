import http from 'k6/http';
import { sleep, check } from 'k6';

export const options = {
    vus: 20,
    duration: '10s',
};

export default function () {
    const url = 'http://localhost:8080/api/v1/resource';

    // Pass a configuration param telling k6 NOT to mark 429s as failures
    const res = http.get(url, {
        responseCallback: http.expectedStatuses(200, 429)
    });

    check(res, {
        'status is 200 (Allowed)': (r) => r.status === 200,
        'status is 429 (Rate Limited)': (r) => r.status === 429,
    });

    sleep(0.05);
}