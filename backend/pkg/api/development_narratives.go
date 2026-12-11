package api

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"golang-rest-api-template/pkg/ai"
	"golang-rest-api-template/pkg/auth"
	"golang-rest-api-template/pkg/database"
	"golang-rest-api-template/pkg/models"
)

type developmentNarrativeRepository struct {
	DB      database.Database
	Copilot *ai.CopilotService
}

func NewDevelopmentNarrativeRepository(db database.Database) *developmentNarrativeRepository {
	cfg := ai.LoadConfigFromEnv()
	return &developmentNarrativeRepository{
		DB:      db,
		Copilot: ai.NewCopilotService(cfg),
	}
}

type activeNarrativeElement struct {
	BookID   string `json:"book_id"`
	Title    string `json:"title"`
	Category string `json:"category"`
	OrderNo  int    `json:"order_no"`
}

func narrativeScoreAchieved(value string) bool {
	v := strings.ToLower(strings.TrimSpace(value))
	if v == "" || strings.Contains(v, "perlu bimbingan") || strings.Contains(v, "belum mampu") || v == "kurang" || v == "bb" || v == "mb" {
		return false
	}
	if number, err := strconv.ParseFloat(v, 64); err == nil {
		return number >= 2
	}
	return v == "mampu" || v == "cukup" || v == "baik" || v == "sangat baik" || v == "bsh" || v == "bsb"
}

func joinNarrativeItems(items []string) string {
	if len(items) == 0 {
		return ""
	}
	if len(items) == 1 {
		return items[0]
	}
	return strings.Join(items[:len(items)-1], ", ") + ", dan " + items[len(items)-1]
}

func composeDevelopmentNarrative(studentName, element string, achieved, developing []string) string {
	const maxItems = 3
	if len(achieved) > maxItems {
		achieved = achieved[:maxItems]
	}
	if len(developing) > maxItems {
		developing = developing[:maxItems]
	}
	parts := []string{fmt.Sprintf("Pada elemen %s, Ananda %s", element, studentName)}
	if len(achieved) > 0 {
		parts[0] += " telah menunjukkan perkembangan baik dalam " + joinNarrativeItems(achieved) + "."
	} else {
		parts[0] += " sedang bertumbuh sesuai tahapan perkembangannya."
	}
	if len(developing) > 0 {
		parts = append(parts, "Selanjutnya, Ananda perlu mendapat stimulasi dan pendampingan untuk "+joinNarrativeItems(developing)+".")
	}
	return strings.Join(parts, " ")
}

// buildMappedNarrative composes narrative text from matched mapping sentences.
// Kept for backwards compatibility with unit tests; production generation uses
// composeUnifiedNarrative in narrative_composer.go.
func buildMappedNarrative(mapped, unmapped []string) (string, string) {
	if len(unmapped) > 0 || len(mapped) == 0 {
		return "", models.NarrativeStatusNeedsNarrative
	}
	seen := map[string]bool{}
	parts := make([]string, 0, len(mapped))
	for _, sentence := range mapped {
		if sentence == "" || seen[sentence] {
			continue
		}
		seen[sentence] = true
		parts = append(parts, sentence)
	}
	return strings.Join(parts, " "), models.NarrativeStatusGenerated
}

func loadAssessmentTypesMap(db database.Database, schoolID string) map[string]models.AssessmentType {
	out := make(map[string]models.AssessmentType)
	if db == nil {
		return out
	}
	var rows []models.AssessmentType
	q := db.Model(&models.AssessmentType{})
	if schoolID != "" {
		q = q.Where("school_id IS NULL OR school_id = ?", schoolID)
	}
	if err := q.Find(&rows).Error; err != nil {
		return out
	}
	for _, row := range rows {
		out[row.ID] = row
	}
	return out
}

func loadMappingsByBookMap(db database.Database, schoolID string) map[string][]models.BookNarrativeMapping {
	out := make(map[string][]models.BookNarrativeMapping)
	if db == nil {
		return out
	}
	var rows []models.BookNarrativeMapping
	q := db.Model(&models.BookNarrativeMapping{})
	if schoolID != "" {
		q = q.Where("school_id = ?", schoolID)
	}
	if err := q.Order("id asc").Find(&rows).Error; err != nil {
		return out
	}
	for _, row := range rows {
		out[row.SubjectID] = append(out[row.SubjectID], row)
	}
	return out
}

