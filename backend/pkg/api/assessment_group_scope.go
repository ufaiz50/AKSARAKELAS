package api

import (
	"errors"
	"sort"
	"strings"

	"golang-rest-api-template/pkg/database"
	"golang-rest-api-template/pkg/models"
)

var errForeignOrUnknownBook = errors.New("book outside school")

type schoolBookTree struct {
	allBooks           []models.Book
	booksByID          map[string]models.Book
	childrenByParentID map[string][]models.Book
}

func buildSchoolBookTree(books []models.Book) *schoolBookTree {
	tree := &schoolBookTree{
		allBooks:           books,
		booksByID:          make(map[string]models.Book, len(books)),
		childrenByParentID: make(map[string][]models.Book, len(books)),
	}
	for _, book := range books {
		tree.booksByID[book.ID] = book
		parentID := ""
		if book.ParentID != nil {
			parentID = strings.TrimSpace(*book.ParentID)
		}
		tree.childrenByParentID[parentID] = append(tree.childrenByParentID[parentID], book)
	}
	return tree
}

// isLeaf reports whether bookID has zero child books in the school's book tree.
// A Level-1 book (parent_id == nil) with 0 children IS a valid leaf.
func (t *schoolBookTree) isLeaf(bookID string) bool {
	if t == nil {
		return false
	}
	return len(t.childrenByParentID[bookID]) == 0
}

func loadSchoolBookTree(db database.Database, schoolID string) (*schoolBookTree, error) {
	schoolID = strings.TrimSpace(schoolID)
	var rawBooks []models.Book
	if err := db.Where("school_id = ?", schoolID).Find(&rawBooks).Error; err != nil {
		return nil, err
	}
	filtered := make([]models.Book, 0, len(rawBooks))
	for _, book := range rawBooks {
		if schoolID != "" {
			if book.SchoolID == nil || strings.TrimSpace(*book.SchoolID) != schoolID {
				continue
			}
		}
		filtered = append(filtered, book)
	}
	return buildSchoolBookTree(filtered), nil
}

// normalizeAssignedBookIDsInTree validates every input ID belongs to tree,
// keeps ONLY explicitly selected leaf books (0 children in tree), automatically
// includes all ancestors up to the root for those selected leaves, and drops
// any container node that has 0 selected leaf descendants.
func normalizeAssignedBookIDsInTree(tree *schoolBookTree, inputBookIDs []string) ([]string, error) {
	if len(inputBookIDs) == 0 {
		return []string{}, nil
	}

	uniqueInput := make([]string, 0, len(inputBookIDs))
	seenInput := make(map[string]struct{}, len(inputBookIDs))
	for _, rawID := range inputBookIDs {
		bid := strings.TrimSpace(rawID)
		if bid == "" {
			continue
		}
		if _, exists := seenInput[bid]; !exists {
			seenInput[bid] = struct{}{}
			uniqueInput = append(uniqueInput, bid)
		}
	}
	if len(uniqueInput) == 0 {
		return []string{}, nil
	}

	// Verify every supplied book_id belongs to the school's book tree.
	for _, bid := range uniqueInput {
		if _, ok := tree.booksByID[bid]; !ok {
			return nil, errForeignOrUnknownBook
		}
	}

	// Keep only valid leaf books and include all their ancestors up to root.
	keepSet := make(map[string]bool, len(uniqueInput))
	for _, bid := range uniqueInput {
		if !tree.isLeaf(bid) {
			continue
		}
		keepSet[bid] = true

		// Walk ancestor chain with cycle protection.
		visited := map[string]bool{bid: true}
		current := tree.booksByID[bid]
		for current.ParentID != nil {
			parentID := strings.TrimSpace(*current.ParentID)
			if parentID == "" || visited[parentID] {
				break
			}
			visited[parentID] = true
			parent, ok := tree.booksByID[parentID]
			if !ok {
				break
			}
			keepSet[parentID] = true
			current = parent
		}
	}

	if len(keepSet) == 0 {
		return []string{}, nil
	}

	// Preserve caller order for IDs that were already in input, then append any
	// auto-included ancestors in deterministic Elemen & Capaian tree order.
	result := make([]string, 0, len(keepSet))
	emitted := make(map[string]bool, len(keepSet))
	for _, bid := range uniqueInput {
		if keepSet[bid] && !emitted[bid] {
			emitted[bid] = true
			result = append(result, bid)
		}
	}

	if len(emitted) < len(keepSet) {
		treeOrder := computeBookTreeOrder(tree.allBooks)
		extra := make([]string, 0, len(keepSet)-len(emitted))
		for bid := range keepSet {
			if !emitted[bid] {
				extra = append(extra, bid)
			}
		}
		sort.SliceStable(extra, func(i, j int) bool {
			oi, oj := treeOrder[extra[i]], treeOrder[extra[j]]
			if oi != oj {
				return oi < oj
			}
			return extra[i] < extra[j]
		})
		result = append(result, extra...)
	}

	return result, nil
}

