local key = KEYS[1]
local now = tonumber(ARGV[1])
local clear_before = tonumber(ARGV[2])
local window = tonumber(ARGV[3])
local limit = tonumber(ARGV[4])

-- Remove old logs outside the current sliding time window
redis.call('ZREMRANGEBYSCORE', key, 0, clear_before)

-- Get the current number of requests in the sliding window
local current_requests = redis.call('ZCARD', key)

if current_requests < limit then
    -- Log current request with the current timestamp
    redis.call('ZADD', key, now, now)
    -- Set an expiration for the key to prevent it from growing indefinitely
    redis.call('EXPIRE', key, window + 1)
    return 1 -- Approved
else
    return 0 -- Blocked
end
