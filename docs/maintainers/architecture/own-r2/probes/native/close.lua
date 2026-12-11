local log = {}
local function handle(name, fail)
  return setmetatable({}, {__close = function(_, cause)
    log[#log + 1] = name .. "/" .. tostring(cause)
    if fail then error("close failed", 0) end
  end})
end

local ok, err = pcall(function()
  local first <close> = handle("first")
  local second <close> = handle("second", true)
  error("body failed", 0)
end)
assert(not ok and err == "close failed")
assert(table.concat(log, ",") == "second/body failed,first/close failed")

local function suspended()
  local stalled <close> = handle("suspended")
  coroutine.yield()
end
local co = coroutine.create(suspended)
assert(coroutine.resume(co))
assert(#log == 2)
assert(coroutine.close(co))
assert(log[3] == "suspended/nil")

co = coroutine.create(suspended)
assert(coroutine.resume(co))
co = nil
collectgarbage("collect")
collectgarbage("collect")
assert(#log == 3)
print(table.concat(log, ","))
