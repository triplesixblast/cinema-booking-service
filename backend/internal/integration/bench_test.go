//go:build integration

package integration

import (
	"fmt"
	"sync/atomic"
	"testing"
	"time"

	"github.com/shopspring/decimal"

	"github.com/triplesixblast/cinema-booking-service/backend/internal/domain"
	"github.com/triplesixblast/cinema-booking-service/backend/internal/storage/redis"
)

// скрипт не проверяет сеансы и клиентов по базе, поэтому id выдуманные,
// с запасом выше тех, что выдаёт база в тестах
var benchIDs atomic.Int32

func benchID() int32 { return 1_000_000 + benchIDs.Add(1) }

func benchCart(sessionID, firstSeat, size int32) domain.Cart {
	cart := domain.Cart{SessionID: sessionID}
	for i := range size {
		cart.Seats = append(cart.Seats, domain.CartSeat{SeatID: firstSeat + i, Price: decimal.NewFromInt(300)})
	}
	return cart
}

func BenchmarkLockSeats(b *testing.B) {
	locks := redis.NewSeatLocks(rdb)

	// каждая горутина продлевает свою корзину, за места никто не спорит
	for _, size := range []int32{1, 4, 8} {
		b.Run(fmt.Sprintf("cart=%d", size), func(b *testing.B) {
			sessionID := benchID()
			b.RunParallel(func(pb *testing.PB) {
				customerID := benchID()
				cart := benchCart(sessionID, customerID*10, size)
				for pb.Next() {
					out, err := locks.Lock(b.Context(), customerID, cart, time.Minute)
					if err != nil || len(out.Taken) > 0 {
						b.Errorf("lock: %v, taken %v", err, out.Taken)
						return
					}
				}
			})
		})
	}

	// все хотят одни и те же места: держит их первый, остальным скрипт сразу отказывает
	b.Run("contended", func(b *testing.B) {
		cart := benchCart(benchID(), 1, 4)
		b.RunParallel(func(pb *testing.PB) {
			customerID := benchID()
			for pb.Next() {
				if _, err := locks.Lock(b.Context(), customerID, cart, time.Minute); err != nil {
					b.Error(err)
					return
				}
			}
		})
	})
}
