local key = KEYS[1]
local now = tonumber(ARGV[1])
local clear_before = tonumber(ARGV[2])
local window = tonumber(ARGV[3])
local limit = tonumber(ARGV[4])

-- Remove old logs outside the current sliding time window
redis.call('ZREMRANGEBYSCORE', key, 0, clear_before)

-- Get the current number of requests in the sliding window
local current_requests = redis.call('ZCARD', key)

local allowed = 0
if current_requests < limit then
    local unique_id = tostring(now) .. "-" .. tostring(current_requests)
    redis.call('ZADD', key, now, unique_id)
    redis.call('EXPIRE', key, window)
    allowed = 1
    current_requests = current_requests + 1
end

-- Calculate remaining requests left in this structural window
local remaining = limit - current_requests
if remaining < 0 then remaining = 0 end

-- Calculate time remaining (seconds) until this window completely clears out
local ttl = redis.call('TTL', key)
if ttl < 0 then ttl = window end

-- Return array data: [allowed_status, remaining_count, reset_ttl]
return {allowed, remaining, ttl}