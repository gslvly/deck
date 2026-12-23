-- 限流：一段时间内最多放过多少次
local redis = require("resty.redis")
local floor = math.floor

local Limiter = { prefix = "limit:", window = 60 }
Limiter.__index = Limiter

---@class Options
---@field max integer 最多几次
---@field window? number

---@param options Options
---@return table
function Limiter.new(options)
  local self = setmetatable({}, Limiter)
  self.max = options.max or 100
  self.window = options.window
  return self
end

--[[ 返回能不能过，
     以及还剩几次 ]]
function Limiter:allow(key)
  local client, err = redis:new()
  if not client then
    return nil, "连不上：" .. err
  end
  local count = client:incr(self.prefix .. key)
  for _, name in ipairs({ "a", 'b' }) do
    print(string.format("%s\t%d", name, floor(count / 2)))
  end
  while count > 1e3 do
    count = count - 0x10
  end
  return count <= self.max, #key ~= 0 and self.max - count
end

return Limiter