// isRootNarrativeEligibleForScope checks whether root is eligible for Section I
// development narratives in scope. Rejects matrix/numeric table roots and
// roots whose assigned leaves all resolve to a Section II table layout.
func isRootNarrativeEligibleForScope(root models.Book, scope *classAssignedScope, atByID map[string]models.AssessmentType) bool {
	if scope == nil {
		return isNarrativeEligibleRoot(root, nil)
	}
	rootAT := resolveAssessmentTypeFromMap(root, scope.BooksByID, atByID)
	if !isNarrativeEligibleRoot(root, rootAT) {
		return false
	}
	if rootAT != nil {
		return true
	}
	hasLeaves := false
	hasNonTableLeaf := false
	for _, leaf := range scope.LeafBooks {
		if rootBookID(scope.BooksByID, leaf.ID) != root.ID {
			continue
		}
		hasLeaves = true
		leafAT := resolveAssessmentTypeFromMap(leaf, scope.BooksByID, atByID)
		if !isTableReportLayout(leafAT) {
			if (leafAT != nil && strings.EqualFold(strings.TrimSpace(leafAT.ReportLayout), "narrative_evidence")) || narrativeCategorySupported(root.Category) {
				hasNonTableLeaf = true
				break
			}
		}
	}
	if hasLeaves && !hasNonTableLeaf {
		return false
	}
	return true
}

func resolveActiveNarrativeElements(scope *classAssignedScope, atByID map[string]models.AssessmentType, treePosByBookID map[string]int) ([]activeNarrativeElement, map[string]models.Book) {
	activeElements := make([]activeNarrativeElement, 0)
	eligibleRoots := make(map[string]models.Book)
	if scope == nil {
		return activeElements, eligibleRoots
	}
	for rootID := range scope.AssignedRootIDSet {
		root, ok := scope.BooksByID[rootID]
		if !ok {
			continue
		}
		if !isRootNarrativeEligibleForScope(root, scope, atByID) {
			continue
		}
		eligibleRoots[root.ID] = root
		activeElements = append(activeElements, activeNarrativeElement{
			BookID:   root.ID,
			Title:    root.Title,
			Category: root.Category,
			OrderNo:  root.OrderNo,
		})
	}
	sort.SliceStable(activeElements, func(i, j int) bool {
		posI, posJ := treePosByBookID[activeElements[i].BookID], treePosByBookID[activeElements[j].BookID]
		if posI > 0 && posJ > 0 && posI != posJ {
			return posI < posJ
		}
		if posI > 0 && posJ == 0 {
			return true
		}
		if posI == 0 && posJ > 0 {
			return false
		}
		if activeElements[i].OrderNo != activeElements[j].OrderNo {
			return activeElements[i].OrderNo < activeElements[j].OrderNo
		}
		return activeElements[i].BookID < activeElements[j].BookID
	})
	return activeElements, eligibleRoots
}

func buildNarrativeInputsForStudentRoot(
	studentName string,
	root models.Book,
	grades []models.Grade,
	scope *classAssignedScope,
	atByID map[string]models.AssessmentType,
	mappingsByBookID map[string][]models.BookNarrativeMapping,
	treePosByBookID map[string]int,
) ([]narrativeIndicatorInput, []string, []string, []string) {
	inputs := make([]narrativeIndicatorInput, 0, len(grades))
	sources := make([]string, 0, len(grades))
	achieved := make([]string, 0)
	developing := make([]string, 0)

	for _, grade := range grades {
		if strings.TrimSpace(grade.FinalScore) == "" {
			continue
		}
		if !scope.LeafBookIDSet[grade.BookID] {
			continue
		}
		leaf, ok := scope.BooksByID[grade.BookID]
		if !ok {
			continue
		}
		if rootBookID(scope.BooksByID, leaf.ID) != root.ID {
			continue
		}
		leafAT := resolveAssessmentTypeFromMap(leaf, scope.BooksByID, atByID)
		if isTableReportLayout(leafAT) {
			continue
		}

		effectiveATID := leaf.AssessmentTypeID
		if leafAT != nil {
			atID := leafAT.ID
			effectiveATID = &atID
		}
		chainMappings := resolveChainNarrativeMappings(leaf, scope.BooksByID, effectiveATID, mappingsByBookID)

		parentSubject := ""
		if leaf.ID != root.ID {
			if leaf.ParentID != nil {
				if parentBook, pOK := scope.BooksByID[strings.TrimSpace(*leaf.ParentID)]; pOK {
					parentSubject = parentBook.Title
				}
			}
			if parentSubject == "" {
				parentSubject = root.Title
			}
		}

		inputs = append(inputs, narrativeIndicatorInput{
			Subject:           leaf.Title,
			ParentSubject:     parentSubject,
			NodeType:          leaf.NodeType,
			TreeOrder:         treePosByBookID[leaf.ID],
			RawScore:          grade.FinalScore,
			Notes:             grade.Notes,
			AssessmentTypeID:  effectiveATID,
			AssessmentType:    leafAT,
			NarrativeMappings: chainMappings,
		})

		src := leaf.ID + ":" + grade.FinalScore
		if note := strings.TrimSpace(grade.Notes); note != "" {
			src += ":" + note
		}
		if len(chainMappings) > 0 {
			if matched := matchNarrativeMapping(chainMappings, effectiveATID, grade.FinalScore); matched != nil {
				src += ":" + matched.ID
			}
		}
		sources = append(sources, src)

		if narrativeScoreAchieved(grade.FinalScore) {
			achieved = append(achieved, leaf.Title)
		} else {
			developing = append(developing, leaf.Title)
		}
	}

	return inputs, sources, achieved, developing
}

