package model

import "time"

type Outcome string

const (
	OutcomeOK           Outcome = "ok"
	OutcomeMissingGroup Outcome = "missing_group"
	OutcomeHTTPError    Outcome = "http_error"
	OutcomeParseError   Outcome = "parse_error"
	OutcomeTimeout      Outcome = "timeout"
)

func (o Outcome) Valid() bool {
	switch o {
	case OutcomeOK, OutcomeMissingGroup, OutcomeHTTPError, OutcomeParseError, OutcomeTimeout:
		return true
	default:
		return false
	}
}

func (o Outcome) SourceHealthy() bool {
	return o == OutcomeOK || o == OutcomeMissingGroup
}

type Count struct {
	LocationName string
	ServiceGroup string
	PeopleCount  int64
}

type Poll struct {
	ObservedAt time.Time
	Duration   time.Duration
	Outcome    Outcome
	HTTPStatus int
	RawJSON    []byte
	Error      string
	Counts     []Count
}
