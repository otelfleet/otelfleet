package session

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"time"

	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/timestamppb"

	"github.com/otelfleet/otelfleet/pkg/api/auth/v1alpha1"
	"github.com/otelfleet/otelfleet/pkg/storage/object"
	"github.com/otelfleet/otelfleet/pkg/util/grpcutil"
)

var ErrNoSession = errors.New("no session")

type Store struct {
	users    object.KeyValue[*v1alpha1.User]
	sessions object.KeyValue[*v1alpha1.Session]
}

func NewStore(users object.KeyValue[*v1alpha1.User], sessions object.KeyValue[*v1alpha1.Session]) *Store {
	return &Store{users: users, sessions: sessions}
}

func (s *Store) Create(ctx context.Context, user *v1alpha1.User, idToken string, expiresAt time.Time) (string, error) {
	user = proto.CloneOf(user)
	user.Id = userID(user.GetIssuer(), user.GetSubject())
	if err := s.users.Put(ctx, user.GetId(), user); err != nil {
		return "", fmt.Errorf("saving user: %w", err)
	}
	raw := make([]byte, 32)
	if _, err := rand.Read(raw); err != nil {
		return "", fmt.Errorf("generating session token: %w", err)
	}
	token := base64.RawURLEncoding.EncodeToString(raw)
	session := &v1alpha1.Session{
		UserId:    user.GetId(),
		IdToken:   idToken,
		ExpiresAt: timestamppb.New(expiresAt),
	}
	if err := s.sessions.Put(ctx, sessionKey(token), session); err != nil {
		return "", fmt.Errorf("saving session: %w", err)
	}
	return token, nil
}

func (s *Store) Lookup(ctx context.Context, token string) (*v1alpha1.Session, error) {
	session, err := s.sessions.Get(ctx, sessionKey(token))
	if grpcutil.IsErrorNotFound(err) {
		return nil, ErrNoSession
	}
	if err != nil {
		return nil, fmt.Errorf("loading session: %w", err)
	}
	if !session.GetExpiresAt().AsTime().After(time.Now()) {
		return nil, ErrNoSession
	}
	return session, nil
}

func (s *Store) User(ctx context.Context, id string) (*v1alpha1.User, error) {
	return s.users.Get(ctx, id)
}

func (s *Store) Delete(ctx context.Context, token string) error {
	return s.sessions.Delete(ctx, sessionKey(token))
}

func sessionKey(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

func userID(issuer, subject string) string {
	sum := sha256.Sum256([]byte(issuer + "\x00" + subject))
	return hex.EncodeToString(sum[:])
}