func (r *developmentNarrativeRepository) buildClassNarrativeDefaults(
	db database.Database,
	schoolID string,
	classID string,
	academicYear string,
	semester int,
	studentIDs []string,
) ([]activeNarrativeElement, map[string]map[string]string, error) {
	defaultNarratives := make(map[string]map[string]string)
	if schoolID == "" || classID == "" {
		return []activeNarrativeElement{}, defaultNarratives, nil
	}

	scope, err := resolveClassAssignedScope(db, schoolID, classID, semester, true)
	if err != nil {
		return nil, nil, err
	}
	atByID := loadAssessmentTypesMap(db, schoolID)
	treePosByBookID := computeBookTreeOrder(scope.AllBooks)
	activeElements, eligibleRoots := resolveActiveNarrativeElements(scope, atByID, treePosByBookID)

	if len(studentIDs) == 0 || len(eligibleRoots) == 0 || len(scope.LeafBooks) == 0 {
		return activeElements, defaultNarratives, nil
	}

	var students []models.Student
	_ = db.Model(&models.Student{}).
		Select("id, nama, nama_panggilan, email, nis").
		Where("school_id = ? AND id IN ?", schoolID, studentIDs).
		Find(&students).Error
	studentByID := make(map[string]models.Student, len(students))
	for _, st := range students {
		studentByID[st.ID] = st
	}

	var allGrades []models.Grade
	if err := db.Where("school_id = ? AND academic_year = ? AND semester = ? AND student_id IN ? AND final_score != ''",
		schoolID, academicYear, semester, studentIDs).
		Order("book_id asc, updated_at desc").
		Find(&allGrades).Error; err != nil {
		return activeElements, defaultNarratives, err
	}

	gradesByStudent := make(map[string][]models.Grade, len(studentIDs))
	for _, g := range allGrades {
		if !scope.LeafBookIDSet[g.BookID] {
			continue
		}
		gradesByStudent[g.StudentID] = append(gradesByStudent[g.StudentID], g)
	}

	mappingsByBookID := loadMappingsByBookMap(db, schoolID)

	for _, sid := range studentIDs {
		stGrades := dedupGradesByBookID(gradesByStudent[sid])
		if len(stGrades) == 0 {
			continue
		}
		stName := "Ananda"
		if st, ok := studentByID[sid]; ok {
			stName = studentDisplayName(st)
		}
		for _, elem := range activeElements {
			root := eligibleRoots[elem.BookID]
			inputs, _, _, _ := buildNarrativeInputsForStudentRoot(stName, root, stGrades, scope, atByID, mappingsByBookID, treePosByBookID)
			if len(inputs) == 0 {
				continue
			}
			composed := composeUnifiedNarrative(root.Title, stName, inputs)
			if strings.TrimSpace(composed) != "" && composed != fallbackNarrativeText {
				if defaultNarratives[sid] == nil {
					defaultNarratives[sid] = make(map[string]string)
				}
				defaultNarratives[sid][root.ID] = composed
			}
		}
	}

	return activeElements, defaultNarratives, nil
}

func (r *developmentNarrativeRepository) computeDefaultNarrativeForRoot(schoolID, studentID, bookID, academicYear string, semester int) string {
	if r.DB == nil || schoolID == "" || studentID == "" || bookID == "" {
		return ""
	}
	var student models.Student
	if err := r.DB.Where("id = ? AND school_id = ?", studentID, schoolID).First(&student).Error(); err != nil {
		return ""
	}
	classID := resolveStudentClassID(r.DB, schoolID, studentID, academicYear, semester)
	if classID == "" && student.ClassID != nil {
		classID = strings.TrimSpace(*student.ClassID)
	}
	scope, err := resolveClassAssignedScope(r.DB, schoolID, classID, semester, true)
	if err != nil {
		return ""
	}
	rootID, _ := resolveNarrativeRootTarget(scope.BooksByID, bookID, "")
	root, ok := scope.BooksByID[rootID]
	if !ok {
		return ""
	}
	atByID := loadAssessmentTypesMap(r.DB, schoolID)
	if !isRootNarrativeEligibleForScope(root, scope, atByID) {
		return ""
	}
	var grades []models.Grade
	r.DB.Where("school_id = ? AND student_id = ? AND academic_year = ? AND semester = ? AND final_score != ''",
		schoolID, studentID, academicYear, semester).
		Order("book_id asc, updated_at desc").
		Find(&grades)
	grades = dedupGradesByBookID(grades)
	if len(grades) == 0 {
		return ""
	}
	treePosByBookID := computeBookTreeOrder(scope.AllBooks)
	mappingsByBookID := loadMappingsByBookMap(r.DB, schoolID)
	stName := studentDisplayName(student)
	inputs, _, _, _ := buildNarrativeInputsForStudentRoot(stName, root, grades, scope, atByID, mappingsByBookID, treePosByBookID)
	if len(inputs) == 0 {
		return ""
	}
	composed := composeUnifiedNarrative(root.Title, stName, inputs)
	if composed == fallbackNarrativeText {
		return ""
	}
	return composed
}

