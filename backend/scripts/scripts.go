package scripts

import _ "embed"

var (
	//go:embed lock_seats.lua
	LockSeats string
	//go:embed release_seats.lua
	ReleaseSeats string
	//go:embed add_sold.lua
	AddSold string
	//go:embed publish_expired.lua
	PublishExpired string
)
