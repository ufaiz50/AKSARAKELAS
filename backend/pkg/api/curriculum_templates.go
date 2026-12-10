package api

import (
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"golang-rest-api-template/pkg/database"
	"golang-rest-api-template/pkg/models"
)

type curriculumTemplateRepository struct{ DB database.Database }

func NewCurriculumTemplateRepository(db database.Database) *curriculumTemplateRepository {
	return &curriculumTemplateRepository{DB: db}
}

func (r *curriculumTemplateRepository) List(c *gin.Context) {
	schoolID, role, ok := requireTenant(c)
	if !ok {
		return
	}
	if role == "super_admin" && schoolID == nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "school_id is required for super_admin reads"})
		return
	}
	var templates []models.CurriculumTemplate
	q := r.DB.Model(&models.CurriculumTemplate{}).Where("is_active = ?", true)
	if schoolID == nil {
		q = q.Where("school_id IS NULL")
	} else {
		q = q.Where("school_id IS NULL OR school_id = ?", *schoolID)
	}
	if err := q.Order("code asc, version desc").Find(&templates).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to fetch curriculum templates"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"data": templates})
}

func (r *curriculumTemplateRepository) Find(c *gin.Context) {
	schoolID, role, ok := requireTenant(c)
	if !ok {
		return
	}
	if role == "super_admin" && schoolID == nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "school_id is required for super_admin reads"})
		return
	}
	var template models.CurriculumTemplate
	q := r.DB.Where("id = ?", c.Param("id"))
	if schoolID == nil {
		q = q.Where("school_id IS NULL")
	} else {
		q = q.Where("school_id IS NULL OR school_id = ?", *schoolID)
	}
	if err := q.First(&template).Error(); err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "curriculum template not found"})
		return
	}
	var nodes []models.CurriculumTemplateNode
	if err := r.DB.Where("template_id = ?", template.ID).Order("created_at asc").Find(&nodes).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to fetch template nodes"})
		return
	}
	template.Nodes = buildCurriculumNodeTree(nodes)
	c.JSON(http.StatusOK, gin.H{"data": template})
}

func buildCurriculumNodeTree(nodes []models.CurriculumTemplateNode) []models.CurriculumTemplateNode {
	children := map[string][]models.CurriculumTemplateNode{}
	for _, node := range nodes {
		key := ""
		if node.ParentID != nil {
			key = *node.ParentID
		}
		children[key] = append(children[key], node)
	}
	var attach func(models.CurriculumTemplateNode) models.CurriculumTemplateNode
	attach = func(node models.CurriculumTemplateNode) models.CurriculumTemplateNode {
		for _, child := range children[node.ID] {
			node.Children = append(node.Children, attach(child))
		}
		return node
	}
	roots := make([]models.CurriculumTemplateNode, 0, len(children[""]))
	for _, root := range children[""] {
		roots = append(roots, attach(root))
	}
	return roots
}