func (r *developmentNarrativeRepository) List(c *gin.Context) {
	ctxDB := requestDB(r.DB, c)
	actor, ok := resolveActor(ctxDB, c)
	if !ok {
		return
	}
	schoolID := actor.SchoolID
	studentID := strings.TrimSpace(c.Query("student_id"))
	classID := strings.TrimSpace(c.Query("class_id"))
	academicYear := strings.TrimSpace(c.Query("academic_year"))
	semester, err := parseRequiredInt(c, "semester")
	if (studentID == "" && classID == "") || academicYear == "" || err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "student_id or class_id, academic_year, and semester are required"})
		return
	}

	allInSchool := auth.IsSchoolOversightRole(actor.Role)
	var scopedStudentIDs []string
	if !allInSchool {
		allInSchool, scopedStudentIDs, err = ScopedStudentIDs(ctxDB, actor)
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to resolve student scope"})
			return
		}
		if !allInSchool {
			if studentID != "" && !containsString(scopedStudentIDs, studentID) {
				c.JSON(http.StatusNotFound, gin.H{"error": "student not found"})
				return
			}
			if classID != "" {
				allowed, cErr := CanAccessClass(ctxDB, actor, classID)
				if cErr != nil {
					c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to verify class access"})
					return
				}
				if !allowed {
					c.JSON(http.StatusNotFound, gin.H{"error": "class not found"})
					return
				}
			}
		}
	}

	query := ctxDB.Model(&models.DevelopmentNarrative{}).
		Joins("JOIN books b ON b.id = development_narratives.book_id AND b.deleted_at IS NULL").
		Joins("JOIN students st ON st.id = development_narratives.student_id AND st.deleted_at IS NULL").
		Where("development_narratives.academic_year = ? AND development_narratives.semester = ?", academicYear, semester)
	if schoolID != nil {
		query = query.Where("development_narratives.school_id = ?", *schoolID)
	}
	if !allInSchool {
		if len(scopedStudentIDs) == 0 {
			if classID != "" {
				c.JSON(http.StatusOK, gin.H{
					"data":               []models.DevelopmentNarrative{},
					"active_elements":    []activeNarrativeElement{},
					"default_narratives": map[string]map[string]string{},
				})
				return
			}
			c.JSON(http.StatusOK, gin.H{"data": []models.DevelopmentNarrative{}})
			return
		}
		query = query.Where("development_narratives.student_id IN ?", scopedStudentIDs)
	}

	var classStudentIDs []string
	var effectiveSchoolID string
	if schoolID != nil {
		effectiveSchoolID = strings.TrimSpace(*schoolID)
	}
	if classID != "" {
		var classAllowed bool
		classStudentIDs, classAllowed, err = resolveClassStudentIDs(ctxDB, schoolID, classID, academicYear, strconv.Itoa(semester))
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to resolve class students"})
			return
		}
		if !classAllowed {
			c.JSON(http.StatusOK, gin.H{
				"data":               []models.DevelopmentNarrative{},
				"active_elements":    []activeNarrativeElement{},
				"default_narratives": map[string]map[string]string{},
			})
			return
		}
		if !allInSchool {
			classStudentIDs = intersectStrings(classStudentIDs, scopedStudentIDs)
		}
		if effectiveSchoolID == "" {
			var cls models.Class
			if err := whereByIDOrUUID(ctxDB, classID, nil).First(&cls).Error(); err == nil && cls.SchoolID != nil {
				effectiveSchoolID = strings.TrimSpace(*cls.SchoolID)
			}
		}
		if len(classStudentIDs) == 0 {
			activeElements, defaultNarratives, _ := r.buildClassNarrativeDefaults(ctxDB, effectiveSchoolID, classID, academicYear, semester, nil)
			c.JSON(http.StatusOK, gin.H{
				"data":               []models.DevelopmentNarrative{},
				"active_elements":    activeElements,
				"default_narratives": defaultNarratives,
			})
			return
		}
		query = query.Where("development_narratives.student_id IN ?", classStudentIDs)
	}
	if studentID != "" {
		query = query.Where("development_narratives.student_id = ?", studentID)
	}
	var narratives []models.DevelopmentNarrative
	if err := query.Select("development_narratives.*").Preload("Book").Order("development_narratives.student_id asc, b.order_no asc, b.created_at asc, b.title asc").Find(&narratives).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to fetch narratives"})
		return
	}
	if classID != "" {
		activeElements, defaultNarratives, defErr := r.buildClassNarrativeDefaults(ctxDB, effectiveSchoolID, classID, academicYear, semester, classStudentIDs)
		if defErr != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to compute default narratives"})
			return
		}
		c.JSON(http.StatusOK, gin.H{
			"data":               narratives,
			"active_elements":    activeElements,
			"default_narratives": defaultNarratives,
		})
		return
	}
	c.JSON(http.StatusOK, gin.H{"data": narratives})
}