// normalizeAssignedBookIDs loads all books for schoolID in a single query,
// verifies every inputBookID belongs to schoolID (rejecting foreign/unknown IDs
// with errForeignOrUnknownBook), keeps ONLY valid leaf books plus their
// ancestors up to root, and drops any 0-leaf container IDs.
func normalizeAssignedBookIDs(db database.Database, schoolID string, inputBookIDs []string) ([]string, map[string]models.Book, error) {
	if len(inputBookIDs) == 0 {
		return []string{}, map[string]models.Book{}, nil
	}
	tree, err := loadSchoolBookTree(db, schoolID)
	if err != nil {
		return nil, nil, err
	}
	normalized, err := normalizeAssignedBookIDsInTree(tree, inputBookIDs)
	if err != nil {
		return nil, nil, err
	}
	return normalized, tree.booksByID, nil
}

// pruneOrphanGroupSubjects removes any container subject from a group's
// preloaded Subjects slice if that container has 0 assigned leaf descendants
// within the same group. Leaves (including Level-1 leaves) and ancestors of
// assigned leaves are preserved in their existing order.
func pruneOrphanGroupSubjects(tree *schoolBookTree, subjects []models.AssessmentGroupSubject) []models.AssessmentGroupSubject {
	if tree == nil || len(subjects) == 0 {
		return subjects
	}
	keepSet := make(map[string]bool, len(subjects))
	for _, subj := range subjects {
		bid := strings.TrimSpace(subj.BookID)
		if bid == "" {
			continue
		}
		if _, exists := tree.booksByID[bid]; !exists {
			continue
		}
		if !tree.isLeaf(bid) {
			continue
		}
		keepSet[bid] = true
		visited := map[string]bool{bid: true}
		current := tree.booksByID[bid]
		for current.ParentID != nil {
			parentID := strings.TrimSpace(*current.ParentID)
			if parentID == "" || visited[parentID] {
				break
			}
			visited[parentID] = true
			parent, ok := tree.booksByID[parentID]
			if !ok {
				break
			}
			keepSet[parentID] = true
			current = parent
		}
	}
	pruned := make([]models.AssessmentGroupSubject, 0, len(subjects))
	for _, subj := range subjects {
		if keepSet[strings.TrimSpace(subj.BookID)] {
			pruned = append(pruned, subj)
		}
	}
	return pruned
}

type classAssignedScope struct {
	AllBooks            []models.Book
	BooksByID           map[string]models.Book
	ChildrenByParentID  map[string][]models.Book
	AssignedBookIDs     map[string]bool
	HasConfiguredGroups bool
	LeafBooks           []models.Book
	LeafBookIDSet       map[string]bool
	AssignedRootIDSet   map[string]bool
}