func (r *curriculumTemplateRepository) Apply(c *gin.Context) {
	var input models.ApplyCurriculumTemplate
	if err := c.ShouldBindJSON(&input); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	schoolID, _, ok := resolveWriteSchoolID(c, input.SchoolID)
	if !ok || schoolID == nil {
		if ok {
			c.JSON(http.StatusBadRequest, gin.H{"error": "school_id is required"})
		}
		return
	}
	var template models.CurriculumTemplate
	templateQuery := r.DB.Where("id = ? AND is_active = ?", c.Param("id"), true).Where("school_id IS NULL OR school_id = ?", *schoolID)
	if err := templateQuery.First(&template).Error(); err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "curriculum template not found"})
		return
	}
	if input.ClassID != nil {
		var class models.Class
		if err := r.DB.Where("id = ? AND school_id = ?", *input.ClassID, *schoolID).First(&class).Error(); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "class not found in selected school"})
			return
		}
	}
	var existing int64
	dup := r.DB.Model(&models.CurriculumApplication{}).Where("template_id = ? AND school_id = ? AND academic_year = ? AND semester = ?", template.ID, *schoolID, input.AcademicYear, input.Semester)
	if input.ClassID == nil {
		dup = dup.Where("class_id IS NULL")
	} else {
		dup = dup.Where("class_id = ?", *input.ClassID)
	}
	dup.Count(&existing)
	if existing > 0 {
		c.JSON(http.StatusConflict, gin.H{"error": "template has already been applied to this scope"})
		return
	}

	application := models.CurriculumApplication{TemplateID: template.ID, SchoolID: *schoolID, ClassID: input.ClassID, AcademicYear: input.AcademicYear, Semester: input.Semester}
	if err := r.DB.Create(&application).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to create curriculum application"})
		return
	}
	var nodes []models.CurriculumTemplateNode
	if err := r.DB.Where("template_id = ? AND semester IN (0, ?)", template.ID, input.Semester).Order("created_at asc").Find(&nodes).Error; err != nil {
		_ = r.DB.Delete(&application).Error
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to load template nodes"})
		return
	}
	bookIDs := map[string]string{}
	assessmentTypes := map[string]string{}
	var types []models.AssessmentType
	if err := r.DB.Where("category != '' AND (school_id IS NULL OR school_id = ?)", *schoolID).Order("school_id IS NULL ASC, id ASC").Find(&types).Error; err != nil {
		_ = r.DB.Where("application_id = ?", application.ID).Delete(&models.Book{}).Error
		_ = r.DB.Delete(&application).Error
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to load assessment types"})
		return
	}
	for _, assessmentType := range types {
		// Query order puts selected-school rows before global fallbacks.
		if _, exists := assessmentTypes[assessmentType.Category]; !exists {
			assessmentTypes[assessmentType.Category] = assessmentType.ID
		}
	}
	created := 0
	for _, node := range nodes {
		var parentID *string
		if node.ParentID != nil {
			id, found := bookIDs[*node.ParentID]
			if !found {
				continue
			}
			parentID = &id
		}
		var assessmentTypeID *string
		if id := assessmentTypes[node.Category]; id != "" {
			assessmentTypeID = &id
		}
		book := models.Book{Title: node.Title, Author: "template:" + template.Code + "@" + template.Version, SchoolID: schoolID, ClassID: input.ClassID, ParentID: parentID, Code: node.Code, Category: node.Category, NodeType: node.NodeType, OrderNo: node.OrderNo, Semester: input.Semester, Phase: node.Phase, ReportVisible: node.ReportVisible, NarrativeTemplate: node.NarrativeTemplate, AssessmentTypeID: assessmentTypeID, TemplateNodeID: &node.ID, ApplicationID: &application.ID}
		if err := r.DB.Create(&book).Error; err != nil {
			_ = r.DB.Where("application_id = ?", application.ID).Delete(&models.Book{}).Error
			_ = r.DB.Delete(&application).Error
			c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to apply curriculum template; changes were rolled back"})
			return
		}
		bookIDs[node.ID] = book.ID
		created++
	}
	if input.ClassID != nil {
		group := models.AssessmentGroup{SchoolID: schoolID, ClassID: *input.ClassID, Name: template.Name + " v" + template.Version}
		if err := r.DB.Create(&group).Error; err != nil {
			_ = r.DB.Where("application_id = ?", application.ID).Delete(&models.Book{}).Error
			_ = r.DB.Delete(&application).Error
			c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to create template assessment group"})
			return
		}
		hasChildren := map[string]bool{}
		for _, node := range nodes {
			if node.ParentID != nil {
				hasChildren[*node.ParentID] = true
			}
		}
		for _, node := range nodes {
			if node.ParentID != nil && hasChildren[node.ID] {
				continue
			}
			bookID := bookIDs[node.ID]
			if bookID == "" {
				continue
			}
			join := models.AssessmentGroupSubject{AssessmentGroupID: group.ID, BookID: bookID}
			if err := r.DB.Create(&join).Error; err != nil {
				_ = r.DB.Where("assessment_group_id = ?", group.ID).Delete(&models.AssessmentGroupSubject{}).Error
				_ = r.DB.Delete(&group).Error
				_ = r.DB.Where("application_id = ?", application.ID).Delete(&models.Book{}).Error
				_ = r.DB.Delete(&application).Error
				c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to assign template subjects"})
				return
			}
		}
	}
	c.JSON(http.StatusCreated, gin.H{"data": application, "created_subjects": created, "template_version": template.Version})
}

// CurriculumNodeInput describes one template node in create/update payloads.
// Nodes may be sent flat (parent_id references another node's id in the payload,
// or an existing node id of the template) or nested via children.
type CurriculumNodeInput struct {
	ID                string                `json:"id"`
	ParentID          *string               `json:"parent_id"`
	Code              string                `json:"code"`
	Title             string                `json:"title"`
	Category          string                `json:"category"`
	NodeType          string                `json:"node_type"`
	OrderNo           int                   `json:"order_no"`
	Semester          int                   `json:"semester"`
	Phase             string                `json:"phase"`
	ReportVisible     *bool                 `json:"report_visible"`
	NarrativeTemplate string                `json:"narrative_template"`
	SourceSheet       string                `json:"source_sheet"`
	Children          []CurriculumNodeInput `json:"children"`
}

