-- сообщает зрителям сеанса, что блокировка места истекла
--
-- KEYS[1] seat_lock:{session}:{seat}, KEYS[2] session:{session}:sold,
-- KEYS[3] метка lock_expired:{session}:{seat}
-- ARGV[1] id места, ARGV[2] срок метки в миллисекундах, ARGV[3] канал, ARGV[4] событие
--
-- об истечении узнают все инстансы, событие отправляет тот, кто первым поставил метку.
-- место могли уже снова заблокировать или продать, тогда оно не свободно. проверка и
-- публикация идут одним скриптом, поэтому seat_locked новой блокировки придёт после нашего события
--
-- ответ: 1 — событие отправлено, 0 — нет

if redis.call('EXISTS', KEYS[1]) == 1 or redis.call('SISMEMBER', KEYS[2], ARGV[1]) == 1 then
  return 0
end
if not redis.call('SET', KEYS[3], 1, 'NX', 'PX', ARGV[2]) then
  return 0
end
redis.call('PUBLISH', ARGV[3], ARGV[4])
return 1
