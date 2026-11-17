package scripts

import _ "embed"

var (
	//go:embed lock_seats.lua
	lockSeats string
	//go:embed release_seats.lua
	releaseSeats string
	//go:embed add_sold.lua
	addSold string
	//go:embed publish_expired.lua
	publishExpired string
)

func LockSeats() string { return lockSeats }

func ReleaseSeats() string { return releaseSeats }

func AddSold() string { return addSold }

func PublishExpired() string { return publishExpired }
