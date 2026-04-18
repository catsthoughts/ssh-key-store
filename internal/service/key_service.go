package service

import (
	"context"
	"encoding/base64"
	"errors"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/yourorg/ssh-key-store/internal/domain"
	"github.com/yourorg/ssh-key-store/internal/repository"
	"go.uber.org/zap"
	"golang.org/x/crypto/ssh"
)

// maxPublicKeyLen caps the raw `public_key` string we accept in AddKey.
// OpenSSH keys are typically < 4 KB; we leave headroom for long comments.
const maxPublicKeyLen = 16 * 1024

// canonicalizeAuthorizedKey parses an authorized_keys line and re-emits it as
// `<type> <base64> <comment>` WITHOUT any options/command/cert-authority prefix.
//
// This is a defense against operational RCE: if a user submits
// `command="rm -rf /" ssh-rsa AAAA... me@host`, ssh.ParseAuthorizedKey would
// happily parse it, and we would later render that verbatim into a server's
// authorized_keys file. By canonicalizing, any such options are discarded.
//
// Certificate keys (`ssh-rsa-cert-v01@openssh.com` etc.) are rejected outright:
// this service stores plain public keys, not user certs.
func canonicalizeAuthorizedKey(raw string) (string, error) {
	pub, comment, options, _, err := ssh.ParseAuthorizedKey([]byte(raw))
	if err != nil {
		return "", err
	}
	if len(options) > 0 {
		// Reject rather than silently strip, so callers notice the change.
		return "", errors.New("ssh key options are not allowed")
	}
	keyType := pub.Type()
	if strings.Contains(keyType, "cert-v01@openssh.com") {
		return "", errors.New("ssh certificates are not supported, upload a plain public key")
	}
	encoded := base64.StdEncoding.EncodeToString(pub.Marshal())
	// Sanitize comment: single line, trimmed, bounded length.
	comment = strings.TrimSpace(comment)
	comment = strings.ReplaceAll(comment, "\n", " ")
	comment = strings.ReplaceAll(comment, "\r", " ")
	if len(comment) > 255 {
		comment = comment[:255]
	}
	out := keyType + " " + encoded
	if comment != "" {
		out += " " + comment
	}
	return out, nil
}

// KeyService handles business logic for SSH keys
type KeyService struct {
	keyRepo     repository.KeyRepository
	contourRepo repository.ContourRepository
	logger      *zap.Logger
}

func NewKeyService(keyRepo repository.KeyRepository, contourRepo repository.ContourRepository, logger *zap.Logger) *KeyService {
	if logger == nil {
		logger = zap.NewNop()
	}
	return &KeyService{
		keyRepo:     keyRepo,
		contourRepo: contourRepo,
		logger:      logger,
	}
}

// AddKey adds a new SSH public key for a user in a contour
func (s *KeyService) AddKey(ctx context.Context, contourID uuid.UUID, userID, username, publicKey, keyName string) (*domain.Key, error) {
	log := s.logger.With(
		zap.String("action", "AddKey"),
		zap.String("contour_id", contourID.String()),
		zap.String("user_id", userID),
		zap.String("username", username),
	)

	// Validate contour exists
	contour, err := s.contourRepo.GetByID(ctx, contourID)
	if err != nil {
		log.Warn("contour lookup failed", zap.Error(err))
		if errors.Is(err, domain.ErrNotFound) {
			return nil, domain.ErrInvalidContour
		}
		// real infrastructure error (DB down, etc.) — propagate for 500
		return nil, err
	}
	if !contour.IsActive {
		log.Warn("contour is inactive")
		return nil, domain.ErrInvalidContour
	}

	// Bound the input before we touch the parser. 16 KB is ~4x the size of a
	// real-world SSH public key, and this avoids pathological inputs.
	if len(publicKey) == 0 || len(publicKey) > maxPublicKeyLen {
		log.Warn("ssh key rejected: invalid length", zap.Int("len", len(publicKey)))
		return nil, domain.ErrInvalidKey
	}

	// Parse + canonicalize: drops any `command=`/`cert-authority`/etc options
	// and rejects SSH certificates, leaving only `<type> <base64> <comment>`.
	canonical, parseErr := canonicalizeAuthorizedKey(publicKey)
	if parseErr != nil {
		log.Warn("ssh key parse/canonicalize failed", zap.Error(parseErr))
		return nil, domain.ErrInvalidKey
	}
	publicKey = canonical

	// Compute fingerprint (SHA256 base64)
	fingerprint := s.computeFingerprint(publicKey)
	if fingerprint == "" {
		log.Warn("ssh key fingerprint computation returned empty")
		return nil, domain.ErrInvalidKey
	}
	log = log.With(zap.String("fingerprint", fingerprint))

	// Check for duplicate
	exists, err := s.keyRepo.ExistsByFingerprint(ctx, contourID, fingerprint)
	if err != nil {
		log.Error("ExistsByFingerprint failed", zap.Error(err))
		return nil, err
	}
	if exists {
		log.Info("duplicate fingerprint in contour")
		return nil, domain.ErrKeyAlreadyExists
	}

	key := &domain.Key{
		ID:          uuid.New(),
		ContourID:   contourID,
		UserID:      userID,
		Username:    username,
		PublicKey:   publicKey,
		Name:        keyName,
		Fingerprint: fingerprint,
		CreatedAt:   time.Now(),
	}

	if err := s.keyRepo.Create(ctx, key); err != nil {
		log.Error("keyRepo.Create failed", zap.Error(err), zap.String("key_id", key.ID.String()))
		return nil, err
	}

	log.Info("key added", zap.String("key_id", key.ID.String()))
	return key, nil
}

