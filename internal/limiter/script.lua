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
    -- FIX: Use a unique member string (now .. "-" .. math.random()) 
    -- so rapid requests in the same millisecond don't overwrite each other!
    local unique_member = now .. "-" .. redis.call('HRANDFIELD', '$', 1) or math.random()
    
    redis.call('ZADD', key, now, unique_member)
    redis.call('EXPIRE', key, window + 1)
    return 1 -- Approved
else
    return 0 -- Blocked
end