-- снимает блокировки клиента на сеансе и очищает корзину. чужие блокировки не трогает
--
-- KEYS[1] корзина checkout:{customer}
-- ARGV[1] владелец customer:{id}, ARGV[2] сеанс
--
-- ответ: освобождённые места. если корзина от другого сеанса, ничего не меняется

local owner, session = ARGV[1], ARGV[2]
if redis.call('HGET', KEYS[1], 'session') ~= session then
  return {}
end

local released = {}
for _, seat in ipairs(redis.call('HKEYS', KEYS[1])) do
  if seat ~= 'session' then
    local key = 'seat_lock:' .. session .. ':' .. seat
    if redis.call('GET', key) == owner then
      redis.call('DEL', key)
      released[#released + 1] = seat
    end
  end
end
redis.call('DEL', KEYS[1])

return released
