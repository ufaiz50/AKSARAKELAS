package api

import (
	"fmt"
	"regexp"
	"strings"
	"testing"

	"golang-rest-api-template/pkg/database"
	"golang-rest-api-template/pkg/models"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"gorm.io/gorm"
)

// fakeUserStore is an in-memory store implementing database.Database for unit
// tests of username generation, collision resolution, and user registration.
type fakeUserStore struct {
	users            []models.User
	schools          []models.School
	auditLogs        []models.AuditLog
	failCreateErrors []error // optional queue of errors to return on Create(&models.User)
}

type fakeUserDB struct {
	store     *fakeUserStore
	whereSQL  string
	whereArgs []interface{}
	err       error
}

func newFakeUserDB(store *fakeUserStore) *fakeUserDB {
	return &fakeUserDB{store: store}
}

func (f *fakeUserDB) Offset(int) *gorm.DB                  { return &gorm.DB{} }
func (f *fakeUserDB) Limit(int) *gorm.DB                   { return &gorm.DB{} }
func (f *fakeUserDB) Find(interface{}, ...interface{}) *gorm.DB { return &gorm.DB{} }
func (f *fakeUserDB) Delete(interface{}, ...interface{}) *gorm.DB { return &gorm.DB{} }
func (f *fakeUserDB) Model(interface{}) *gorm.DB           { return &gorm.DB{} }
func (f *fakeUserDB) Updates(interface{}) *gorm.DB         { return &gorm.DB{} }
func (f *fakeUserDB) Order(interface{}) *gorm.DB           { return &gorm.DB{} }
func (f *fakeUserDB) Preload(string, ...interface{}) database.Database { return f }
func (f *fakeUserDB) Error() error                         { return f.err }
func (f *fakeUserDB) Transaction(fn func(database.Database) error) error {
	return fn(f)
}

func (f *fakeUserDB) Where(query interface{}, args ...interface{}) database.Database {
	q, _ := query.(string)
	return &fakeUserDB{
		store:     f.store,
		whereSQL:  q,
		whereArgs: args,
	}
}

func (f *fakeUserDB) First(dest interface{}, _ ...interface{}) database.Database {
	res := &fakeUserDB{store: f.store, err: gorm.ErrRecordNotFound}
	switch d := dest.(type) {
	case *models.User:
		if len(f.whereArgs) == 1 {
			target, _ := f.whereArgs[0].(string)
			qLower := strings.ToLower(f.whereSQL)
			for _, u := range f.store.users {
				if strings.Contains(qLower, "lower(username)") {
					if strings.EqualFold(u.Username, target) {
						*d = u
						res.err = nil
						return res
					}
				} else if strings.Contains(qLower, "username") {
					if u.Username == target {
						*d = u
						res.err = nil
						return res
					}
				}
			}
		}
	case *models.School:
		if len(f.whereArgs) == 1 {
			target, _ := f.whereArgs[0].(string)
			for _, s := range f.store.schools {
				if s.ID == target {
					*d = s
					res.err = nil
					return res
				}
			}
		}
	}
	return res
}

func (f *fakeUserDB) Create(value interface{}) *gorm.DB {
	switch v := value.(type) {
	case *models.User:
		if len(f.store.failCreateErrors) > 0 {
			err := f.store.failCreateErrors[0]
			f.store.failCreateErrors = f.store.failCreateErrors[1:]
			if err != nil {
				return &gorm.DB{Error: err}
			}
		}
		for _, existing := range f.store.users {
			if strings.EqualFold(existing.Username, v.Username) {
				return &gorm.DB{Error: fmt.Errorf("ERROR: duplicate key value violates unique constraint (SQLSTATE 23505)")}
			}
		}
		if v.ID == "" {
			v.ID = uuid.NewString()
		}
		f.store.users = append(f.store.users, *v)
		return &gorm.DB{}
	case *models.AuditLog:
		if v.ID == "" {
			v.ID = uuid.NewString()
		}
		f.store.auditLogs = append(f.store.auditLogs, *v)
		return &gorm.DB{}
	default:
		return &gorm.DB{}
	}
}

