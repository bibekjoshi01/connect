package accounts

import "net/http"

func requestEvent(r *http.Request) (Event, bool) {
	switch r.URL.Path {
	case "/v1/accounts":
		return EventRegistration, true
	case "/v1/sessions":
		return EventLogin, true
	case "/v1/sessions/current":
		return EventLogout, true
	case "/v1/me/password":
		return EventPasswordChange, true
	case "/v1/recovery":
		return EventRecovery, true
	case "/v1/me/recovery-codes":
		return EventCodeRotation, true
	case "/v1/me":
		if r.Method == http.MethodGet {
			return EventSessionValidation, true
		}
		return EventUsernameChange, true
	default:
		return 0, false
	}
}

type observedResponse struct {
	http.ResponseWriter
	status int
}

func (w *observedResponse) WriteHeader(status int) {
	if w.status == 0 {
		w.status = status
		w.ResponseWriter.WriteHeader(status)
	}
}

func (w *observedResponse) Write(body []byte) (int, error) {
	if w.status == 0 {
		w.WriteHeader(http.StatusOK)
	}
	return w.ResponseWriter.Write(body)
}

func (w *observedResponse) Unwrap() http.ResponseWriter { return w.ResponseWriter }

func (s *Service) observeResponse(event Event, status int) {
	outcome := OutcomeUnavailable
	switch {
	case status >= 200 && status < 300:
		outcome = OutcomeSuccess
	case status == http.StatusUnauthorized:
		outcome = OutcomeUnauthorized
	case status == http.StatusConflict:
		outcome = OutcomeConflict
	case status == http.StatusTooManyRequests:
		outcome = OutcomeLimited
	case status >= 400 && status < 500:
		outcome = OutcomeInvalid
	}
	s.observe(event, outcome)
	if outcome == OutcomeSuccess && (event == EventLogin || event == EventLogout || event == EventPasswordChange || event == EventRecovery) {
		// Count successful revocation operations, not an invented number of devices.
		s.observe(EventSessionRevocation, OutcomeSuccess)
	}
}
