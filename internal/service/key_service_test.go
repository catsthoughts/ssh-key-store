package service

import (
	"context"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/yourorg/ssh-key-store/internal/domain"
)

// storedKey lets GetByID return a specific ContourID/UserID so we can test
// authorization paths in DeleteKey.
type mockKeyRepo struct {
	stored *domain.Key
}

func (m *mockKeyRepo) Create(ctx context.Context, key *domain.Key) error { return nil }
func (m *mockKeyRepo) GetByID(ctx context.Context, id uuid.UUID) (*domain.Key, error) {
	if m.stored != nil {
		k := *m.stored
		k.ID = id
		return &k, nil
	}
	return &domain.Key{
		ID:          id,
		PublicKey:   "ssh-rsa AAAAB3NzaC1yc2E...",
		Fingerprint: "SHA256:abcd1234",
	}, nil
}
func (m *mockKeyRepo) ListByContour(ctx context.Context, contourID uuid.UUID) ([]domain.Key, error) {
	return nil, nil
}
func (m *mockKeyRepo) ListByUser(ctx context.Context, userID string) ([]domain.Key, error) {
	return nil, nil
}
func (m *mockKeyRepo) ListByContourAndUser(ctx context.Context, contourID uuid.UUID, userID string) ([]domain.Key, error) {
	return nil, nil
}
func (m *mockKeyRepo) ListByUsername(ctx context.Context, username string) ([]domain.Key, error) {
	return nil, nil
}
func (m *mockKeyRepo) ListByContourAndUsername(ctx context.Context, contourID uuid.UUID, username string) ([]domain.Key, error) {
	return nil, nil
}
func (m *mockKeyRepo) Delete(ctx context.Context, id uuid.UUID) error                 { return nil }
func (m *mockKeyRepo) DeleteByContour(ctx context.Context, contourID uuid.UUID) error { return nil }
func (m *mockKeyRepo) DeleteByUser(ctx context.Context, userID string) error          { return nil }
func (m *mockKeyRepo) ExistsByFingerprint(ctx context.Context, contourID uuid.UUID, fingerprint string) (bool, error) {
	return false, nil
}

var validContourID uuid.UUID

func init() {
	validContourID = uuid.New()
}

type mockContourRepo struct {
	returnError bool
}

func (m *mockContourRepo) Create(ctx context.Context, contour *domain.Contour) error { return nil }
func (m *mockContourRepo) GetByID(ctx context.Context, id uuid.UUID) (*domain.Contour, error) {
	if m.returnError {
		return nil, domain.ErrNotFound
	}
	return &domain.Contour{
		ID:        validContourID,
		Name:      "test",
		IsActive:  true,
		CreatedBy: "admin",
	}, nil
}
func (m *mockContourRepo) GetByName(ctx context.Context, name string) (*domain.Contour, error) {
	return nil, nil
}
func (m *mockContourRepo) List(ctx context.Context) ([]domain.Contour, error)        { return nil, nil }
func (m *mockContourRepo) Update(ctx context.Context, contour *domain.Contour) error { return nil }
func (m *mockContourRepo) Delete(ctx context.Context, id uuid.UUID) error            { return nil }

func TestAddKey_Success(t *testing.T) {
	ctx := context.Background()
	keyRepo := &mockKeyRepo{}
	contourRepo := &mockContourRepo{returnError: false}
	svc := NewKeyService(keyRepo, contourRepo, nil)

	contourID := validContourID
	userID := "user-123"
	username := "john.doe"
	publicKey := "ssh-rsa AAAAB3NzaC1yc2EAAAADAQABAAABAQDvy5CJs8ofnArpfjcJIXC3VwXYnomNWTZUc9m5J3129OkxXEWcjp5Y/6I1vE5NWChr6tDonaaeZrNlEQ6yFv21CXm2xBULomtTqtcjMvvwHpOwlaxnR/NI/6bNNCOId3nynXlBOObD0sOxduI6wWlgjvwzQhmFBYkelAOsWjx7jVVcQOvLy5Qmnzn8DI65+ZRRQK9z47wAtHcl1O+bZiZiWRvZmiq03mSTY33f8OzocVls+mVaanCbFSWd/MiClT44uCeHcUPINH4AWH++hqTu6vQ3GC1lDOf95Lz5eAZD9ZZTkv33fA13wsEFgj4UsVDf7yMfvFM6O87SxwGcSxKd test@example.com"
	keyName := "my-laptop"

	key, err := svc.AddKey(ctx, contourID, userID, username, publicKey, keyName)
	if err != nil {
		t.Fatalf("AddKey returned error: %v", err)
	}
	if key == nil {
		t.Fatal("key is nil")
	}
	if key.Fingerprint == "" {
		t.Error("fingerprint should not be empty")
	}
}

func TestAddKey_InvalidContour(t *testing.T) {
	ctx := context.Background()
	keyRepo := &mockKeyRepo{}
	contourRepo := &mockContourRepo{returnError: true}
	svc := NewKeyService(keyRepo, contourRepo, nil)

	contourID := uuid.New()
	userID := "user-123"
	username := "john.doe"
	publicKey := "ssh-rsa AAAAB3NzaC1yc2EAAAADAQABAAABAQDvy5CJs8ofnArpfjcJIXC3VwXYnomNWTZUc9m5J3129OkxXEWcjp5Y/6I1vE5NWChr6tDonaaeZrNlEQ6yFv21CXm2xBULomtTqtcjMvvwHpOwlaxnR/NI/6bNNCOId3nynXlBOObD0sOxduI6wWlgjvwzQhmFBYkelAOsWjx7jVVcQOvLy5Qmnzn8DI65+ZRRQK9z47wAtHcl1O+bZiZiWRvZmiq03mSTY33f8OzocVls+mVaanCbFSWd/MiClT44uCeHcUPINH4AWH++hqTu6vQ3GC1lDOf95Lz5eAZD9ZZTkv33fA13wsEFgj4UsVDf7yMfvFM6O87SxwGcSxKd test@example.com"
	keyName := "my-laptop"

	key, err := svc.AddKey(ctx, contourID, userID, username, publicKey, keyName)
	if err != domain.ErrInvalidContour {
		t.Fatalf("expected ErrInvalidContour, got %v", err)
	}
	if key != nil {
		t.Error("expected nil key")
	}
}