// filterStrictAssignedLeafBooks implements strict leaf-explicit filtering:
//   - When assignedBookIDs is non-empty (class has >= 1 row in
//     assessment_group_subjects): returns ONLY leaf books (0 children in tree)
//     whose ID is explicitly in assignedBookIDs, matching semesterNo and
//     reportVisibleOnly. Container nodes NEVER expand descendants!
//   - When assignedBookIDs is empty (class has 0 rows in
//     assessment_group_subjects): falls back to all school leaf books matching
//     classID (or NULL), semesterNo, and reportVisibleOnly.
func filterStrictAssignedLeafBooks(
	tree *schoolBookTree,
	assignedBookIDs map[string]bool,
	classID string,
	semesterNo int,
	reportVisibleOnly bool,
) []models.Book {
	if tree == nil || len(tree.allBooks) == 0 {
		return []models.Book{}
	}

	classID = strings.TrimSpace(classID)
	matchesFilters := func(book models.Book, checkClass bool) bool {
		if reportVisibleOnly && !book.ReportVisible {
			return false
		}
		if semesterNo > 0 && book.Semester != 0 && book.Semester != semesterNo {
			return false
		}
		if checkClass && classID != "" && book.ClassID != nil {
			if cid := strings.TrimSpace(*book.ClassID); cid != "" && cid != classID {
				return false
			}
		}
		return true
	}

	leaves := make([]models.Book, 0)
	if len(assignedBookIDs) > 0 {
		for _, book := range tree.allBooks {
			if !assignedBookIDs[book.ID] {
				continue
			}
			if !tree.isLeaf(book.ID) {
				continue
			}
			if !matchesFilters(book, false) {
				continue
			}
			leaves = append(leaves, book)
		}
	} else {
		for _, book := range tree.allBooks {
			if !tree.isLeaf(book.ID) {
				continue
			}
			if !matchesFilters(book, true) {
				continue
			}
			leaves = append(leaves, book)
		}
	}

	if len(leaves) > 1 {
		treeOrder := computeBookTreeOrder(tree.allBooks)
		sort.SliceStable(leaves, func(i, j int) bool {
			oi, oj := treeOrder[leaves[i].ID], treeOrder[leaves[j].ID]
			if oi != oj {
				return oi < oj
			}
			return leaves[i].ID < leaves[j].ID
		})
	}
	return leaves
}

// resolveClassAssignedScope loads the school's book tree and the class's
// assessment_group_subjects in two flat queries and computes the strict
// leaf-explicit scope plus root-element index for that class and semester.
func resolveClassAssignedScope(db database.Database, schoolID, classID string, semesterNo int, reportVisibleOnly bool) (*classAssignedScope, error) {
	schoolID = strings.TrimSpace(schoolID)
	classID = strings.TrimSpace(classID)

	tree, err := loadSchoolBookTree(db, schoolID)
	if err != nil {
		return nil, err
	}

	assignedBookIDs := make(map[string]bool)
	if classID != "" {
		var assignedBookIDList []string
		if err := db.Model(&models.AssessmentGroupSubject{}).
			Joins("JOIN assessment_groups ag ON ag.id = assessment_group_subjects.assessment_group_id AND ag.deleted_at IS NULL").
			Where("ag.class_id = ? AND ag.school_id = ?", classID, schoolID).
			Pluck("assessment_group_subjects.book_id", &assignedBookIDList).Error; err != nil {
			return nil, err
		}
		for _, id := range assignedBookIDList {
			if id = strings.TrimSpace(id); id != "" {
				assignedBookIDs[id] = true
			}
		}
	}

	leaves := filterStrictAssignedLeafBooks(tree, assignedBookIDs, classID, semesterNo, reportVisibleOnly)
	leafIDSet := make(map[string]bool, len(leaves))
	rootIDSet := make(map[string]bool)
	for _, leaf := range leaves {
		leafIDSet[leaf.ID] = true
		if rootID := rootBookID(tree.booksByID, leaf.ID); rootID != "" {
			rootIDSet[rootID] = true
		}
	}

	return &classAssignedScope{
		AllBooks:            tree.allBooks,
		BooksByID:           tree.booksByID,
		ChildrenByParentID:  tree.childrenByParentID,
		AssignedBookIDs:     assignedBookIDs,
		HasConfiguredGroups: len(assignedBookIDs) > 0,
		LeafBooks:           leaves,
		LeafBookIDSet:       leafIDSet,
		AssignedRootIDSet:   rootIDSet,
	}, nil
}