func (r *developmentNarrativeRepository) Generate(c *gin.Context) {
	var input models.GenerateNarrativeInput
	if err := c.ShouldBindJSON(&input); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	schoolID, _, ok := resolveWriteSchoolID(c, input.SchoolID)
	if !ok {
		return
	}
	actor, actorOK := resolveActor(r.DB, c)
	if !actorOK {
		return
	}
	allSubjects := true
	var assignedSubjectSet map[string]bool
	if !auth.IsAdminLike(actor.Role) {
		allowedStudent, sErr := CanAccessStudent(r.DB, actor, input.StudentID)
		if sErr != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to verify student authorization"})
			return
		}
		if !allowedStudent {
			c.JSON(http.StatusForbidden, gin.H{"error": "forbidden: not authorized for this student"})
			return
		}
		preClassID := resolveStudentActiveClassID(r.DB, schoolID, input.StudentID, input.EnrollmentID, input.AcademicYear, input.Semester)
		var aErr error
		allSubjects, assignedSubjectSet, aErr = assignedSubjectIDsForClass(r.DB, actor, preClassID)
		if aErr != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to verify subject authorization"})
			return
		}
		if !allSubjects && len(assignedSubjectSet) == 0 {
			c.JSON(http.StatusForbidden, gin.H{"error": "forbidden: not authorized to generate narratives for this class"})
			return
		}
	}
	if err := ensureGradeEditable(r.DB, schoolID, input.StudentID, input.AcademicYear, input.Semester); err != nil {
		c.JSON(http.StatusLocked, gin.H{"error": err.Error()})
		return
	}
	var student models.Student
	if err := r.DB.Where("id = ? AND school_id = ?", input.StudentID, *schoolID).First(&student).Error(); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "student not found"})
		return
	}
	enrollment, err := resolveEnrollmentForTerm(r.DB, schoolID, input.EnrollmentID, input.StudentID, input.AcademicYear, input.Semester)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	classID := strings.TrimSpace(enrollment.ClassID)
	if classID == "" {
		classID = resolveStudentClassID(r.DB, *schoolID, input.StudentID, input.AcademicYear, input.Semester)
	}
	assignedScope, err := resolveClassAssignedScope(r.DB, *schoolID, classID, input.Semester, true)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to resolve class assigned curriculum subjects"})
		return
	}

	atByID := loadAssessmentTypesMap(r.DB, *schoolID)
	mappingsByBookID := loadMappingsByBookMap(r.DB, *schoolID)

	var grades []models.Grade
	r.DB.Where("school_id = ? AND student_id = ? AND academic_year = ? AND semester = ? AND final_score != ''",
		*schoolID, input.StudentID, input.AcademicYear, input.Semester).
		Order("book_id asc, updated_at desc").
		Find(&grades)
	grades = dedupGradesByBookID(grades)

	treePosByBookID := computeBookTreeOrder(assignedScope.AllBooks)

	eligibleRoots := make(map[string]models.Book)
	rootOrder := make([]string, 0)
	seenRoot := make(map[string]bool)
	for _, g := range grades {
		if !assignedScope.LeafBookIDSet[g.BookID] {
			continue
		}
		rootID := rootBookID(assignedScope.BooksByID, g.BookID)
		if rootID == "" || seenRoot[rootID] {
			continue
		}
		root, exists := assignedScope.BooksByID[rootID]
		if !exists {
			continue
		}
		if !isRootNarrativeEligibleForScope(root, assignedScope, atByID) {
			continue
		}
		seenRoot[rootID] = true
		eligibleRoots[rootID] = root
		rootOrder = append(rootOrder, rootID)
	}

	sort.Slice(rootOrder, func(i, j int) bool {
		posI := treePosByBookID[rootOrder[i]]
		posJ := treePosByBookID[rootOrder[j]]
		if posI > 0 && posJ > 0 && posI != posJ {
			return posI < posJ
		}
		if posI > 0 && posJ == 0 {
			return true
		}
		if posI == 0 && posJ > 0 {
			return false
		}
		return rootOrder[i] < rootOrder[j]
	})

	stName := studentDisplayName(student)
	generated := make([]models.DevelopmentNarrative, 0, len(rootOrder))
	now := time.Now()
	for _, rootID := range rootOrder {
		if !allSubjects {
			allowedSubj, subErr := CanGradeSubject(r.DB, actor, classID, rootID)
			if subErr != nil || !allowedSubj {
				continue
			}
		}
		root := eligibleRoots[rootID]
		inputs, sources, achieved, developing := buildNarrativeInputsForStudentRoot(stName, root, grades, assignedScope, atByID, mappingsByBookID, treePosByBookID)
		if len(inputs) == 0 {
			continue
		}
		sort.Strings(sources)
		hash := fmt.Sprintf("%x", sha256.Sum256([]byte(strings.Join(sources, "|"))))
		text := composeUnifiedNarrative(root.Title, stName, inputs)
		status := models.NarrativeStatusGenerated
		if (strings.TrimSpace(text) == "" || text == fallbackNarrativeText) && input.UseAI && r.Copilot != nil {
			if aiText, usedAI := r.Copilot.GenerateNarrative(c.Request.Context(), ai.NarrativeRequest{
				StudentName:     stName,
				StudentNickname: student.NamaPanggilan,
				NIS:             student.NIS,
				NISN:            student.NISN,
				ExtraNames:      []string{student.NamaAyah, student.NamaIbu, student.NamaWali},
				Element:         root.Title,
				Achieved:        achieved,
				Developing:      developing,
				TeacherNotes:    input.TeacherNotes,
				Tone:            input.Tone,
			}); usedAI && strings.TrimSpace(aiText) != "" {
				text = aiText
			}
		}

		var narrative models.DevelopmentNarrative
		findErr := r.DB.Where("school_id = ? AND student_id = ? AND book_id = ? AND academic_year = ? AND semester = ?", *schoolID, input.StudentID, rootID, input.AcademicYear, input.Semester).First(&narrative).Error()
		if findErr != nil {
			narrative = models.DevelopmentNarrative{
				SchoolID:      schoolID,
				EnrollmentID:  &enrollment.ID,
				StudentID:     input.StudentID,
				BookID:        rootID,
				Semester:      input.Semester,
				AcademicYear:  input.AcademicYear,
				GeneratedText: text,
				FinalText:     text,
				Status:        status,
				SourceHash:    hash,
				GeneratedAt:   &now,
			}
			if err := r.DB.Create(&narrative).Error; err != nil {
				c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to save generated narrative"})
				return
			}
			writeAuditLog(r.DB, c, models.AuditLog{
				SchoolID:     schoolID,
				Action:       "narrative_generated",
				EntityType:   "development_narrative",
				EntityID:     narrative.ID,
				StudentID:    studentIDPtr(narrative.StudentID),
				Semester:     narrative.Semester,
				AcademicYear: narrative.AcademicYear,
				AfterJSON:    auditJSON(narrative),
			})
		} else {
			before := narrative
			updates := map[string]interface{}{
				"generated_text": text,
				"source_hash":    hash,
				"generated_at":   &now,
				"enrollment_id":  enrollment.ID,
			}
			if !narrative.ManuallyEdited {
				// Manual teacher text is never overwritten; status stays "manual".
				updates["final_text"] = text
				updates["status"] = status
			}
			if err := r.DB.Model(&narrative).Updates(updates).Error; err != nil {
				c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to update generated narrative"})
				return
			}
			narrative.GeneratedText, narrative.SourceHash, narrative.GeneratedAt = text, hash, &now
			if !narrative.ManuallyEdited {
				narrative.FinalText, narrative.Status = text, status
			}
			writeAuditLog(r.DB, c, models.AuditLog{
				SchoolID:     schoolID,
				Action:       "narrative_generated",
				EntityType:   "development_narrative",
				EntityID:     narrative.ID,
				StudentID:    studentIDPtr(narrative.StudentID),
				Semester:     narrative.Semester,
				AcademicYear: narrative.AcademicYear,
				BeforeJSON:   auditJSON(before),
				AfterJSON:    auditJSON(narrative),
			})
		}
		rootCopy := root
		narrative.Book = &rootCopy
		generated = append(generated, narrative)
	}

	c.JSON(http.StatusOK, gin.H{"data": generated, "generated_count": len(generated), "needs_narrative_count": 0})
}

