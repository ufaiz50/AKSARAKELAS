package api

import (
	"testing"
	"time"

	"golang-rest-api-template/pkg/auth"
	"golang-rest-api-template/pkg/models"

	"github.com/stretchr/testify/assert"
)

func seedFase1TwoSchoolStore() (*fase1MemStore, map[string]string) {
	ids := map[string]string{
		"schoolA":       "10000000-0000-0000-0000-000000000001",
		"schoolB":       "10000000-0000-0000-0000-000000000002",
		"ayA":           "20000000-0000-0000-0000-000000000001",
		"semA":          "20000000-0000-0000-0000-000000000011",
		"superAdmin":    "30000000-0000-0000-0000-000000000001",
		"adminA":        "30000000-0000-0000-0000-000000000002",
		"kepsekA":       "30000000-0000-0000-0000-000000000003",
		"waliA1":        "30000000-0000-0000-0000-000000000004",
		"guruMapelA":    "30000000-0000-0000-0000-000000000005",
		"guruMapelA2":   "30000000-0000-0000-0000-000000000015",
		"siswaUserA1":   "30000000-0000-0000-0000-000000000006",
		"orangTuaA1":    "30000000-0000-0000-0000-000000000007",
		"adminB":        "30000000-0000-0000-0000-000000000008",
		"orangTuaB":     "30000000-0000-0000-0000-000000000009",
		"classA1":       "40000000-0000-0000-0000-000000000001",
		"classA2":       "40000000-0000-0000-0000-000000000002",
		"classB1":       "40000000-0000-0000-0000-000000000003",
		"studentA1":     "50000000-0000-0000-0000-000000000001",
		"studentA2":     "50000000-0000-0000-0000-000000000002",
		"studentB1":     "50000000-0000-0000-0000-000000000003",
		"subjMathA":     "60000000-0000-0000-0000-000000000001",
		"subjMathTP1A":  "60000000-0000-0000-0000-000000000011",
		"subjBioA":      "60000000-0000-0000-0000-000000000002",
		"taA1Math":      "70000000-0000-0000-0000-000000000001",
		"taA2Bio":       "70000000-0000-0000-0000-000000000002",
		"parentLinkA1":  "80000000-0000-0000-0000-000000000001",
	}

	sA, sB := ids["schoolA"], ids["schoolB"]
	waliA1 := ids["waliA1"]
	classA1, classA2, classB1 := ids["classA1"], ids["classA2"], ids["classB1"]
	siswaUserA1 := ids["siswaUserA1"]
	subjMathA := ids["subjMathA"]
	jenjangSMA := models.JenjangSMA
	exp := time.Now().AddDate(1, 0, 0)
	grace := exp.AddDate(0, 0, 30)

	store := &fase1MemStore{
		schools: []models.School{
			{UUIDPrimaryKey: models.UUIDPrimaryKey{ID: sA}, Name: "SMA Negeri 1 Aksara", Code: "SMAN1", Jenjang: &jenjangSMA, SubscriptionStatus: models.SubscriptionStatusActive, SubscriptionExpiresAt: exp, SubscriptionGraceUntil: &grace},
			{UUIDPrimaryKey: models.UUIDPrimaryKey{ID: sB}, Name: "SMA Negeri 2 Nusantara", Code: "SMAN2", Jenjang: &jenjangSMA, SubscriptionStatus: models.SubscriptionStatusActive, SubscriptionExpiresAt: exp, SubscriptionGraceUntil: &grace},
		},
		academicYears: []models.AcademicYear{
			{UUIDPrimaryKey: models.UUIDPrimaryKey{ID: ids["ayA"]}, SchoolID: &sA, Year: "2026/2027", IsActive: true},
		},
		semesters: []models.Semester{
			{UUIDPrimaryKey: models.UUIDPrimaryKey{ID: ids["semA"]}, SchoolID: &sA, AcademicYearID: ids["ayA"], Name: "Ganjil", OrderNo: 1, IsActive: true},
		},
		users: []models.User{
			{UUIDPrimaryKey: models.UUIDPrimaryKey{ID: ids["superAdmin"]}, Username: "super.admin", Role: auth.RoleSuperAdmin},
			{UUIDPrimaryKey: models.UUIDPrimaryKey{ID: ids["adminA"]}, Username: "admin.a", SchoolID: &sA, Role: auth.RoleAdmin},
			{UUIDPrimaryKey: models.UUIDPrimaryKey{ID: ids["kepsekA"]}, Username: "kepsek.a", SchoolID: &sA, Role: auth.RoleKepsek},
			{UUIDPrimaryKey: models.UUIDPrimaryKey{ID: ids["waliA1"]}, Username: "wali.a1", SchoolID: &sA, Role: auth.RoleWaliKelas},
			{UUIDPrimaryKey: models.UUIDPrimaryKey{ID: ids["guruMapelA"]}, Username: "mapel.math", SchoolID: &sA, Role: auth.RoleGuruMapel},
			{UUIDPrimaryKey: models.UUIDPrimaryKey{ID: ids["guruMapelA2"]}, Username: "mapel.bio", SchoolID: &sA, Role: auth.RoleGuruMapel},
			{UUIDPrimaryKey: models.UUIDPrimaryKey{ID: ids["siswaUserA1"]}, Username: "siswa.a1", SchoolID: &sA, Role: auth.RoleSiswa},
			{UUIDPrimaryKey: models.UUIDPrimaryKey{ID: ids["orangTuaA1"]}, Username: "ortu.a1", SchoolID: &sA, Role: auth.RoleOrangTua},
			{UUIDPrimaryKey: models.UUIDPrimaryKey{ID: ids["adminB"]}, Username: "admin.b", SchoolID: &sB, Role: auth.RoleAdmin},
			{UUIDPrimaryKey: models.UUIDPrimaryKey{ID: ids["orangTuaB"]}, Username: "ortu.b", SchoolID: &sB, Role: auth.RoleOrangTua},
		},
		classes: []models.Class{
			{UUIDPrimaryKey: models.UUIDPrimaryKey{ID: classA1}, Name: "X-A", Level: "Kelas 10", SchoolID: &sA, HomeroomTeacherID: &waliA1},
			{UUIDPrimaryKey: models.UUIDPrimaryKey{ID: classA2}, Name: "X-B", Level: "Kelas 10", SchoolID: &sA},
			{UUIDPrimaryKey: models.UUIDPrimaryKey{ID: classB1}, Name: "X-1", Level: "Kelas 10", SchoolID: &sB},
		},
		students: []models.Student{
			{UUIDPrimaryKey: models.UUIDPrimaryKey{ID: ids["studentA1"]}, Nama: "Siswa Satu", SchoolID: &sA, ClassID: &classA1, UserID: &siswaUserA1, Status: "active"},
			{UUIDPrimaryKey: models.UUIDPrimaryKey{ID: ids["studentA2"]}, Nama: "Siswa Dua", SchoolID: &sA, ClassID: &classA2, Status: "active"},
			{UUIDPrimaryKey: models.UUIDPrimaryKey{ID: ids["studentB1"]}, Nama: "Siswa Sekolah B", SchoolID: &sB, ClassID: &classB1, Status: "active"},
		},
		books: []models.Book{
			{UUIDPrimaryKey: models.UUIDPrimaryKey{ID: subjMathA}, Title: "Matematika", SchoolID: &sA, Code: "MTK", NodeType: "subject", Phase: "E", SubjectGroup: models.SubjectGroupWajib},
			{UUIDPrimaryKey: models.UUIDPrimaryKey{ID: ids["subjMathTP1A"]}, Title: "TP 1 Aljabar", SchoolID: &sA, ParentID: &subjMathA, Code: "MTK.1", NodeType: "learning_objective", Phase: "E", SubjectGroup: models.SubjectGroupWajib},
			{UUIDPrimaryKey: models.UUIDPrimaryKey{ID: ids["subjBioA"]}, Title: "Biologi", SchoolID: &sA, Code: "BIO", NodeType: "subject", Phase: "E", SubjectGroup: models.SubjectGroupPilihan},
		},
		parentLinks: []models.ParentStudentLink{
			{UUIDPrimaryKey: models.UUIDPrimaryKey{ID: ids["parentLinkA1"]}, SchoolID: sA, ParentUserID: ids["orangTuaA1"], StudentID: ids["studentA1"], Relationship: models.RelationshipIbu, IsPrimary: true},
		},
		teachingAssignments: []models.TeachingAssignment{
			{UUIDPrimaryKey: models.UUIDPrimaryKey{ID: ids["taA1Math"]}, SchoolID: sA, AcademicYearID: ids["ayA"], SemesterID: ids["semA"], ClassID: classA1, SubjectID: subjMathA, TeacherID: ids["guruMapelA"], IsActive: true},
			{UUIDPrimaryKey: models.UUIDPrimaryKey{ID: ids["taA2Bio"]}, SchoolID: sA, AcademicYearID: ids["ayA"], SemesterID: ids["semA"], ClassID: classA2, SubjectID: ids["subjBioA"], TeacherID: ids["guruMapelA2"], IsActive: true},
		},
	}
	return store, ids
}