func TestGenerateUsernameCandidates(t *testing.T) {
	longWordA := strings.Repeat("a", 30)
	longWordB := strings.Repeat("b", 20)
	word44 := strings.Repeat("x", 44)

	cases := []struct {
		name      string
		input     string
		want      []string
		wantError bool
	}{
		{
			name:  "single_word",
			input: "Fatimah",
			want:  []string{"fatimah"},
		},
		{
			name:  "two_words",
			input: "Siti Aminah",
			want:  []string{"siti.aminah"},
		},
		{
			name:  "three_words_with_middle_fallback",
			input: "Siti Nur Aminah",
			want:  []string{"siti.aminah", "siti.nur.aminah"},
		},
		{
			name:  "four_words_with_full_fallback",
			input: "Raden Ajeng Kartini Putri",
			want:  []string{"raden.putri", "raden.ajeng.kartini.putri"},
		},
		{
			name:  "comma_degree_spd",
			input: "Siti Muslikhah, S.Pd",
			want:  []string{"siti.muslikhah"},
		},
		{
			name:  "comma_degree_spdi_mpd",
			input: "Siti Aminah, S.Pd.I, M.Pd",
			want:  []string{"siti.aminah"},
		},
		{
			name:  "prefix_hj",
			input: "Hj. Siti Aminah",
			want:  []string{"siti.aminah"},
		},
		{
			name:  "prefix_hj_without_dot_and_space",
			input: "Hj Siti Aminah",
			want:  []string{"siti.aminah"},
		},
		{
			name:  "prefix_drs_and_h",
			input: "Drs. H. Budi Santoso",
			want:  []string{"budi.santoso"},
		},
		{
			name:  "multiple_prefixes_prof_dr_ir",
			input: "Prof. Dr. Ir. Joko Widodo",
			want:  []string{"joko.widodo"},
		},
		{
			name:  "prefix_ustadzah_dra_ibu_pak",
			input: "Ustadzah Dra. Ibu Aisyah Rahma",
			want:  []string{"aisyah.rahma"},
		},
		{
			name:  "prefix_bpk_ny_kh",
			input: "KH. Hasyim Asy'ari",
			want:  []string{"hasyim.asyari"},
		},
		{
			name:  "does_not_strip_prefix_from_real_names",
			input: "Budi Drajat",
			want:  []string{"budi.drajat"},
		},
		{
			name:  "does_not_strip_h_from_hasan",
			input: "Hasan Irawan",
			want:  []string{"hasan.irawan"},
		},
		{
			name:  "trailing_degree_without_comma_spd",
			input: "Siti Aminah S.Pd",
			want:  []string{"siti.aminah"},
		},
		{
			name:  "trailing_degree_without_comma_spdaud_and_gr",
			input: "Siti Aminah S.Pd.AUD Gr.",
			want:  []string{"siti.aminah"},
		},
		{
			name:  "trailing_multiple_degrees_without_comma",
			input: "Ahmad Fauzi S.Pd.I M.Pd",
			want:  []string{"ahmad.fauzi"},
		},
		{
			name:  "combined_prefix_trailing_degree_and_comma",
			input: "Hj. Dra. Siti Nur Haliza S.Pd., M.Pd",
			want:  []string{"siti.haliza", "siti.nur.haliza"},
		},
		{
			name:  "ascii_and_curly_apostrophes",
			input: "Syafi\u2019i Ma'arif",
			want:  []string{"syafii.maarif"},
		},
		{
			name:  "punctuation_replaced_with_space",
			input: "Siti Nur-Haliza",
			want:  []string{"siti.haliza", "siti.nur.haliza"},
		},
		{
			name:      "empty_string",
			input:     "",
			wantError: true,
		},
		{
			name:      "whitespace_only",
			input:     "   \t\n ",
			wantError: true,
		},
		{
			name:      "titles_and_degrees_only",
			input:     "Hj. Drs., S.Pd.I",
			wantError: true,
		},
		{
			name:      "symbols_only",
			input:     "--- !!! ???",
			wantError: true,
		},
		{
			name:  "long_name_truncated_to_45_chars",
			input: longWordA + " " + longWordB,
			want:  []string{(longWordA + "." + longWordB)[:45]},
		},
		{
			name:  "long_name_truncation_strips_trailing_dot",
			input: word44 + " budi",
			want:  []string{word44},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := GenerateUsernameCandidates(tc.input)
			if tc.wantError {
				assert.ErrorIs(t, err, ErrInvalidFullNameForUsername)
				assert.Nil(t, got)
				return
			}
			if !assert.NoError(t, err) {
				t.FailNow()
			}
			assert.Equal(t, tc.want, got)
			for _, cand := range got {
				assert.LessOrEqual(t, len(cand), maxUsernameBaseLen)
				assert.False(t, strings.HasSuffix(cand, "."), "candidate %q must not end with dot", cand)
			}
		})
	}
}

