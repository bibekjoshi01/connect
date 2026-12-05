package signaling

import (
	"connect.local/api/src/accounts"
	"context"
	"github.com/google/uuid"
	"testing"
	"time"
)

type fakeWakeup struct {
	target accounts.PushTarget
	sent   chan wakeJob
}

func (f *fakeWakeup) PushTarget(context.Context, string) (accounts.PushTarget, error) {
	return f.target, nil
}
func (f *fakeWakeup) Send(_ context.Context, to accounts.PushTarget, id string, caller accounts.Profile, deadline time.Time, ended bool) error {
	f.sent <- wakeJob{target: to, id: id, caller: caller, deadline: deadline, ended: ended}
	return nil
}
func TestOfflinePushInviteAdoptedOnlyBySameSession(t *testing.T) {
	for _, same := range []bool{true, false} {
		t.Run(map[bool]string{true: "same", false: "replaced"}[same], func(t *testing.T) {
			s := New(nil, false)
			defer s.Close()
			now := time.Now()
			calleeToken := accounts.RandomValue()
			target := accounts.PushTarget{Profile: accounts.Profile{AccountID: uuid.NewString(), CIDN: "9876543210", Username: "bob"}, SessionTag: tokenTag(calleeToken), Address: "synthetic-push-address"}
			wake := &fakeWakeup{target: target, sent: make(chan wakeJob, 4)}
			s.SetWakeup(wake)
			a, _ := s.joinAuthenticated(accounts.Profile{CIDN: "0123456789", Username: "alice"}, tokenTag(accounts.RandomValue()), now)
			<-a.out
			s.prepareCallee(context.Background(), target.Profile.CIDN)
			s.command(a, Command{Type: "invite", RequestID: uuid.NewString(), ToCIDN: target.Profile.CIDN}, now)
			ringing := <-a.out
			<-a.out
			s.notifyWake(a)
			job := <-s.wakeJobs
			if job.id != ringing.Call.ID || job.ended {
				t.Fatal("missing bounded incoming push")
			}
			tag := target.SessionTag
			if !same {
				tag = tokenTag(accounts.RandomValue())
			}
			b, _ := s.joinAuthenticated(target.Profile, tag, now.Add(time.Second))
			<-b.out
			if same {
				event := <-b.out
				if event.Call == nil || event.Call.Direction != "incoming" {
					t.Fatal("missing adopted snapshot")
				}
			}
			if same {
				if b.callID != ringing.Call.ID || s.calls[b.callID].callee != b {
					t.Fatal("pending invite not adopted")
				}
			} else if s.calls[ringing.Call.ID].state != "ended" || b.callID != "" {
				t.Fatal("replacement session inherited old invite")
			}
		})
	}
}