// UpsertManual allows teachers to type and save manual narratives directly per
// active element BEFORE grading or calling Narasi Standar (PUT /development-narratives/manual).
func (r *developmentNarrativeRepository) UpsertManual(c *gin.Context) {
	var input models.UpsertManualNarrativeInput
	if err := c.ShouldBindJSON(&input); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	schoolID, _, ok := resolveWriteSchoolID(c, input.SchoolID)
	if !ok {
		return
	}
	if actor, actorOK := resolveActor(r.DB, c); actorOK && !auth.IsAdminLike(actor.Role) {
		allowedStudent, sErr := CanAccessStudent(r.DB, actor, input.StudentID)
		if sErr != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to verify student authorization"})
			return
		}
		if !allowedStudent {
			c.JSON(http.StatusForbidden, gin.H{"error": "forbidden: not authorized for this student"})
			return
		}
		preClassID := resolveStudentActiveClassID(r.DB, schoolID, input.StudentID, input.EnrollmentID, input.AcademicYear, input.Semester)
		if !requireGradeSubjectWrite(r.DB, c, preClassID, input.BookID) {
			return
		}
	}
	if err := ensureGradeEditable(r.DB, schoolID, input.StudentID, input.AcademicYear, input.Semester); err != nil {
		c.JSON(http.StatusLocked, gin.H{"error": err.Error()})
		return
	}
	var student models.Student
	if err := r.DB.Where("id = ? AND school_id = ?", input.StudentID, *schoolID).First(&student).Error(); err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "student not found"})
		return
	}
	enrollment, err := resolveEnrollmentForTerm(r.DB, schoolID, input.EnrollmentID, input.StudentID, input.AcademicYear, input.Semester)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	classID := strings.TrimSpace(enrollment.ClassID)
	if classID == "" {
		classID = resolveStudentClassID(r.DB, *schoolID, input.StudentID, input.AcademicYear, input.Semester)
	}
	assignedScope, err := resolveClassAssignedScope(r.DB, *schoolID, classID, input.Semester, true)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to resolve class curriculum scope"})
		return
	}
	if _, exists := assignedScope.BooksByID[strings.TrimSpace(input.BookID)]; !exists {
		c.JSON(http.StatusBadRequest, gin.H{"error": "subject not found in school"})
		return
	}
	rootID, _ := resolveNarrativeRootTarget(assignedScope.BooksByID, strings.TrimSpace(input.BookID), "")
	rootBook, exists := assignedScope.BooksByID[rootID]
	if !exists {
		c.JSON(http.StatusBadRequest, gin.H{"error": "root element not found"})
		return
	}
	if assignedScope.HasConfiguredGroups && !assignedScope.AssignedRootIDSet[rootID] {
		c.JSON(http.StatusBadRequest, gin.H{"error": "element is not active for this class"})
		return
	}
	atByID := loadAssessmentTypesMap(r.DB, *schoolID)
	if !isRootNarrativeEligibleForScope(rootBook, assignedScope, atByID) {
		c.JSON(http.StatusBadRequest, gin.H{"error": "element uses table layout and does not support narratives"})
		return
	}

	text := strings.TrimSpace(input.FinalText)

	var existing models.DevelopmentNarrative
	findErr := r.DB.Where("school_id = ? AND student_id = ? AND book_id = ? AND academic_year = ? AND semester = ?",
		*schoolID, input.StudentID, rootID, input.AcademicYear, input.Semester).First(&existing).Error()

	if text == "" {
		if findErr != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "final_text is required"})
			return
		}
		before := existing
		generatedText := existing.GeneratedText
		if strings.TrimSpace(generatedText) == "" {
			if computed := r.computeDefaultNarrativeForRoot(*schoolID, input.StudentID, rootID, input.AcademicYear, input.Semester); computed != "" {
				generatedText = computed
			}
		}
		finalText, status := narrativeResetValues(generatedText)
		updates := map[string]interface{}{
			"final_text":      finalText,
			"manually_edited": false,
			"status":          status,
			"enrollment_id":   enrollment.ID,
		}
		if generatedText != existing.GeneratedText {
			updates["generated_text"] = generatedText
		}
		if err := r.DB.Model(&existing).Updates(updates).Error; err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to reset narrative"})
			return
		}
		existing.GeneratedText = generatedText
		existing.FinalText = finalText
		existing.ManuallyEdited = false
		existing.Status = status
		rootCopy := rootBook
		existing.Book = &rootCopy
		writeAuditLog(r.DB, c, models.AuditLog{
			SchoolID:     schoolID,
			Action:       "narrative_reset",
			EntityType:   "development_narrative",
			EntityID:     existing.ID,
			StudentID:    studentIDPtr(existing.StudentID),
			Semester:     existing.Semester,
			AcademicYear: existing.AcademicYear,
			BeforeJSON:   auditJSON(before),
			AfterJSON:    auditJSON(existing),
		})
		c.JSON(http.StatusOK, gin.H{"data": existing})
		return
	}

	if findErr != nil {
		generatedText := r.computeDefaultNarrativeForRoot(*schoolID, input.StudentID, rootID, input.AcademicYear, input.Semester)
		narrative := models.DevelopmentNarrative{
			SchoolID:       schoolID,
			EnrollmentID:   &enrollment.ID,
			StudentID:      input.StudentID,
			BookID:         rootID,
			Semester:       input.Semester,
			AcademicYear:   input.AcademicYear,
			GeneratedText:  generatedText,
			FinalText:      text,
			ManuallyEdited: true,
			Status:         models.NarrativeStatusManual,
		}
		if err := r.DB.Create(&narrative).Error; err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to save manual narrative"})
			return
		}
		rootCopy := rootBook
		narrative.Book = &rootCopy
		writeAuditLog(r.DB, c, models.AuditLog{
			SchoolID:     schoolID,
			Action:       "narrative_created",
			EntityType:   "development_narrative",
			EntityID:     narrative.ID,
			StudentID:    studentIDPtr(narrative.StudentID),
			Semester:     narrative.Semester,
			AcademicYear: narrative.AcademicYear,
			AfterJSON:    auditJSON(narrative),
		})
		c.JSON(http.StatusOK, gin.H{"data": narrative})
		return
	}

	before := existing
	updates := map[string]interface{}{
		"final_text":      text,
		"manually_edited": true,
		"status":          models.NarrativeStatusManual,
		"enrollment_id":   enrollment.ID,
	}
	if err := r.DB.Model(&existing).Updates(updates).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to update manual narrative"})
		return
	}
	existing.FinalText = text
	existing.ManuallyEdited = true
	existing.Status = models.NarrativeStatusManual
	rootCopy := rootBook
	existing.Book = &rootCopy
	writeAuditLog(r.DB, c, models.AuditLog{
		SchoolID:     schoolID,
		Action:       "narrative_updated",
		EntityType:   "development_narrative",
		EntityID:     existing.ID,
		StudentID:    studentIDPtr(existing.StudentID),
		Semester:     existing.Semester,
		AcademicYear: existing.AcademicYear,
		BeforeJSON:   auditJSON(before),
		AfterJSON:    auditJSON(existing),
	})
	c.JSON(http.StatusOK, gin.H{"data": existing})
}

