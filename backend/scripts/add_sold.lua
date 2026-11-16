-- добавляет проданные места, только если множество уже в кэше: иначе в нём
-- были бы одни новые места, и схема зала показала бы остальные проданные свободными
--
-- KEYS[1] session:{id}:sold, ARGV — id мест

if redis.call('EXISTS', KEYS[1]) == 0 then
  return 0
end
return redis.call('SADD', KEYS[1], unpack(ARGV))
