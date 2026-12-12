package models

import (
	"gorm.io/gorm"
)

type SeenPost struct {
	gorm.Model
	ProfileID uint `gorm:"index:idx_seen_posts_profile_post"`
	Profile   User `gorm:"foreignKey:ProfileID"`
	PostID    uint `gorm:"index:idx_seen_posts_profile_post"`
}
