package models

import "time"

type MangaBooks struct {
	BookId      int        `gorm:"primary_key;column:book_id;" json:"bookId"`
	BookName    string     `gorm:"column:book_name" json:"name"`
	Publisher   string     `gorm:"column:publisher" json:"publisher"`
	Volume      int        `gorm:"column:volume" json:"volume"`
	Stock       int        `gorm:"column:stock" json:"stock"`
	ObjectKey   string     `gorm:"column:object_key" json:"objectKey"`
	CreatedDate time.Time  `gorm:"column:created_date" json:"createdDate"`
	CreatedBy   string     `gorm:"column:created_by" json:"createdBy"`
	UpdatedDate *time.Time `gorm:"column:updated_date" json:"updatedDate"`
	UpdatedBy   *string    `gorm:"column:updated_by" json:"updatedBy"`
}

func (MangaBooks) TableName() string { return "manga_books" }
