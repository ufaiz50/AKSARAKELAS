package models

import (
	"time"

	"gorm.io/gorm"
)

type LoginUser struct {
	Username   string `json:"username" binding:"required"`
	Password   string `json:"password" binding:"required"`
	RememberMe *bool  `json:"remember_me"`
	ClientType string `json:"client_type"`
}

type RefreshTokenRequest struct {
	RefreshToken string `json:"refresh_token"`
}

type RegisterUser struct {
	Username    string  `json:"username"`
	Password    string  `json:"password" binding:"required"`
	NamaLengkap string  `json:"nama_lengkap"`
	Email       string  `json:"email"`
	NIP         string  `json:"nip"`
	NoHP        string  `json:"no_hp"`
	Role        string  `json:"role" binding:"omitempty,oneof=super_admin admin kepsek wali_kelas guru_mapel siswa orang_tua guru"`
	SchoolID    *string `json:"school_id"`
	StudentID   *string `json:"student_id"`
}

type User struct {
	UUIDPrimaryKey
	Username string  `json:"username"`
	SchoolID *string `json:"school_id,omitempty" gorm:"type:uuid;index"`
	School   *School `json:"school,omitempty" gorm:"constraint:OnUpdate:CASCADE,OnDelete:SET NULL;foreignKey:SchoolID;references:ID"`
	Password string  `json:"-"`
	Role     string  `json:"role" gorm:"type:varchar(20);not null;default:guru_mapel"`
	// Profile fields
	NamaLengkap  string     `json:"nama_lengkap" gorm:"type:varchar(255)"`
	Email        string     `json:"email" gorm:"type:varchar(255)"`
	NIP          string     `json:"nip" gorm:"column:nip;type:varchar(50)"`
	NoHP         string     `json:"no_hp" gorm:"column:no_hp;type:varchar(20)"`
	JenisKelamin string     `json:"jenis_kelamin" gorm:"type:varchar(10)"`
	TempatLahir  string     `json:"tempat_lahir" gorm:"type:varchar(100)"`
	TanggalLahir *time.Time `json:"tanggal_lahir" gorm:"type:date"`
	Alamat       string     `json:"alamat" gorm:"type:text"`
	Avatar       string     `json:"avatar" gorm:"type:text"`
	CreatedAt    time.Time      `json:"created_at" gorm:"autoCreateTime"`
	UpdatedAt    time.Time      `json:"updated_at" gorm:"autoUpdateTime"`
	DeletedAt    gorm.DeletedAt `json:"-" gorm:"index"`
}

func (u *User) BeforeCreate(_ *gorm.DB) error { u.ID = ensureUUID(u.ID); return nil }
