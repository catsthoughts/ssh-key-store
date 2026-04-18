package repository

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/yourorg/ssh-key-store/internal/domain"
	"go.uber.org/zap"
	"gorm.io/gorm"
)

const pgUniqueViolation = "23505"

// pgErrorFields extracts structured fields from a PG error for logging.
// Returns a single zap.Field with the nested object (or a no-op if err is not a PgError).
func pgErrorFields(err error) []zap.Field {
	var pgErr *pgconn.PgError
	if !errors.As(err, &pgErr) {
		return nil
	}
	return []zap.Field{
		zap.String("pg_code", pgErr.Code),
		zap.String("pg_message", pgErr.Message),
		zap.String("pg_detail", pgErr.Detail),
		zap.String("pg_constraint", pgErr.ConstraintName),
		zap.String("pg_table", pgErr.TableName),
		zap.String("pg_column", pgErr.ColumnName),
		zap.String("pg_schema", pgErr.SchemaName),
	}
}

type KeyRepository interface {
	Create(ctx context.Context, key *domain.Key) error
	GetByID(ctx context.Context, id uuid.UUID) (*domain.Key, error)
	ListByContour(ctx context.Context, contourID uuid.UUID) ([]domain.Key, error)
	ListByUser(ctx context.Context, userID string) ([]domain.Key, error)
	ListByContourAndUser(ctx context.Context, contourID uuid.UUID, userID string) ([]domain.Key, error)
	ListByUsername(ctx context.Context, username string) ([]domain.Key, error)
	ListByContourAndUsername(ctx context.Context, contourID uuid.UUID, username string) ([]domain.Key, error)
	Delete(ctx context.Context, id uuid.UUID) error
	DeleteByContour(ctx context.Context, contourID uuid.UUID) error
	DeleteByUser(ctx context.Context, userID string) error
	ExistsByFingerprint(ctx context.Context, contourID uuid.UUID, fingerprint string) (bool, error)
}

// ContourRepository defines operations for contours
type ContourRepository interface {
	Create(ctx context.Context, contour *domain.Contour) error
	GetByID(ctx context.Context, id uuid.UUID) (*domain.Contour, error)
	GetByName(ctx context.Context, name string) (*domain.Contour, error)
	List(ctx context.Context) ([]domain.Contour, error)
	Update(ctx context.Context, contour *domain.Contour) error
	Delete(ctx context.Context, id uuid.UUID) error
}

type keyRepository struct {
	db     *gorm.DB
	logger *zap.Logger
}

func NewKeyRepository(db *gorm.DB, logger *zap.Logger) KeyRepository {
	if logger == nil {
		logger = zap.NewNop()
	}
	return &keyRepository{db: db, logger: logger}
}

func (r *keyRepository) toDomain(m *KeyModel) *domain.Key {
	return &domain.Key{
		ID:          m.ID,
		ContourID:   m.ContourID,
		UserID:      m.UserID,
		Username:    m.Username,
		PublicKey:   m.PublicKey,
		Name:        m.Name,
		Fingerprint: m.Fingerprint,
		CreatedAt:   m.CreatedAt,
		UpdatedAt:   m.UpdatedAt,
	}
}

func (r *keyRepository) fromDomain(k *domain.Key) *KeyModel {
	return &KeyModel{
		ID:          k.ID,
		ContourID:   k.ContourID,
		UserID:      k.UserID,
		Username:    k.Username,
		PublicKey:   k.PublicKey,
		Name:        k.Name,
		Fingerprint: k.Fingerprint,
		CreatedAt:   k.CreatedAt,
		UpdatedAt:   k.UpdatedAt,
	}
}

func (r *keyRepository) Create(ctx context.Context, key *domain.Key) error {
	model := r.fromDomain(key)
	if err := r.db.WithContext(ctx).Create(model).Error; err != nil {
		fields := append(pgErrorFields(err),
			zap.String("key_id", key.ID.String()),
			zap.String("contour_id", key.ContourID.String()),
			zap.String("user_id", key.UserID),
			zap.String("fingerprint", key.Fingerprint),
			zap.Error(err),
		)
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == pgUniqueViolation {
			r.logger.Info("Create: unique violation → ErrKeyAlreadyExists", fields...)
			return domain.ErrKeyAlreadyExists
		}
		r.logger.Error("Create: db insert failed", fields...)
		return err
	}
	return nil
}

func (r *keyRepository) GetByID(ctx context.Context, id uuid.UUID) (*domain.Key, error) {
	var model KeyModel
	err := r.db.WithContext(ctx).First(&model, "id = ?", id).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, domain.ErrNotFound
		}
		return nil, err
	}
	return r.toDomain(&model), nil
}

func (r *keyRepository) ListByContour(ctx context.Context, contourID uuid.UUID) ([]domain.Key, error) {
	var models []KeyModel
	err := r.db.WithContext(ctx).Where("contour_id = ?", contourID).Find(&models).Error
	if err != nil {
		return nil, err
	}
	keys := make([]domain.Key, len(models))
	for i, m := range models {
		keys[i] = *r.toDomain(&m)
	}
	return keys, nil
}

func (r *keyRepository) ListByUser(ctx context.Context, userID string) ([]domain.Key, error) {
	var models []KeyModel
	err := r.db.WithContext(ctx).Where("user_id = ?", userID).Find(&models).Error
	if err != nil {
		return nil, err
	}
	keys := make([]domain.Key, len(models))
	for i, m := range models {
		keys[i] = *r.toDomain(&m)
	}
	return keys, nil
}

