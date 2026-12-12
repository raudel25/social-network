package models

import (
	"gorm.io/gorm"
)

type Reaction struct {
	gorm.Model
	ProfileID uint    `gorm:"index:idx_reactions_post_profile,priority:2"`
	Profile   Profile `gorm:"foreignKey:ProfileID"`
	PostID    uint    `gorm:"index:idx_reactions_post_profile,priority:1"`
}