func TestAuthz_All7RolesMatrix(t *testing.T) {
	store, ids := seedFase1TwoSchoolStore()
	db := newFase1TestDB(store)
	sA, sB := ids["schoolA"], ids["schoolB"]

	superActor := ActorContext{UserID: ids["superAdmin"], Role: auth.RoleSuperAdmin}
	adminA := ActorContext{UserID: ids["adminA"], Role: auth.RoleAdmin, SchoolID: &sA}
	kepsekA := ActorContext{UserID: ids["kepsekA"], Role: auth.RoleKepsek, SchoolID: &sA}
	waliA1 := ActorContext{UserID: ids["waliA1"], Role: auth.RoleWaliKelas, SchoolID: &sA}
	guruMapelA := ActorContext{UserID: ids["guruMapelA"], Role: auth.RoleGuruMapel, SchoolID: &sA}
	siswaA1 := ActorContext{UserID: ids["siswaUserA1"], Role: auth.RoleSiswa, SchoolID: &sA}
	ortuA1 := ActorContext{UserID: ids["orangTuaA1"], Role: auth.RoleOrangTua, SchoolID: &sA}
	adminB := ActorContext{UserID: ids["adminB"], Role: auth.RoleAdmin, SchoolID: &sB}

	// CanAccessStudent matrix
	ok, err := CanAccessStudent(db, superActor, ids["studentB1"])
	assert.NoError(t, err)
	assert.True(t, ok, "super_admin accesses any school student")

	ok, _ = CanAccessStudent(db, adminA, ids["studentA1"])
	assert.True(t, ok)
	ok, _ = CanAccessStudent(db, adminA, ids["studentB1"])
	assert.False(t, ok, "admin A blocked from school B student")

	ok, _ = CanAccessStudent(db, kepsekA, ids["studentA2"])
	assert.True(t, ok, "kepsek reads all own-school students")
	ok, _ = CanAccessStudent(db, kepsekA, ids["studentB1"])
	assert.False(t, ok)

	ok, _ = CanAccessStudent(db, waliA1, ids["studentA1"])
	assert.True(t, ok, "wali_kelas accesses homeroom student")
	ok, _ = CanAccessStudent(db, waliA1, ids["studentA2"])
	assert.False(t, ok, "wali_kelas blocked from other class student (intra-school IDOR)")

	ok, _ = CanAccessStudent(db, guruMapelA, ids["studentA1"])
	assert.True(t, ok, "guru_mapel accesses student in assigned teaching class")
	ok, _ = CanAccessStudent(db, guruMapelA, ids["studentA2"])
	assert.False(t, ok, "guru_mapel blocked from unassigned class student")

	ok, _ = CanAccessStudent(db, siswaA1, ids["studentA1"])
	assert.True(t, ok, "siswa accesses own student record")
	ok, _ = CanAccessStudent(db, siswaA1, ids["studentA2"])
	assert.False(t, ok, "siswa blocked from another student")

	ok, _ = CanAccessStudent(db, ortuA1, ids["studentA1"])
	assert.True(t, ok, "orang_tua accesses linked child")
	ok, _ = CanAccessStudent(db, ortuA1, ids["studentA2"])
	assert.False(t, ok, "orang_tua blocked from unlinked child")

	ok, _ = CanAccessStudent(db, adminB, ids["studentA1"])
	assert.False(t, ok, "admin B blocked from school A")

	// CanAccessClass matrix
	ok, _ = CanAccessClass(db, waliA1, ids["classA1"])
	assert.True(t, ok)
	ok, _ = CanAccessClass(db, waliA1, ids["classA2"])
	assert.False(t, ok)
	ok, _ = CanAccessClass(db, guruMapelA, ids["classA1"])
	assert.True(t, ok)
	ok, _ = CanAccessClass(db, guruMapelA, ids["classA2"])
	assert.False(t, ok)
	ok, _ = CanAccessClass(db, ortuA1, ids["classA1"])
	assert.True(t, ok)
	ok, _ = CanAccessClass(db, ortuA1, ids["classA2"])
	assert.False(t, ok)

	// CanGradeSubject matrix
	ok, _ = CanGradeSubject(db, adminA, ids["classA1"], ids["subjMathA"])
	assert.True(t, ok)
	ok, _ = CanGradeSubject(db, kepsekA, ids["classA1"], ids["subjMathA"])
	assert.False(t, ok, "kepsek cannot grade")
	ok, _ = CanGradeSubject(db, siswaA1, ids["classA1"], ids["subjMathA"])
	assert.False(t, ok, "siswa cannot grade")
	ok, _ = CanGradeSubject(db, ortuA1, ids["classA1"], ids["subjMathA"])
	assert.False(t, ok, "orang_tua cannot grade")

	ok, _ = CanGradeSubject(db, guruMapelA, ids["classA1"], ids["subjMathA"])
	assert.True(t, ok, "guru_mapel can grade assigned (classA1, subjMathA)")
	ok, _ = CanGradeSubject(db, guruMapelA, ids["classA1"], ids["subjMathTP1A"])
	assert.True(t, ok, "guru_mapel can grade child TP under assigned root subject")
	ok, _ = CanGradeSubject(db, guruMapelA, ids["classA1"], ids["subjBioA"])
	assert.False(t, ok, "guru_mapel blocked from unassigned subject in same class")
	ok, _ = CanGradeSubject(db, guruMapelA, ids["classA2"], ids["subjMathA"])
	assert.False(t, ok, "guru_mapel blocked from unassigned class")
	ok, _ = CanGradeSubject(db, waliA1, ids["classA1"], ids["subjBioA"])
	assert.True(t, ok, "wali_kelas can grade homeroom class")
	ok, _ = CanGradeSubject(db, waliA1, ids["classA2"], ids["subjBioA"])
	assert.False(t, ok, "wali_kelas blocked from non-homeroom class")
}