type CurriculumTemplateInput struct {
	SchoolID *string                `json:"school_id"`
	Code     string                 `json:"code"`
	Name     string                 `json:"name"`
	Version  string                 `json:"version"`
	Phase    string                 `json:"phase"`
	Source   string                 `json:"source"`
	IsActive *bool                  `json:"is_active"`
	Nodes    *[]CurriculumNodeInput `json:"nodes"`
}

type flatCurriculumNode struct {
	key       string
	parentKey string
	input     CurriculumNodeInput
}

func flattenCurriculumNodes(nodes []CurriculumNodeInput, parentKey string, counter *int, out *[]flatCurriculumNode) {
	for _, node := range nodes {
		key := strings.TrimSpace(node.ID)
		if key == "" {
			*counter++
			key = fmt.Sprintf("__auto_%d", *counter)
		}
		pk := parentKey
		if pk == "" && node.ParentID != nil {
			pk = strings.TrimSpace(*node.ParentID)
		}
		*out = append(*out, flatCurriculumNode{key: key, parentKey: pk, input: node})
		flattenCurriculumNodes(node.Children, key, counter, out)
	}
}

// prepareCurriculumNodes validates nodes and returns them in parent-first order.
// Returns a human-readable validation message when invalid.
func prepareCurriculumNodes(nodes []CurriculumNodeInput) ([]flatCurriculumNode, string) {
	var flat []flatCurriculumNode
	counter := 0
	flattenCurriculumNodes(nodes, "", &counter, &flat)
	index := map[string]int{}
	codes := map[string]bool{}
	for i := range flat {
		n := &flat[i]
		if _, dup := index[n.key]; dup {
			return nil, "duplicate node id in payload: " + n.key
		}
		index[n.key] = i
		code, msg := normalizeMasterCode(n.input.Code)
		if msg != "" {
			return nil, "node " + msg
		}
		if codes[code] {
			return nil, "duplicate node code in payload: " + code
		}
		codes[code] = true
		n.input.Code = code
		n.input.Title = sanitizeMasterText(n.input.Title)
		if n.input.Title == "" {
			return nil, "node title is required (code " + code + ")"
		}
		n.input.Category = strings.TrimSpace(n.input.Category)
		n.input.NodeType = strings.TrimSpace(n.input.NodeType)
		if n.input.Category == "" || n.input.NodeType == "" {
			return nil, "node category and node_type are required (code " + code + ")"
		}
		if n.input.Semester < 0 || n.input.Semester > 2 {
			return nil, "node semester must be 0, 1 or 2 (code " + code + ")"
		}
		n.input.Phase = strings.TrimSpace(n.input.Phase)
		n.input.NarrativeTemplate = sanitizeMasterText(n.input.NarrativeTemplate)
		n.input.SourceSheet = sanitizeMasterText(n.input.SourceSheet)
	}
	for _, n := range flat {
		if n.parentKey == "" {
			continue
		}
		if _, ok := index[n.parentKey]; !ok {
			return nil, "parent_id does not reference a node in payload (code " + n.input.Code + ")"
		}
	}
	// Topological order (parents first); detect cycles.
	ordered := make([]flatCurriculumNode, 0, len(flat))
	state := map[string]int{}
	var visit func(key string) bool
	visit = func(key string) bool {
		switch state[key] {
		case 2:
			return true
		case 1:
			return false
		}
		state[key] = 1
		n := flat[index[key]]
		if n.parentKey != "" && !visit(n.parentKey) {
			return false
		}
		state[key] = 2
		ordered = append(ordered, n)
		return true
	}
	for _, n := range flat {
		if !visit(n.key) {
			return nil, "node hierarchy contains a cycle"
		}
	}
	return ordered, ""
}

func (in *CurriculumTemplateInput) normalize() string {
	code, msg := normalizeMasterCode(in.Code)
	if msg != "" {
		return msg
	}
	in.Code = code
	name, msg := normalizeMasterName(in.Name, 255)
	if msg != "" {
		return msg
	}
	in.Name = name
	in.Version = strings.TrimSpace(in.Version)
	if in.Version == "" || len(in.Version) > 40 {
		return "version is required (max 40 characters)"
	}
	in.Phase = strings.TrimSpace(in.Phase)
	if in.Phase == "" || len(in.Phase) > 30 {
		return "phase is required (max 30 characters)"
	}
	in.Source = sanitizeMasterText(in.Source)
	if len(in.Source) > 255 {
		return "source is too long"
	}
	return ""
}