// resolveClassAssignedLeafBooks returns the strict leaf-explicit books assigned
// to classID in schoolID for semesterNo (falling back to all school leaf books
// only when the class has 0 rows in assessment_group_subjects).
func resolveClassAssignedLeafBooks(db database.Database, schoolID, classID string, semesterNo int, reportVisibleOnly bool) ([]models.Book, error) {
	scope, err := resolveClassAssignedScope(db, schoolID, classID, semesterNo, reportVisibleOnly)
	if err != nil {
		return nil, err
	}
	return scope.LeafBooks, nil
}

// batchResolveClassScopes loads the school book trees and assessment_group_subjects
// for all target classes in at most 2 flat queries (zero N+1) and computes the
// strict leaf-explicit scope per class for semesterNo.
func batchResolveClassScopes(db database.Database, schoolID *string, classes []models.Class, semesterNo int, reportVisibleOnly bool) (map[string]*classAssignedScope, error) {
	result := make(map[string]*classAssignedScope, len(classes))
	if len(classes) == 0 {
		return result, nil
	}

	scopedSchoolID := ""
	if schoolID != nil {
		scopedSchoolID = strings.TrimSpace(*schoolID)
	}

	classIDs := make([]string, 0, len(classes))
	schoolIDSet := make(map[string]struct{})
	if scopedSchoolID != "" {
		schoolIDSet[scopedSchoolID] = struct{}{}
	}
	for _, cls := range classes {
		classIDs = append(classIDs, cls.ID)
		if cls.SchoolID != nil && strings.TrimSpace(*cls.SchoolID) != "" {
			schoolIDSet[strings.TrimSpace(*cls.SchoolID)] = struct{}{}
		}
	}

	var allBooks []models.Book
	bookQuery := db.Model(&models.Book{})
	if scopedSchoolID != "" {
		bookQuery = bookQuery.Where("school_id = ?", scopedSchoolID)
	} else if len(schoolIDSet) > 0 {
		sids := make([]string, 0, len(schoolIDSet))
		for sid := range schoolIDSet {
			sids = append(sids, sid)
		}
		bookQuery = bookQuery.Where("school_id IN ?", sids)
	}
	if err := bookQuery.Find(&allBooks).Error; err != nil {
		return nil, err
	}

	booksBySchool := make(map[string][]models.Book)
	for _, book := range allBooks {
		sid := ""
		if book.SchoolID != nil && strings.TrimSpace(*book.SchoolID) != "" {
			sid = strings.TrimSpace(*book.SchoolID)
		} else if scopedSchoolID != "" {
			sid = scopedSchoolID
		}
		if sid == "" {
			continue
		}
		if scopedSchoolID != "" && sid != scopedSchoolID {
			continue
		}
		booksBySchool[sid] = append(booksBySchool[sid], book)
	}
	treeBySchool := make(map[string]*schoolBookTree, len(booksBySchool))
	for sid, sBooks := range booksBySchool {
		treeBySchool[sid] = buildSchoolBookTree(sBooks)
	}

	type classAssignedBookRow struct {
		ClassID string `gorm:"column:class_id"`
		BookID  string `gorm:"column:book_id"`
	}
	var classAssignedRows []classAssignedBookRow
	agsQuery := db.Model(&models.AssessmentGroupSubject{}).
		Select("DISTINCT ag.class_id AS class_id, assessment_group_subjects.book_id AS book_id").
		Joins("JOIN assessment_groups ag ON ag.id = assessment_group_subjects.assessment_group_id AND ag.deleted_at IS NULL").
		Where("ag.class_id IN ?", classIDs)
	if scopedSchoolID != "" {
		agsQuery = agsQuery.Where("ag.school_id = ?", scopedSchoolID)
	}
	if err := agsQuery.Scan(&classAssignedRows).Error; err != nil {
		return nil, err
	}

	assignedByClass := make(map[string]map[string]bool, len(classIDs))
	for _, row := range classAssignedRows {
		cid := strings.TrimSpace(row.ClassID)
		bid := strings.TrimSpace(row.BookID)
		if cid == "" || bid == "" {
			continue
		}
		set := assignedByClass[cid]
		if set == nil {
			set = make(map[string]bool)
			assignedByClass[cid] = set
		}
		set[bid] = true
	}

	for _, cls := range classes {
		clsSchoolID := scopedSchoolID
		if clsSchoolID == "" && cls.SchoolID != nil {
			clsSchoolID = strings.TrimSpace(*cls.SchoolID)
		}
		tree := treeBySchool[clsSchoolID]
		assignedBookIDs := assignedByClass[cls.ID]
		if assignedBookIDs == nil {
			assignedBookIDs = map[string]bool{}
		}
		leaves := filterStrictAssignedLeafBooks(tree, assignedBookIDs, cls.ID, semesterNo, reportVisibleOnly)
		leafIDSet := make(map[string]bool, len(leaves))
		rootIDSet := make(map[string]bool)
		booksByID := map[string]models.Book{}
		childrenByParent := map[string][]models.Book{}
		var allSchoolBooks []models.Book
		if tree != nil {
			allSchoolBooks = tree.allBooks
			booksByID = tree.booksByID
			childrenByParent = tree.childrenByParentID
			for _, leaf := range leaves {
				leafIDSet[leaf.ID] = true
				if rootID := rootBookID(tree.booksByID, leaf.ID); rootID != "" {
					rootIDSet[rootID] = true
				}
			}
		}

		result[cls.ID] = &classAssignedScope{
			AllBooks:            allSchoolBooks,
			BooksByID:           booksByID,
			ChildrenByParentID:  childrenByParent,
			AssignedBookIDs:     assignedBookIDs,
			HasConfiguredGroups: len(assignedBookIDs) > 0,
			LeafBooks:           leaves,
			LeafBookIDSet:       leafIDSet,
			AssignedRootIDSet:   rootIDSet,
		}
	}

	return result, nil
}

