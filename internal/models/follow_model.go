package models

import "gorm.io/gorm"

type Follow struct {
	gorm.Model
	FollowerProfileID uint `gorm:"index:idx_follows_follower_followed"`
	FollowedProfileID uint `gorm:"index:idx_follows_follower_followed;index"`
}