// persistCurriculumNodes upserts nodes inside tx, reusing ids that already
// belong to the template (preserves books.template_node_id links) and deleting
// nodes absent from the payload.
func persistCurriculumNodes(tx database.Database, template models.CurriculumTemplate, nodes []flatCurriculumNode) error {
	var existing []models.CurriculumTemplateNode
	if err := tx.Where("template_id = ?", template.ID).Find(&existing).Error; err != nil {
		return err
	}
	existingIDs := map[string]bool{}
	for _, e := range existing {
		existingIDs[e.ID] = true
	}
	resolved := map[string]string{}
	for _, n := range nodes {
		if existingIDs[n.key] {
			resolved[n.key] = n.key
		} else {
			resolved[n.key] = uuid.NewString()
		}
	}
	retained := make([]string, 0, len(nodes))
	for _, n := range nodes {
		id := resolved[n.key]
		var parentID *string
		if n.parentKey != "" {
			pid := resolved[n.parentKey]
			parentID = &pid
		}
		visible := true
		if n.input.ReportVisible != nil {
			visible = *n.input.ReportVisible
		}
		phase := n.input.Phase
		if phase == "" {
			phase = template.Phase
		}
		retained = append(retained, id)
		if existingIDs[id] {
			updates := map[string]interface{}{"parent_id": parentID, "code": n.input.Code, "title": n.input.Title, "category": n.input.Category, "node_type": n.input.NodeType, "order_no": n.input.OrderNo, "semester": n.input.Semester, "phase": phase, "report_visible": visible, "narrative_template": n.input.NarrativeTemplate, "source_sheet": n.input.SourceSheet}
			if err := tx.Model(&models.CurriculumTemplateNode{}).Where("id = ? AND template_id = ?", id, template.ID).Updates(updates).Error; err != nil {
				return err
			}
			continue
		}
		node := models.CurriculumTemplateNode{UUIDPrimaryKey: models.UUIDPrimaryKey{ID: id}, TemplateID: template.ID, ParentID: parentID, Code: n.input.Code, Title: n.input.Title, Category: n.input.Category, NodeType: n.input.NodeType, OrderNo: n.input.OrderNo, Semester: n.input.Semester, Phase: phase, ReportVisible: visible, NarrativeTemplate: n.input.NarrativeTemplate, SourceSheet: n.input.SourceSheet}
		if err := tx.Create(&node).Error; err != nil {
			return err
		}
	}
	del := tx.Where("template_id = ?", template.ID)
	if len(retained) > 0 {
		del = del.Where("id NOT IN ?", retained)
	}
	return del.Delete(&models.CurriculumTemplateNode{}).Error
}

func (r *curriculumTemplateRepository) loadTemplateWithNodes(template models.CurriculumTemplate) models.CurriculumTemplate {
	var nodes []models.CurriculumTemplateNode
	r.DB.Where("template_id = ?", template.ID).Order("order_no asc").Find(&nodes)
	template.Nodes = buildCurriculumNodeTree(nodes)
	return template
}

func (r *curriculumTemplateRepository) versionTaken(schoolID, code, version, excludeID string) bool {
	var dup models.CurriculumTemplate
	q := r.DB.Where("school_id = ? AND code = ? AND version = ?", schoolID, code, version)
	if excludeID != "" {
		q = q.Where("id <> ?", excludeID)
	}
	return q.First(&dup).Error() == nil
}

func (r *curriculumTemplateRepository) Create(c *gin.Context) {
	var input CurriculumTemplateInput
	if err := c.ShouldBindJSON(&input); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	schoolID, ok := requireWriteSchoolScope(c, input.SchoolID)
	if !ok {
		return
	}
	if msg := input.normalize(); msg != "" {
		c.JSON(http.StatusUnprocessableEntity, gin.H{"error": msg})
		return
	}
	var nodes []flatCurriculumNode
	if input.Nodes != nil {
		var msg string
		if nodes, msg = prepareCurriculumNodes(*input.Nodes); msg != "" {
			c.JSON(http.StatusUnprocessableEntity, gin.H{"error": msg})
			return
		}
	}
	if r.versionTaken(schoolID, input.Code, input.Version, "") {
		c.JSON(http.StatusConflict, gin.H{"error": "template code and version already exist in this school"})
		return
	}
	active := true
	if input.IsActive != nil {
		active = *input.IsActive
	}
	sid := schoolID
	now := time.Now()
	template := models.CurriculumTemplate{SchoolID: &sid, Code: input.Code, Name: input.Name, Version: input.Version, Phase: input.Phase, Source: input.Source, IsActive: active}
	if active {
		template.PublishedAt = &now
	}
	err := r.DB.Transaction(func(tx database.Database) error {
		if err := tx.Create(&template).Error; err != nil {
			return err
		}
		return persistCurriculumNodes(tx, template, nodes)
	})
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to create curriculum template; changes were rolled back"})
		return
	}
	auditMasterData(r.DB, c, schoolID, "curriculum_template_created", "curriculum_template", template.ID, nil, map[string]interface{}{"code": template.Code, "version": template.Version, "node_count": len(nodes)})
	c.JSON(http.StatusCreated, gin.H{"data": r.loadTemplateWithNodes(template)})
}

