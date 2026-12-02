package accounts

// Events and outcomes are closed sets. Observers never receive request data,
// credentials, account identifiers, addresses or arbitrary error strings.
type Event uint8

const (
	EventRegistration Event = iota
	EventLogin
	EventLogout
	EventPasswordChange
	EventRecovery
	EventCodeRotation
	EventUsernameChange
	EventSessionValidation
	EventSessionRevocation
	EventCleanup
	EventCount
)

func (e Event) String() string {
	names := [...]string{"registration", "login", "logout", "password_change", "recovery", "code_rotation", "username_change", "session_validation", "session_revocation", "cleanup"}
	if e >= EventCount {
		return ""
	}
	return names[e]
}

type Outcome uint8

const (
	OutcomeSuccess Outcome = iota
	OutcomeInvalid
	OutcomeUnauthorized
	OutcomeConflict
	OutcomeLimited
	OutcomeUnavailable
	OutcomeCount
)

func (o Outcome) String() string {
	names := [...]string{"success", "invalid", "unauthorized", "conflict", "rate_limited", "unavailable"}
	if o >= OutcomeCount {
		return ""
	}
	return names[o]
}

type Observer interface {
	ObserveAuth(Event, Outcome)
}

func WithObserver(observer Observer) Option {
	return func(s *Service) { s.observer = observer }
}

func (s *Service) observe(event Event, outcome Outcome) {
	if s.observer != nil {
		s.observer.ObserveAuth(event, outcome)
	}
}