func (r *keyRepository) ListByContourAndUser(ctx context.Context, contourID uuid.UUID, userID string) ([]domain.Key, error) {
	var models []KeyModel
	err := r.db.WithContext(ctx).
		Where("contour_id = ? AND user_id = ?", contourID, userID).
		Find(&models).Error
	if err != nil {
		return nil, err
	}
	keys := make([]domain.Key, len(models))
	for i, m := range models {
		keys[i] = *r.toDomain(&m)
	}
	return keys, nil
}

func (r *keyRepository) ListByUsername(ctx context.Context, username string) ([]domain.Key, error) {
	var models []KeyModel
	err := r.db.WithContext(ctx).Where("username = ?", username).Find(&models).Error
	if err != nil {
		return nil, err
	}
	keys := make([]domain.Key, len(models))
	for i, m := range models {
		keys[i] = *r.toDomain(&m)
	}
	return keys, nil
}

func (r *keyRepository) ListByContourAndUsername(ctx context.Context, contourID uuid.UUID, username string) ([]domain.Key, error) {
	var models []KeyModel
	err := r.db.WithContext(ctx).
		Where("contour_id = ? AND username = ?", contourID, username).
		Find(&models).Error
	if err != nil {
		return nil, err
	}
	keys := make([]domain.Key, len(models))
	for i, m := range models {
		keys[i] = *r.toDomain(&m)
	}
	return keys, nil
}

func (r *keyRepository) Delete(ctx context.Context, id uuid.UUID) error {
	return r.db.WithContext(ctx).Delete(&KeyModel{}, "id = ?", id).Error
}

func (r *keyRepository) DeleteByContour(ctx context.Context, contourID uuid.UUID) error {
	return r.db.WithContext(ctx).Where("contour_id = ?", contourID).Delete(&KeyModel{}).Error
}

func (r *keyRepository) DeleteByUser(ctx context.Context, userID string) error {
	return r.db.WithContext(ctx).Where("user_id = ?", userID).Delete(&KeyModel{}).Error
}

func (r *keyRepository) ExistsByFingerprint(ctx context.Context, contourID uuid.UUID, fingerprint string) (bool, error) {
	var count int64
	err := r.db.WithContext(ctx).
		Model(&KeyModel{}).
		Where("contour_id = ? AND fingerprint = ?", contourID, fingerprint).
		Count(&count).Error
	if err != nil {
		fields := append(pgErrorFields(err),
			zap.String("contour_id", contourID.String()),
			zap.String("fingerprint", fingerprint),
			zap.Error(err),
		)
		r.logger.Error("ExistsByFingerprint: db count failed", fields...)
	}
	return count > 0, err
}

type contourRepository struct {
	db *gorm.DB
}

func NewContourRepository(db *gorm.DB) ContourRepository {
	return &contourRepository{db: db}
}

func (r *contourRepository) toDomain(m *ContourModel) *domain.Contour {
	return &domain.Contour{
		ID:          m.ID,
		Name:        m.Name,
		Description: m.Description,
		CreatedBy:   m.CreatedBy,
		IsActive:    m.IsActive,
		CreatedAt:   m.CreatedAt,
		UpdatedAt:   m.UpdatedAt,
	}
}

func (r *contourRepository) fromDomain(c *domain.Contour) *ContourModel {
	return &ContourModel{
		ID:          c.ID,
		Name:        c.Name,
		Description: c.Description,
		CreatedBy:   c.CreatedBy,
		IsActive:    c.IsActive,
		CreatedAt:   c.CreatedAt,
		UpdatedAt:   c.UpdatedAt,
	}
}

func (r *contourRepository) Create(ctx context.Context, contour *domain.Contour) error {
	model := r.fromDomain(contour)
	return r.db.WithContext(ctx).Create(model).Error
}

func (r *contourRepository) GetByID(ctx context.Context, id uuid.UUID) (*domain.Contour, error) {
	var model ContourModel
	err := r.db.WithContext(ctx).First(&model, "id = ?", id).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, domain.ErrNotFound
		}
		return nil, err
	}
	return r.toDomain(&model), nil
}

func (r *contourRepository) GetByName(ctx context.Context, name string) (*domain.Contour, error) {
	var model ContourModel
	err := r.db.WithContext(ctx).First(&model, "name = ?", name).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, domain.ErrNotFound
		}
		return nil, err
	}
	return r.toDomain(&model), nil
}

func (r *contourRepository) List(ctx context.Context) ([]domain.Contour, error) {
	var models []ContourModel
	err := r.db.WithContext(ctx).Find(&models).Error
	if err != nil {
		return nil, err
	}
	contours := make([]domain.Contour, len(models))
	for i, m := range models {
		contours[i] = *r.toDomain(&m)
	}
	return contours, nil
}

func (r *contourRepository) Update(ctx context.Context, contour *domain.Contour) error {
	return r.db.WithContext(ctx).Model(&ContourModel{}).
		Where("id = ?", contour.ID).
		Updates(map[string]interface{}{
			"name":        contour.Name,
			"description": contour.Description,
			"is_active":   contour.IsActive,
			"updated_at":  contour.UpdatedAt,
		}).Error
}

func (r *contourRepository) Delete(ctx context.Context, id uuid.UUID) error {
	return r.db.WithContext(ctx).Delete(&ContourModel{}, "id = ?", id).Error
}
