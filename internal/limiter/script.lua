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
    -- Clean, safe concatenation using standard built-in functions
    local unique_id = tostring(now) .. "-" .. tostring(current_requests)
    
    -- Log current request with the unique member string
    redis.call('ZADD', key, now, unique_id)
    
    -- Set an expiration for the key to prevent it from growing indefinitely
    redis.call('EXPIRE', key, window + 1)
    return 1 -- Approved
else
    return 0 -- Blocked
end