// GetUserKeys returns all keys for a user across all contours (or specific contour)
func (s *KeyService) GetUserKeys(ctx context.Context, userID string, contourID *uuid.UUID) ([]domain.Key, error) {
	if contourID != nil {
		return s.keyRepo.ListByContourAndUser(ctx, *contourID, userID)
	}
	return s.keyRepo.ListByUser(ctx, userID)
}

// GetKeysByUsername returns all keys belonging to a given username, optionally filtered by contour.
// This is a public lookup (no admin gate): keys are considered non-secret (public keys only).
func (s *KeyService) GetKeysByUsername(ctx context.Context, username string, contourID *uuid.UUID) ([]domain.Key, error) {
	if contourID != nil {
		return s.keyRepo.ListByContourAndUsername(ctx, *contourID, username)
	}
	return s.keyRepo.ListByUsername(ctx, username)
}

// GetContourKeys returns all keys in a contour (export endpoint)
func (s *KeyService) GetContourKeys(ctx context.Context, contourID uuid.UUID) ([]domain.Key, error) {
	return s.keyRepo.ListByContour(ctx, contourID)
}

// DeleteKey removes a key by ID (only owner or admin).
// If contourID is non-nil, the key must belong to that contour — this ensures
// the URL path reflects the resource being acted upon and prevents path spoofing.
func (s *KeyService) DeleteKey(ctx context.Context, keyID uuid.UUID, contourID *uuid.UUID, userID string, isAdmin bool) error {
	key, err := s.keyRepo.GetByID(ctx, keyID)
	if err != nil {
		return domain.ErrNotFound
	}

	// Enforce that the key actually lives under the requested contour.
	// We return ErrNotFound rather than ErrUnauthorized to avoid leaking
	// existence of keys in other contours.
	if contourID != nil && key.ContourID != *contourID {
		return domain.ErrNotFound
	}

	// Admin can delete any key, user can delete only own
	if !isAdmin && key.UserID != userID {
		return domain.ErrUnauthorized
	}

	return s.keyRepo.Delete(ctx, keyID)
}

// computeFingerprint calculates SHA256 fingerprint of SSH public key
func (s *KeyService) computeFingerprint(publicKey string) string {
	pk, _, _, _, err := ssh.ParseAuthorizedKey([]byte(publicKey))
	if err != nil {
		return ""
	}
	fp := ssh.FingerprintSHA256(pk)
	return fp
}

// ContourService handles business logic for contours
type ContourService struct {
	contourRepo repository.ContourRepository
}

func NewContourService(contourRepo repository.ContourRepository) *ContourService {
	return &ContourService{contourRepo: contourRepo}
}

func (s *ContourService) CreateContour(ctx context.Context, name, description, createdBy string) (*domain.Contour, error) {
	// Check if contour with same name exists
	_, err := s.contourRepo.GetByName(ctx, name)
	if err == nil {
		return nil, domain.ErrAlreadyExists
	}
	if !errors.Is(err, domain.ErrNotFound) {
		return nil, err
	}

	contour := &domain.Contour{
		ID:          uuid.New(),
		Name:        name,
		Description: description,
		CreatedBy:   createdBy,
		IsActive:    true,
		CreatedAt:   time.Now(),
	}

	if err := s.contourRepo.Create(ctx, contour); err != nil {
		return nil, err
	}

	return contour, nil
}

func (s *ContourService) GetContour(ctx context.Context, id uuid.UUID) (*domain.Contour, error) {
	return s.contourRepo.GetByID(ctx, id)
}

func (s *ContourService) ListContours(ctx context.Context) ([]domain.Contour, error) {
	return s.contourRepo.List(ctx)
}

func (s *ContourService) UpdateContour(ctx context.Context, contour *domain.Contour) error {
	// Ensure contour exists
	existing, err := s.contourRepo.GetByID(ctx, contour.ID)
	if err != nil {
		return domain.ErrNotFound
	}
	if !existing.IsActive && contour.IsActive {
		// Can reactivate
	}
	contour.UpdatedAt = time.Now()
	return s.contourRepo.Update(ctx, contour)
}

func (s *ContourService) DeleteContour(ctx context.Context, id uuid.UUID) error {
	// Cascade delete keys via DB foreign key ON DELETE CASCADE
	return s.contourRepo.Delete(ctx, id)
}
