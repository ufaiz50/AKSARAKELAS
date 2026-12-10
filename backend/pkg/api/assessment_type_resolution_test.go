package api

import (
	"testing"

	"golang-rest-api-template/pkg/database"
	"golang-rest-api-template/pkg/models"
	"gorm.io/gorm"
)

// fakeAssessmentDB is a minimal in-memory database.Database used to verify
// assessment type inheritance across a book hierarchy.
type fakeAssessmentDB struct {
	books  []models.Book
	types  []models.AssessmentType
	lastID string
	err    error
}

func (f *fakeAssessmentDB) clone() *fakeAssessmentDB {
	next := *f
	return &next
}

func (f *fakeAssessmentDB) Where(query interface{}, args ...interface{}) database.Database {
	next := f.clone()
	if len(args) > 0 {
		next.lastID, _ = args[0].(string)
	}
	return next
}

func (f *fakeAssessmentDB) First(dest interface{}, conds ...interface{}) database.Database {
	next := f.clone()
	switch d := dest.(type) {
	case *models.Book:
		for _, book := range f.books {
			if book.ID == f.lastID {
				*d = book
				return next
			}
		}
	case *models.AssessmentType:
		for _, assessmentType := range f.types {
			if assessmentType.ID == f.lastID {
				*d = assessmentType
				return next
			}
		}
	}
	next.err = gorm.ErrRecordNotFound
	return next
}

func (f *fakeAssessmentDB) Error() error                                       { return f.err }
func (f *fakeAssessmentDB) Offset(int) *gorm.DB                                { return newGormResult(nil) }
func (f *fakeAssessmentDB) Limit(int) *gorm.DB                                 { return newGormResult(nil) }
func (f *fakeAssessmentDB) Find(interface{}, ...interface{}) *gorm.DB          { return newGormResult(nil) }
func (f *fakeAssessmentDB) Create(interface{}) *gorm.DB                        { return newGormResult(nil) }
func (f *fakeAssessmentDB) Delete(interface{}, ...interface{}) *gorm.DB        { return newGormResult(nil) }
func (f *fakeAssessmentDB) Model(interface{}) *gorm.DB                         { return newGormResult(nil) }
func (f *fakeAssessmentDB) Updates(interface{}) *gorm.DB                       { return newGormResult(nil) }
func (f *fakeAssessmentDB) Order(interface{}) *gorm.DB                         { return newGormResult(nil) }
func (f *fakeAssessmentDB) Preload(string, ...interface{}) database.Database   { return f.clone() }
func (f *fakeAssessmentDB) Transaction(fn func(database.Database) error) error { return fn(f) }

func strptr(value string) *string { return &value }

func fakeBook(id, parentID, assessmentTypeID string) models.Book {
	book := models.Book{Title: id}
	book.ID = id
	if parentID != "" {
		book.ParentID = strptr(parentID)
	}
	if assessmentTypeID != "" {
		book.AssessmentTypeID = strptr(assessmentTypeID)
	}
	return book
}

func fakeAssessmentType(id, inputType string) models.AssessmentType {
	assessmentType := models.AssessmentType{Name: id, InputType: inputType}
	assessmentType.ID = id
	return assessmentType
}

func TestResolveAssessmentTypeForBookRootOverridesStaleDescendant(t *testing.T) {
	const (
		newTypeID = "a0010002-2026-4001-8001-000000000002"
		oldTypeID = "def9eb11-088a-551d-801b-17f2a7ba7bb9"
	)
	newType := fakeAssessmentType(newTypeID, "select")
	newType.Options = `["BT","MT","ST"]`
	oldType := fakeAssessmentType(oldTypeID, "select")
	oldType.Options = `["BB","MB","BSH","BSB"]`
	db := &fakeAssessmentDB{
		books: []models.Book{
			fakeBook("root", "", newTypeID),
			fakeBook("child", "root", oldTypeID),
			fakeBook("leaf", "child", oldTypeID),
		},
		types: []models.AssessmentType{newType, oldType},
	}

	leaf := db.books[2]
	if assessmentType := resolveAssessmentTypeForBook(db, leaf); assessmentType == nil || assessmentType.ID != newTypeID {
		t.Fatalf("expected root assessment type %s, got %#v", newTypeID, assessmentType)
	}
	if err := validateScoreForBook(db, leaf, "BT"); err != nil {
		t.Fatalf("BT should be accepted using the root assessment type: %v", err)
	}
}

func TestResolveAssessmentTypeForBookFallsBackToNearestExplicitType(t *testing.T) {
	const midTypeID = "mid-type"
	db := &fakeAssessmentDB{
		books: []models.Book{
			fakeBook("root", "", ""),
			fakeBook("child", "root", midTypeID),
			fakeBook("leaf", "child", ""),
		},
		types: []models.AssessmentType{fakeAssessmentType(midTypeID, "number")},
	}

	leaf := db.books[2]
	if assessmentType := resolveAssessmentTypeForBook(db, leaf); assessmentType == nil || assessmentType.ID != midTypeID {
		t.Fatalf("expected nearest explicit assessment type %s, got %#v", midTypeID, assessmentType)
	}
}

func TestResolveAssessmentTypeForBookStandaloneAndCycle(t *testing.T) {
	const typeID = "standalone-type"
	db := &fakeAssessmentDB{
		books: []models.Book{
			fakeBook("root", "", typeID),
			fakeBook("a", "b", ""),
			fakeBook("b", "a", ""),
		},
		types: []models.AssessmentType{fakeAssessmentType(typeID, "number")},
	}

	if assessmentType := resolveAssessmentTypeForBook(db, db.books[0]); assessmentType == nil || assessmentType.ID != typeID {
		t.Fatalf("expected standalone assessment type %s, got %#v", typeID, assessmentType)
	}
	// A cycle must terminate instead of looping forever and must not resolve
	// to an unrelated book's type.
	if assessmentType := resolveAssessmentTypeForBook(db, db.books[1]); assessmentType != nil {
		t.Fatalf("expected no assessment type for cyclic nodes, got %#v", assessmentType)
	}
}
