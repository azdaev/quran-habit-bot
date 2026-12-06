package reading

import (
	"testing"

	"github.com/azdaev/quran-habit-bot/internal/model"
)

func TestValidatePageNumber(t *testing.T) {
	s := NewService(nil)

	tests := []struct {
		name    string
		page    int
		wantErr bool
	}{
		{
			name:    "valid page number - minimum",
			page:    1,
			wantErr: false,
		},
		{
			name:    "valid page number - maximum",
			page:    604,
			wantErr: false,
		},
		{
			name:    "valid page number - middle",
			page:    300,
			wantErr: false,
		},
		{
			name:    "invalid page number - zero",
			page:    0,
			wantErr: true,
		},
		{
			name:    "invalid page number - negative",
			page:    -1,
			wantErr: true,
		},
		{
			name:    "invalid page number - too large",
			page:    605,
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := s.ValidatePageNumber(tt.page)
			if (err != nil) != tt.wantErr {
				t.Errorf("ValidatePageNumber() error = %v, wantErr %v", err, tt.wantErr)
			}
		})
	}
}

func TestValidatePagesPerPrayer(t *testing.T) {
	s := NewService(nil)

	tests := []struct {
		name    string
		pages   int
		wantErr bool
	}{
		{
			name:    "valid pages per prayer - minimum",
			pages:   1,
			wantErr: false,
		},
		{
			name:    "valid pages per prayer - maximum",
			pages:   10,
			wantErr: false,
		},
		{
			name:    "valid pages per prayer - middle",
			pages:   5,
			wantErr: false,
		},
		{
			name:    "invalid pages per prayer - zero",
			pages:   0,
			wantErr: true,
		},
		{
			name:    "invalid pages per prayer - negative",
			pages:   -1,
			wantErr: true,
		},
		{
			name:    "invalid pages per prayer - too large",
			pages:   31,
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := s.ValidatePagesPerPrayer(tt.pages)
			if (err != nil) != tt.wantErr {
				t.Errorf("ValidatePagesPerPrayer() error = %v, wantErr %v", err, tt.wantErr)
			}
		})
	}
}

func TestGetPagesToRead(t *testing.T) {
	s := NewService(nil)

	tests := []struct {
		name string
		user *model.User
		want []int
	}{
		{
			name: "single page",
			user: &model.User{
				LastPage:       1,
				PagesPerPrayer: 1,
			},
			want: []int{1},
		},
		{
			name: "multiple pages",
			user: &model.User{
				LastPage:       1,
				PagesPerPrayer: 3,
			},
			want: []int{1, 2, 3},
		},
		{
			name: "pages at the end of Quran",
			user: &model.User{
				LastPage:       603,
				PagesPerPrayer: 5,
			},
			want: []int{603, 604},
		},
		{
			name: "last page exactly",
			user: &model.User{
				LastPage:       604,
				PagesPerPrayer: 1,
			},
			want: []int{604},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := s.GetPagesToRead(tt.user)
			if len(got) != len(tt.want) {
				t.Errorf("GetPagesToRead() = %v, want %v", got, tt.want)
				return
			}
			for i := range got {
				if got[i] != tt.want[i] {
					t.Errorf("GetPagesToRead() = %v, want %v", got, tt.want)
					return
				}
			}
		})
	}
}

func TestCalculateDaysToComplete(t *testing.T) {
	s := NewService(nil)

	tests := []struct {
		name string
		user *model.User
		want int
	}{
		{
			name: "1 page per prayer from start",
			user: &model.User{
				LastPage:       1,
				PagesPerPrayer: 1,
			},
			want: 120, // 604 / (1 * 5) = 120.8 -> 120
		},
		{
			name: "2 pages per prayer from start",
			user: &model.User{
				LastPage:       1,
				PagesPerPrayer: 2,
			},
			want: 60, // 604 / (2 * 5) = 60.4 -> 60
		},
		{
			name: "zero pages per prayer",
			user: &model.User{
				LastPage:       1,
				PagesPerPrayer: 0,
			},
			want: 0,
		},
		{
			name: "near the end",
			user: &model.User{
				LastPage:       600,
				PagesPerPrayer: 2,
			},
			want: 1, // minimum 1 day
		},
		{
			name: "last page",
			user: &model.User{
				LastPage:       604,
				PagesPerPrayer: 1,
			},
			want: 1,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := s.CalculateDaysToComplete(tt.user)
			if got != tt.want {
				t.Errorf("CalculateDaysToComplete() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestGetRemainingPages(t *testing.T) {
	s := NewService(nil)

	tests := []struct {
		name string
		user *model.User
		want int
	}{
		{
			name: "at the beginning",
			user: &model.User{
				LastPage: 1,
			},
			want: 604,
		},
		{
			name: "in the middle",
			user: &model.User{
				LastPage: 300,
			},
			want: 305,
		},
		{
			name: "near the end",
			user: &model.User{
				LastPage: 600,
			},
			want: 5,
		},
		{
			name: "at the last page",
			user: &model.User{
				LastPage: 604,
			},
			want: 1,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := s.GetRemainingPages(tt.user)
			if got != tt.want {
				t.Errorf("GetRemainingPages() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestIsUserConfigured(t *testing.T) {
	s := NewService(nil)

	tests := []struct {
		name       string
		user       *model.User
		wantOk     bool
		wantReason string
	}{
		{
			name: "fully configured user",
			user: &model.User{
				LastPage:       100,
				PagesPerPrayer: 2,
			},
			wantOk:     true,
			wantReason: "",
		},
		{
			name: "pages per prayer not set",
			user: &model.User{
				LastPage:       100,
				PagesPerPrayer: 0,
			},
			wantOk:     false,
			wantReason: "pages_per_prayer_not_set",
		},
		{
			name: "last page not set",
			user: &model.User{
				LastPage:       0,
				PagesPerPrayer: 2,
			},
			wantOk:     false,
			wantReason: "current_page_not_set",
		},
		{
			name: "nothing configured",
			user: &model.User{
				LastPage:       0,
				PagesPerPrayer: 0,
			},
			wantOk:     false,
			wantReason: "pages_per_prayer_not_set",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			gotOk, gotReason := s.IsUserConfigured(tt.user)
			if gotOk != tt.wantOk {
				t.Errorf("IsUserConfigured() gotOk = %v, want %v", gotOk, tt.wantOk)
			}
			if gotReason != tt.wantReason {
				t.Errorf("IsUserConfigured() gotReason = %v, want %v", gotReason, tt.wantReason)
			}
		})
	}
}
