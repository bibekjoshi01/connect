package accounts

import "context"

// Push addresses are private device metadata, never session authority or public identifiers.
type PushTarget struct {
	Profile    Profile
	SessionTag [32]byte
	Address    string
}
type PushRepository interface {
	SetPushToken(context.Context, []byte, string) error
	DeletePushToken(context.Context, []byte) error
	PushTarget(context.Context, string) (PushTarget, error)
}

func ValidPushToken(value string) bool {
	if len(value) < 20 || len(value) > 4096 {
		return false
	}
	for _, c := range []byte(value) {
		if c < 33 || c > 126 {
			return false
		}
	}
	return true
}
func (s *Service) SetPushToken(ctx context.Context, token, address string) error {
	if !ValidPushToken(address) {
		return ErrInvalid
	}
	digest, err := Digest(token)
	if err != nil {
		return ErrUnauthorized
	}
	repo, ok := s.repo.(PushRepository)
	if !ok {
		return ErrUnavailable
	}
	return repo.SetPushToken(ctx, digest, address)
}
func (s *Service) DeletePushToken(ctx context.Context, token string) error {
	digest, err := Digest(token)
	if err != nil {
		return ErrUnauthorized
	}
	repo, ok := s.repo.(PushRepository)
	if !ok {
		return ErrUnavailable
	}
	return repo.DeletePushToken(ctx, digest)
}