func (r *curriculumTemplateRepository) Update(c *gin.Context) {
	var input CurriculumTemplateInput
	if err := c.ShouldBindJSON(&input); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	schoolID, ok := requireWriteSchoolScope(c, input.SchoolID)
	if !ok {
		return
	}
	var template models.CurriculumTemplate
	if err := whereByIDOrUUID(r.DB, c.Param("id"), &schoolID).First(&template).Error(); err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "curriculum template not found"})
		return
	}
	if msg := input.normalize(); msg != "" {
		c.JSON(http.StatusUnprocessableEntity, gin.H{"error": msg})
		return
	}
	var nodes []flatCurriculumNode
	if input.Nodes != nil {
		var msg string
		if nodes, msg = prepareCurriculumNodes(*input.Nodes); msg != "" {
			c.JSON(http.StatusUnprocessableEntity, gin.H{"error": msg})
			return
		}
	}
	if r.versionTaken(schoolID, input.Code, input.Version, template.ID) {
		c.JSON(http.StatusConflict, gin.H{"error": "template code and version already exist in this school"})
		return
	}
	before := template
	template.Code, template.Name, template.Version, template.Phase, template.Source = input.Code, input.Name, input.Version, input.Phase, input.Source
	if input.IsActive != nil {
		template.IsActive = *input.IsActive
	}
	err := r.DB.Transaction(func(tx database.Database) error {
		updates := map[string]interface{}{"code": template.Code, "name": template.Name, "version": template.Version, "phase": template.Phase, "source": template.Source, "is_active": template.IsActive}
		if err := tx.Model(&models.CurriculumTemplate{}).Where("id = ? AND school_id = ?", template.ID, schoolID).Updates(updates).Error; err != nil {
			return err
		}
		if input.Nodes != nil {
			return persistCurriculumNodes(tx, template, nodes)
		}
		return nil
	})
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to update curriculum template; changes were rolled back"})
		return
	}
	auditMasterData(r.DB, c, schoolID, "curriculum_template_updated", "curriculum_template", template.ID, before, map[string]interface{}{"code": template.Code, "version": template.Version, "node_count": len(nodes), "nodes_replaced": input.Nodes != nil})
	c.JSON(http.StatusOK, gin.H{"data": r.loadTemplateWithNodes(template)})
}

func (r *curriculumTemplateRepository) Delete(c *gin.Context) {
	schoolID, ok := requireSchoolScope(c)
	if !ok {
		return
	}
	var template models.CurriculumTemplate
	if err := whereByIDOrUUID(r.DB, c.Param("id"), &schoolID).First(&template).Error(); err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "curriculum template not found"})
		return
	}
	var applied int64
	if err := r.DB.Model(&models.CurriculumApplication{}).Where("template_id = ?", template.ID).Count(&applied).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to check template usage"})
		return
	}
	if applied > 0 {
		c.JSON(http.StatusConflict, gin.H{"error": "template has been applied and cannot be deleted; deactivate it instead", "applications": applied})
		return
	}
	err := r.DB.Transaction(func(tx database.Database) error {
		if err := tx.Where("template_id = ?", template.ID).Delete(&models.CurriculumTemplateNode{}).Error; err != nil {
			return err
		}
		return tx.Where("id = ? AND school_id = ?", template.ID, schoolID).Delete(&models.CurriculumTemplate{}).Error
	})
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to delete curriculum template"})
		return
	}
	auditMasterData(r.DB, c, schoolID, "curriculum_template_deleted", "curriculum_template", template.ID, map[string]interface{}{"code": template.Code, "version": template.Version}, nil)
	c.Status(http.StatusNoContent)
}
