package identity

import (
	"context"
	"errors"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"agenthub/internal/infra/interfaces"
	"agenthub/internal/shared/fault"
)

type fakeUsers struct {
	byID map[string]interfaces.UserRecord
	err  error
}

func (f *fakeUsers) Create(_ context.Context, u interfaces.UserRecord) error {
	for _, old := range f.byID {
		if old.Username == u.Username {
			return interfaces.ErrUsernameTaken
		}
	}
	f.byID[u.ID] = u
	return f.err
}

func (f *fakeUsers) FindByID(_ context.Context, id string) (interfaces.UserRecord, error) {
	if u, ok := f.byID[id]; ok {
		return u, f.err
	}
	return interfaces.UserRecord{}, fault.NotFound("用户不存在")
}

func (f *fakeUsers) FindByLogin(_ context.Context, login string) (interfaces.UserRecord, error) {
	if f.err != nil {
		return interfaces.UserRecord{}, f.err
	}
	for _, u := range f.byID {
		if u.Username == login || u.Email == login {
			return u, nil
		}
	}
	return interfaces.UserRecord{}, fault.NotFound("用户不存在")
}

type fakeSessions map[string]interfaces.SessionRecord

func (f fakeSessions) Create(_ context.Context, s interfaces.SessionRecord) error {
	f[s.TokenHash] = s
	return nil
}

func (f fakeSessions) Find(_ context.Context, hash string) (interfaces.SessionRecord, error) {
	if s, ok := f[hash]; ok {
		return s, nil
	}
	return interfaces.SessionRecord{}, fault.NotFound("用户不存在")
}

func (f fakeSessions) Delete(_ context.Context, hash string) error {
	delete(f, hash)
	return nil
}

type fakeHasher struct{ verified int }

func (*fakeHasher) Hash(p string) (string, error) { return "h:" + p, nil }
func (h *fakeHasher) Verify(p, hash string) (bool, error) {
	h.verified++
	return hash == "h:"+p, nil
}

type sequence struct{ n int }

func (s *sequence) New() (string, error)       { s.n++; return "token-" + strconv.Itoa(s.n), nil }
func (s *sequence) NewID() string              { s.n++; return "id-" + strconv.Itoa(s.n) }
func (s *sequence) Digest(token string) string { return "digest:" + token }

type fixture struct {
	service  *Service
	users    *fakeUsers
	sessions fakeSessions
	hasher   *fakeHasher
	now      time.Time
}

func newFixture(t *testing.T) *fixture {
	t.Helper()
	f := &fixture{
		users: &fakeUsers{byID: map[string]interfaces.UserRecord{}}, sessions: fakeSessions{},
		hasher: &fakeHasher{}, now: time.Unix(1_800_000_000, 0),
	}
	seq := &sequence{}
	service, err := NewService(Deps{
		Users: f.users, Sessions: f.sessions, Hasher: f.hasher, Tokens: seq, IDs: seq,
		Now: func() time.Time { return f.now }, TTL: time.Hour,
	})
	require.NoError(t, err)
	f.service = service
	return f
}

func alice() Registration {
	return Registration{Username: " alice ", Email: "Alice@Example.com", Password: "secret1"}
}

func TestRegisterNormalizesAndLogsIn(t *testing.T) {
	f := newFixture(t)
	login, err := f.service.Register(t.Context(), alice())
	require.NoError(t, err)
	assert.Equal(t, "alice", login.User.View().Username)
	assert.Equal(t, "alice", login.User.View().DisplayName)
	assert.Equal(t, "alice@example.com", login.User.View().Email)
	assert.NotContains(t, f.sessions, login.Token, "只保存令牌摘要")

	user, err := f.service.Authenticate(t.Context(), login.Token)
	require.NoError(t, err)
	assert.Equal(t, login.User.ID(), user.ID())
}

func TestRegisterValidation(t *testing.T) {
	cases := map[string]func(*Registration){
		"用户名":     func(r *Registration) { r.Username = "a" },
		"用户名不能包含": func(r *Registration) { r.Username = "a@b" },
		"邮箱":      func(r *Registration) { r.Email = "none" },
		"密码至少":    func(r *Registration) { r.Password = "12345" },
		"密码过长":    func(r *Registration) { r.Password = strings.Repeat("x", maxPassword+1) },
	}
	for want, change := range cases {
		in := alice()
		change(&in)
		_, err := newFixture(t).service.Register(t.Context(), in)
		require.True(t, fault.Is(err, fault.KindInvalid))
		assert.Contains(t, fault.MessageOf(err), want)
	}
}

func TestLogin(t *testing.T) {
	f := newFixture(t)
	_, err := f.service.Register(t.Context(), alice())
	require.NoError(t, err)

	_, err = f.service.Login(t.Context(), "alice", "secret1")
	require.NoError(t, err)
	_, err = f.service.Login(t.Context(), "alice", "wrong")
	require.ErrorIs(t, err, ErrInvalidCredentials)

	before := f.hasher.verified
	_, err = f.service.Login(t.Context(), "nobody", "wrong")
	require.ErrorIs(t, err, ErrInvalidCredentials)
	assert.Equal(t, before+1, f.hasher.verified, "用户不存在时也要计算一次哈希")
}

func TestLoginKeepsStorageErrors(t *testing.T) {
	f := newFixture(t)
	f.users.err = errors.New("db down")
	_, err := f.service.Login(t.Context(), "alice", "secret1")
	require.ErrorIs(t, err, f.users.err)
	assert.NotErrorIs(t, err, ErrInvalidCredentials)
}

func TestSessionEnds(t *testing.T) {
	f := newFixture(t)
	login, err := f.service.Register(t.Context(), alice())
	require.NoError(t, err)

	start := f.now
	f.now = start.Add(time.Hour)
	_, err = f.service.Authenticate(t.Context(), login.Token)
	require.ErrorIs(t, err, ErrSessionInvalid, "到期")

	f.now = start
	require.NoError(t, f.service.Logout(t.Context(), login.Token))
	_, err = f.service.Authenticate(t.Context(), login.Token)
	require.ErrorIs(t, err, ErrSessionInvalid, "退出")
}
