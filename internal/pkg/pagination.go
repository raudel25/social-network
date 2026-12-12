package pkg

import (
	"fmt"
	"math"

	"gorm.io/gorm"
)

type Pagination[T any] struct {
	Limit      int   `json:"limit"`
	Page       int   `json:"page"`
	TotalRows  int64 `json:"totalRows"`
	TotalPages int   `json:"totalPages"`
	Rows       []T   `json:"rows"`
}

func (p *Pagination[T]) GetOffset() int {
	return (p.GetPage() - 1) * p.GetLimit()
}

func (p *Pagination[T]) GetLimit() int {
	if p.Limit == 0 {
		p.Limit = 10
	}
	return p.Limit
}

func (p *Pagination[T]) GetPage() int {
	if p.Page == 0 {
		p.Page = 1
	}
	return p.Page
}

func (pagination *Pagination[T]) Paginate(db *gorm.DB) *gorm.DB {
	return db.Offset(pagination.GetOffset()).Limit(pagination.GetLimit())

}

func (pagination *Pagination[T]) PaginateRaw(query string) string {
	return fmt.Sprintf("%s LIMIT %d OFFSET %d", query, pagination.GetLimit(), pagination.GetOffset())
}

func (pagination *Pagination[T]) Count(db *gorm.DB) error {
	var totalRows int64
	if err := db.Count(&totalRows).Error; err != nil {
		return err
	}

	pagination.setTotal(totalRows)
	return nil
}

func (pagination *Pagination[T]) CountRaw(db *gorm.DB, query string) error {
	var totalRows int64
	if err := db.Raw(fmt.Sprintf(`SELECT COUNT(*) FROM (%s)`, query)).Scan(&totalRows).Error; err != nil {
		return err
	}

	pagination.setTotal(totalRows)
	return nil
}

func (pagination *Pagination[T]) setTotal(totalRows int64) {
	pagination.TotalRows = totalRows
	pagination.TotalPages = int(math.Ceil(float64(totalRows) / float64(pagination.GetLimit())))
}

// CursorPage is a page of a list that changes while it is read (the feed):
// the next page starts after NextCursor, so new rows never shift it. NextCursor
// is nil on the last page.
type CursorPage[T any] struct {
	Rows       []T   `json:"rows"`
	NextCursor *uint `json:"nextCursor"`
}
