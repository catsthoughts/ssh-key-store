package repository

import (
	"time"

	"github.com/google/uuid"
)

type ContourModel struct {
	ID          uuid.UUID `gorm:"type:uuid;primaryKey;default:gen_random_uuid()" json:"id"`
	Name        string    `gorm:"type:varchar(255);not null;uniqueIndex" json:"name"`
	Description string    `gorm:"type:text" json:"description"`
	CreatedBy   string    `gorm:"type:varchar(255);not null" json:"created_by"`
	IsActive    bool      `gorm:"type:boolean;default:true" json:"is_active"`
	CreatedAt   time.Time `gorm:"type:timestamptz;default:CURRENT_TIMESTAMP" json:"created_at"`
	UpdatedAt   time.Time `gorm:"type:timestamptz" json:"updated_at"`
}

func (ContourModel) TableName() string { return "contours" }

type KeyModel struct {
	ID          uuid.UUID `gorm:"type:uuid;primaryKey;default:gen_random_uuid()" json:"id"`
	ContourID   uuid.UUID `gorm:"type:uuid;not null;index:idx_keys_contour;uniqueIndex:idx_key_contour_fp" json:"contour_id"`
	UserID      string    `gorm:"type:varchar(255);not null;index:idx_keys_user" json:"user_id"`
	Username    string    `gorm:"type:varchar(255);not null" json:"username"`
	PublicKey   string    `gorm:"type:text;not null" json:"public_key"`
	Name        string    `gorm:"type:varchar(255);column:key_name" json:"key_name"`
	Fingerprint string    `gorm:"type:varchar(255);uniqueIndex:idx_key_contour_fp" json:"fingerprint"`
	CreatedAt   time.Time `gorm:"type:timestamptz;column:uploaded_at;default:CURRENT_TIMESTAMP" json:"uploaded_at"`
	UpdatedAt   time.Time `gorm:"type:timestamptz" json:"updated_at"`
}

func (KeyModel) TableName() string { return "user_keys" }