func (r *developmentNarrativeRepository) Update(c *gin.Context) {
	var input models.UpdateNarrativeInput
	if err := c.ShouldBindJSON(&input); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	text := strings.TrimSpace(input.FinalText)
	r.updateOrReset(c, input.SchoolID, text, input.ResetToDefault || text == "")
}

// Reset reverts a customized narrative to its automatic default (POST /development-narratives/:id/reset).
func (r *developmentNarrativeRepository) Reset(c *gin.Context) {
	var input models.ResetNarrativeInput
	if c.Request != nil && c.Request.Body != nil && c.Request.ContentLength != 0 {
		if err := c.ShouldBindJSON(&input); err != nil && !errors.Is(err, io.EOF) {
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}
	}
	r.updateOrReset(c, input.SchoolID, "", true)
}

// narrativeResetValues returns the DB column values that restore a narrative to its automatic default.
func narrativeResetValues(generatedText string) (finalText string, status string) {
	if strings.TrimSpace(generatedText) != "" {
		return generatedText, models.NarrativeStatusGenerated
	}
	return generatedText, models.NarrativeStatusNeedsNarrative
}

func (r *developmentNarrativeRepository) updateOrReset(c *gin.Context, requestedSchoolID *string, text string, reset bool) {
	schoolID, _, ok := resolveWriteSchoolID(c, requestedSchoolID)
	if !ok {
		return
	}
	var narrative models.DevelopmentNarrative
	if err := whereByIDOrUUID(r.DB, c.Param("id"), schoolID).First(&narrative).Error(); err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "narrative not found"})
		return
	}
	if schoolID == nil {
		schoolID = narrative.SchoolID
	}
	if actor, actorOK := resolveActor(r.DB, c); actorOK && !auth.IsAdminLike(actor.Role) {
		allowedStudent, sErr := CanAccessStudent(r.DB, actor, narrative.StudentID)
		if sErr != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to verify student authorization"})
			return
		}
		if !allowedStudent {
			c.JSON(http.StatusForbidden, gin.H{"error": "forbidden: not authorized for this student"})
			return
		}
		classID := resolveStudentActiveClassID(r.DB, schoolID, narrative.StudentID, narrative.EnrollmentID, narrative.AcademicYear, narrative.Semester)
		if !requireGradeSubjectWrite(r.DB, c, classID, narrative.BookID) {
			return
		}
	}
	if err := ensureGradeEditable(r.DB, schoolID, narrative.StudentID, narrative.AcademicYear, narrative.Semester); err != nil {
		c.JSON(http.StatusLocked, gin.H{"error": err.Error()})
		return
	}
	before := narrative
	action := "narrative_updated"
	finalText, manual, status := text, true, models.NarrativeStatusManual
	updates := map[string]interface{}{"final_text": finalText, "manually_edited": manual, "status": status}
	if reset {
		action = "narrative_reset"
		generatedText := narrative.GeneratedText
		if strings.TrimSpace(generatedText) == "" && schoolID != nil && narrative.BookID != "" && narrative.StudentID != "" {
			if computed := r.computeDefaultNarrativeForRoot(*schoolID, narrative.StudentID, narrative.BookID, narrative.AcademicYear, narrative.Semester); computed != "" {
				generatedText = computed
				updates["generated_text"] = generatedText
			}
		}
		finalText, status = narrativeResetValues(generatedText)
		manual = false
		updates["final_text"] = finalText
		updates["manually_edited"] = manual
		updates["status"] = status
		narrative.GeneratedText = generatedText
	}
	if err := r.DB.Model(&narrative).Updates(updates).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to update narrative"})
		return
	}
	narrative.FinalText, narrative.ManuallyEdited, narrative.Status = finalText, manual, status
	writeAuditLog(r.DB, c, models.AuditLog{
		SchoolID:     schoolID,
		Action:       action,
		EntityType:   "development_narrative",
		EntityID:     narrative.ID,
		StudentID:    studentIDPtr(narrative.StudentID),
		Semester:     narrative.Semester,
		AcademicYear: narrative.AcademicYear,
		BeforeJSON:   auditJSON(before),
		AfterJSON:    auditJSON(narrative),
	})
	c.JSON(http.StatusOK, gin.H{"data": narrative})
}