// resolveStudentClassID resolves a student's class ID for the requested term by
// checking student_enrollments first (preferring active rows) and falling back
// to students.class_id when no matching enrollment exists.
func resolveStudentClassID(db database.Database, schoolID, studentID, academicYear string, semester int) string {
	schoolID = strings.TrimSpace(schoolID)
	studentID = strings.TrimSpace(studentID)
	academicYear = strings.TrimSpace(academicYear)
	if db == nil || studentID == "" {
		return ""
	}

	var enrollment models.StudentEnrollment
	eq := db.Model(&models.StudentEnrollment{}).Select("class_id").Where("student_id = ?", studentID)
	if schoolID != "" {
		eq = eq.Where("school_id = ?", schoolID)
	}
	if academicYear != "" {
		eq = eq.Where("academic_year = ?", academicYear)
	}
	if semester > 0 {
		eq = eq.Where("semester = ?", semester)
	}
	if err := eq.Order("is_active desc, updated_at desc").Limit(1).First(&enrollment).Error; err == nil && strings.TrimSpace(enrollment.ClassID) != "" {
		return strings.TrimSpace(enrollment.ClassID)
	}

	var student models.Student
	sq := db.Model(&models.Student{}).Select("class_id").Where("id = ?", studentID)
	if schoolID != "" {
		sq = sq.Where("school_id = ?", schoolID)
	}
	if err := sq.Limit(1).First(&student).Error; err == nil && student.ClassID != nil {
		return strings.TrimSpace(*student.ClassID)
	}
	return ""
}
