package load

type Status string

const (
	Minimum Status = "minimum"
	Low     Status = "low"
	Medium  Status = "medium"
	High    Status = "high"
	Extreme Status = "extreme"
)

var messages = map[Status]string{
	Minimum: "Service is operating at minimum capacity.",
	Low:     "Service is operating at low capacity.",
	Medium:  "Service is operating at medium capacity.",
	High:    "Service is operating at high capacity.",
	Extreme: "Service is at full capacity. Requests are being queued.",
}

func DetermineStatus(percentage int) Status {
	switch {
	case percentage == 0:
		return Minimum
	case percentage <= 30:
		return Low
	case percentage <= 70:
		return Medium
	case percentage < 100:
		return High
	default:
		return Extreme
	}
}
