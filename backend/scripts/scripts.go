package scripts

import _ "embed"

var (
	//go:embed lock_seats.lua
	lockSeats string
	//go:embed release_seats.lua
	releaseSeats string
)

func LockSeats() string { return lockSeats }

func ReleaseSeats() string { return releaseSeats }
