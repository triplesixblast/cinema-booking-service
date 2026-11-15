-- блокировка мест на время оплаты: берутся все выбранные места или ни одного
--
-- KEYS[1]      корзина checkout:{customer}
-- KEYS[1 + i]  seat_lock:{session}:{seat} для i-го места
-- ARGV[1] владелец customer:{id}, ARGV[2] срок в миллисекундах, ARGV[3] сеанс,
-- ARGV[3 + i] id i-го места, ARGV[3 + n + i] его цена
--
-- корзина у клиента одна: места из прежней корзины, которых нет в новом наборе,
-- освобождаются. их ключи скрипт берёт из корзины сам, чтобы освобождение
-- и новая блокировка прошли одной операцией
--
-- ответ: {0, {занятые места}} — ничего не изменилось,
-- {1, прежний сеанс, {освобождённые места}, {новые места}} — места за клиентом

local owner, ttl, session = ARGV[1], ARGV[2], ARGV[3]
local n = #KEYS - 1

local taken, mine = {}, {}
for i = 1, n do
  local holder = redis.call('GET', KEYS[1 + i])
  if holder == owner then
    mine[i] = true
  elseif holder then
    taken[#taken + 1] = ARGV[3 + i]
  end
end
if #taken > 0 then
  return {0, taken}
end

local wanted = {}
for i = 1, n do
  wanted[ARGV[3 + i]] = true
end

local cart = redis.call('HGETALL', KEYS[1])
local old_session = '0'
for i = 1, #cart, 2 do
  if cart[i] == 'session' then
    old_session = cart[i + 1]
  end
end

local released = {}
for i = 1, #cart, 2 do
  local seat = cart[i]
  if seat ~= 'session' and (old_session ~= session or not wanted[seat]) then
    local key = 'seat_lock:' .. old_session .. ':' .. seat
    if redis.call('GET', key) == owner then
      redis.call('DEL', key)
      released[#released + 1] = seat
    end
  end
end

local locked = {}
local fields = {'session', session}
for i = 1, n do
  redis.call('SET', KEYS[1 + i], owner, 'PX', ttl)
  if not mine[i] then
    locked[#locked + 1] = ARGV[3 + i]
  end
  fields[#fields + 1] = ARGV[3 + i]
  fields[#fields + 1] = ARGV[3 + n + i]
end

redis.call('DEL', KEYS[1])
redis.call('HSET', KEYS[1], unpack(fields))
redis.call('PEXPIRE', KEYS[1], ttl)

return {1, old_session, released, locked}