func TestResolveUniqueUsername(t *testing.T) {
	schoolA := "11111111-1111-1111-1111-111111111111"
	schoolB := "22222222-2222-2222-2222-222222222222"

	t.Run("no_collision_returns_first_candidate", func(t *testing.T) {
		store := &fakeUserStore{}
		got, err := ResolveUniqueUsername(newFakeUserDB(store), []string{"siti.aminah", "siti.nur.aminah"}, nil)
		if !assert.NoError(t, err) {
			t.FailNow()
		}
		assert.Equal(t, "siti.aminah", got)
	})

	t.Run("three_word_cross_school_collision_falls_back_to_middle_name", func(t *testing.T) {
		store := &fakeUserStore{
			users: []models.User{
				{Username: "siti.aminah", SchoolID: &schoolB},
			},
		}
		got, err := ResolveUniqueUsername(newFakeUserDB(store), []string{"siti.aminah", "siti.nur.aminah"}, nil)
		if !assert.NoError(t, err) {
			t.FailNow()
		}
		assert.Equal(t, "siti.nur.aminah", got)
	})

	t.Run("numeric_suffix_2_and_3_when_candidates_taken", func(t *testing.T) {
		store := &fakeUserStore{
			users: []models.User{
				{Username: "Siti.Aminah", SchoolID: &schoolB}, // case-insensitive global match
				{Username: "siti.nur.aminah", SchoolID: &schoolA},
			},
		}
		got2, err := ResolveUniqueUsername(newFakeUserDB(store), []string{"siti.aminah", "siti.nur.aminah"}, nil)
		if !assert.NoError(t, err) {
			t.FailNow()
		}
		assert.Equal(t, "siti.aminah2", got2)

		store.users = append(store.users, models.User{Username: "siti.aminah2", SchoolID: &schoolA})
		got3, err := ResolveUniqueUsername(newFakeUserDB(store), []string{"siti.aminah", "siti.nur.aminah"}, nil)
		if !assert.NoError(t, err) {
			t.FailNow()
		}
		assert.Equal(t, "siti.aminah3", got3)
	})

	t.Run("random_4_digit_fallback_when_2_to_99_exhausted", func(t *testing.T) {
		store := &fakeUserStore{
			users: []models.User{{Username: "fatimah", SchoolID: &schoolA}},
		}
		for i := 2; i <= 99; i++ {
			store.users = append(store.users, models.User{
				Username: fmt.Sprintf("fatimah%d", i),
				SchoolID: &schoolB,
			})
		}

		got, err := ResolveUniqueUsername(newFakeUserDB(store), []string{"fatimah"}, nil)
		if !assert.NoError(t, err) {
			t.FailNow()
		}
		assert.Regexp(t, regexp.MustCompile(`^fatimah[1-9][0-9]{3}$`), got)
	})
}