const validTestKey = "ssh-rsa AAAAB3NzaC1yc2EAAAADAQABAAABAQDvy5CJs8ofnArpfjcJIXC3VwXYnomNWTZUc9m5J3129OkxXEWcjp5Y/6I1vE5NWChr6tDonaaeZrNlEQ6yFv21CXm2xBULomtTqtcjMvvwHpOwlaxnR/NI/6bNNCOId3nynXlBOObD0sOxduI6wWlgjvwzQhmFBYkelAOsWjx7jVVcQOvLy5Qmnzn8DI65+ZRRQK9z47wAtHcl1O+bZiZiWRvZmiq03mSTY33f8OzocVls+mVaanCbFSWd/MiClT44uCeHcUPINH4AWH++hqTu6vQ3GC1lDOf95Lz5eAZD9ZZTkv33fA13wsEFgj4UsVDf7yMfvFM6O87SxwGcSxKd test@example.com"

// AddKey must reject keys carrying authorized_keys options (`command=`,
// `cert-authority`, etc.). Otherwise, those options would be written verbatim
// into server authorized_keys and act as RCE primitives.
func TestAddKey_RejectsOptions(t *testing.T) {
	ctx := context.Background()
	svc := NewKeyService(&mockKeyRepo{}, &mockContourRepo{}, nil)

	keyWithCommand := `command="rm -rf /" ` + validTestKey
	_, err := svc.AddKey(ctx, validContourID, "u", "u", keyWithCommand, "x")
	if err != domain.ErrInvalidKey {
		t.Fatalf("expected ErrInvalidKey for key with command= option, got %v", err)
	}
}

// Canonicalization must strip comments that contain newlines and clip long ones.
// The real goal is to confirm we don't re-emit attacker-controlled bytes verbatim.
func TestCanonicalizeAuthorizedKey_SanitizesComment(t *testing.T) {
	input := validTestKey + "\ninjected"
	// The parser already stops at newline, so the canonical form should equal
	// the parser's view: no injected bytes, and output is a single line.
	out, err := canonicalizeAuthorizedKey(input)
	if err != nil {
		t.Fatalf("canonicalize: %v", err)
	}
	if strings.Contains(out, "\n") || strings.Contains(out, "injected") {
		t.Fatalf("canonical form contained injected content: %q", out)
	}
}

// Oversized input must be rejected before any parsing.
func TestAddKey_RejectsOversizedInput(t *testing.T) {
	ctx := context.Background()
	svc := NewKeyService(&mockKeyRepo{}, &mockContourRepo{}, nil)

	huge := strings.Repeat("A", maxPublicKeyLen+1)
	_, err := svc.AddKey(ctx, validContourID, "u", "u", huge, "x")
	if err != domain.ErrInvalidKey {
		t.Fatalf("expected ErrInvalidKey for oversized input, got %v", err)
	}
}

// DeleteKey must refuse to delete when the caller points at the wrong contour.
// This prevents path spoofing where the URL contour differs from the key's
// actual contour.
func TestDeleteKey_WrongContour(t *testing.T) {
	ctx := context.Background()
	ownerID := "user-owner"
	keyID := uuid.New()
	trueContour := uuid.New()
	otherContour := uuid.New()

	repo := &mockKeyRepo{stored: &domain.Key{
		ID:        keyID,
		ContourID: trueContour,
		UserID:    ownerID,
	}}
	svc := NewKeyService(repo, &mockContourRepo{}, nil)

	err := svc.DeleteKey(ctx, keyID, &otherContour, ownerID, false)
	if err != domain.ErrNotFound {
		t.Fatalf("expected ErrNotFound for wrong-contour delete, got %v", err)
	}
}

// DeleteKey must refuse to delete another user's key.
func TestDeleteKey_NotOwner(t *testing.T) {
	ctx := context.Background()
	ownerID := "user-owner"
	keyID := uuid.New()
	contour := uuid.New()

	repo := &mockKeyRepo{stored: &domain.Key{
		ID:        keyID,
		ContourID: contour,
		UserID:    ownerID,
	}}
	svc := NewKeyService(repo, &mockContourRepo{}, nil)

	err := svc.DeleteKey(ctx, keyID, &contour, "someone-else", false)
	if err != domain.ErrUnauthorized {
		t.Fatalf("expected ErrUnauthorized for non-owner delete, got %v", err)
	}
}

// Admins can delete any key regardless of ownership.
func TestDeleteKey_AdminBypassesOwnership(t *testing.T) {
	ctx := context.Background()
	keyID := uuid.New()
	contour := uuid.New()

	repo := &mockKeyRepo{stored: &domain.Key{
		ID:        keyID,
		ContourID: contour,
		UserID:    "someone-else",
	}}
	svc := NewKeyService(repo, &mockContourRepo{}, nil)

	if err := svc.DeleteKey(ctx, keyID, &contour, "admin", true); err != nil {
		t.Fatalf("admin delete should succeed, got %v", err)
	}
}
