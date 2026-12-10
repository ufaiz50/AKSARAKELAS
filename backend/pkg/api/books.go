package api

import (
	"context"
	"golang-rest-api-template/pkg/database"
	"net/http"

	"github.com/gin-gonic/gin"
)

type BookRepository interface {
	Healthcheck(c *gin.Context)
	FindSubjects(c *gin.Context)
	CreateSubject(c *gin.Context)
	FindSubject(c *gin.Context)
	UpdateSubject(c *gin.Context)
	DeleteSubject(c *gin.Context)
	ReorderSubjects(c *gin.Context)
}

type bookRepository struct {
	DB  database.Database
	Ctx *context.Context
}

func NewBookRepository(db database.Database, ctx *context.Context) *bookRepository {
	return &bookRepository{
		DB:  db,
		Ctx: ctx,
	}
}

func (r *bookRepository) Healthcheck(c *gin.Context) {
	c.JSON(http.StatusOK, "ok")
}
