package models

import (
	"encoding/json"
	"time"
)

type User struct {
	ID          string    `json:"id"`
	Username    string    `json:"username"`
	Email       string    `json:"email"`
	DisplayName string    `json:"displayName"`
	Role        string    `json:"role"` // "admin" | "editor"
	CreatedAt   time.Time `json:"createdAt"`
	UpdatedAt   time.Time `json:"updatedAt"`
}

func (u *User) IsAdmin() bool {
	return u != nil && u.Role == "admin"
}

type AppSettings struct {
	SiteTitle                 string `json:"siteTitle"`
	AllowAnonymousRead        bool   `json:"allowAnonymousRead"`
	DefaultVisibility         string `json:"defaultVisibility"` // "public" | "authenticated" | "private"
	PasswordMinLength         int    `json:"passwordMinLength"`
	PasswordRequireSpecial    bool   `json:"passwordRequireSpecial"`
	OpenInternalLinksInNewTab bool   `json:"openInternalLinksInNewTab"`
	OpenExternalLinksInNewTab bool   `json:"openExternalLinksInNewTab"`
	TrashRetentionDays        int    `json:"trashRetentionDays"` // 0 keeps deleted pages forever
}

type Space struct {
	ID          string    `json:"id"`
	Slug        string    `json:"slug"`
	Name        string    `json:"name"`
	Description string    `json:"description"`
	Icon        string    `json:"icon"`
	SortMode    string    `json:"sortMode"` // "alpha" | "manual"
	PageCount   int       `json:"pageCount,omitempty"`
	CreatedBy   *string   `json:"createdBy,omitempty"`
	CreatedAt   time.Time `json:"createdAt"`
	UpdatedAt   time.Time `json:"updatedAt"`
}

type PagePermission struct {
	UserID      string `json:"userId"`
	Username    string `json:"username,omitempty"`
	DisplayName string `json:"displayName,omitempty"`
	Email       string `json:"email,omitempty"`
	CanEdit     bool   `json:"canEdit"`
}

type PageSummary struct {
	ID            string     `json:"id"`
	SpaceID       string     `json:"spaceId"`
	SpaceSlug     string     `json:"spaceSlug,omitempty"`
	SpaceName     string     `json:"spaceName,omitempty"`
	SpaceIcon     string     `json:"spaceIcon,omitempty"`
	ParentID      *string    `json:"parentId"`
	Slug          string     `json:"slug"`
	Title         string     `json:"title"`
	Visibility    string     `json:"visibility"`
	SortOrder     int        `json:"sortOrder"`
	Version       int        `json:"version"`
	HasChildren   bool       `json:"hasChildren"`
	CreatedBy     *string    `json:"createdBy,omitempty"`
	UpdatedBy     *string    `json:"updatedBy,omitempty"`
	UpdatedByName string     `json:"updatedByName,omitempty"`
	CreatedAt     time.Time  `json:"createdAt"`
	UpdatedAt     time.Time  `json:"updatedAt"`
	ViewedAt      *time.Time `json:"viewedAt,omitempty"`
	WorkedAt      *time.Time `json:"workedAt,omitempty"`     // the viewer's own last edit
	BookmarkedAt  *time.Time `json:"bookmarkedAt,omitempty"` // when the viewer saved it for later
}

type PageTreeNode struct {
	ID         string          `json:"id"`
	SpaceID    string          `json:"spaceId"`
	ParentID   *string         `json:"parentId"`
	Slug       string          `json:"slug"`
	Title      string          `json:"title"`
	Visibility string          `json:"visibility"`
	SortOrder  int             `json:"sortOrder"`
	UpdatedAt  time.Time       `json:"updatedAt"`
	Children   []*PageTreeNode `json:"children"`
}

type Breadcrumb struct {
	ID    string `json:"id"`
	Slug  string `json:"slug"`
	Title string `json:"title"`
}

type Page struct {
	ID            string           `json:"id"`
	SpaceID       string           `json:"spaceId"`
	SpaceSlug     string           `json:"spaceSlug"`
	SpaceName     string           `json:"spaceName"`
	SpaceIcon     string           `json:"spaceIcon"`
	ParentID      *string          `json:"parentId"`
	Slug          string           `json:"slug"`
	Title         string           `json:"title"`
	ContentJSON   json.RawMessage  `json:"contentJson"`
	ContentHTML   string           `json:"contentHtml"`
	ContentText   string           `json:"contentText"`
	Visibility    string           `json:"visibility"` // "public" | "authenticated" | "private"
	SortOrder     int              `json:"sortOrder"`
	Version       int              `json:"version"`
	CanEdit       bool             `json:"canEdit"`
	CanManagePerm bool             `json:"canManagePermissions"`
	Bookmarked    bool             `json:"bookmarked"` // saved for later by the viewer
	CreatedBy     *string          `json:"createdBy,omitempty"`
	CreatedByName string           `json:"createdByName,omitempty"`
	UpdatedBy     *string          `json:"updatedBy,omitempty"`
	UpdatedByName string           `json:"updatedByName,omitempty"`
	CreatedAt     time.Time        `json:"createdAt"`
	UpdatedAt     time.Time        `json:"updatedAt"`
	Breadcrumbs   []Breadcrumb     `json:"breadcrumbs"`
	Permissions   []PagePermission `json:"permissions,omitempty"`
	Attachments   []Attachment     `json:"attachments,omitempty"`
}

type PageRevision struct {
	ID            string          `json:"id"`
	PageID        string          `json:"pageId"`
	Version       int             `json:"version"`
	Title         string          `json:"title"`
	ContentJSON   json.RawMessage `json:"contentJson,omitempty"`
	ContentHTML   string          `json:"contentHtml,omitempty"`
	ContentText   string          `json:"contentText,omitempty"`
	ChangeNote    string          `json:"changeNote"`
	CreatedBy     *string         `json:"createdBy,omitempty"`
	CreatedByName string          `json:"createdByName,omitempty"`
	CreatedAt     time.Time       `json:"createdAt"`
}

type Attachment struct {
	ID           string    `json:"id"`
	PageID       *string   `json:"pageId,omitempty"`
	Filename     string    `json:"filename"`
	MimeType     string    `json:"mimeType"`
	SizeBytes    int64     `json:"sizeBytes"`
	URL          string    `json:"url"`
	IsImage      bool      `json:"isImage"`
	UploadedBy   *string   `json:"uploadedBy,omitempty"`
	UploadedName string    `json:"uploadedByName,omitempty"`
	CreatedAt    time.Time `json:"createdAt"`
}

// TrashItem is a deleted page together with the deleted pages below it.
type TrashItem struct {
	ID            string     `json:"id"`
	SpaceID       string     `json:"spaceId"`
	SpaceName     string     `json:"spaceName"`
	SpaceIcon     string     `json:"spaceIcon"`
	Title         string     `json:"title"`
	ParentTitle   string     `json:"parentTitle,omitempty"` // set when the parent is in the recycle bin too
	ChildCount    int        `json:"childCount"`
	DeletedAt     time.Time  `json:"deletedAt"`
	DeletedByName string     `json:"deletedByName,omitempty"`
	ExpiresAt     *time.Time `json:"expiresAt,omitempty"` // unset when deleted pages are kept forever
}

type SearchResult struct {
	ID         string    `json:"id"`
	SpaceID    string    `json:"spaceId"`
	SpaceSlug  string    `json:"spaceSlug"`
	SpaceName  string    `json:"spaceName"`
	SpaceIcon  string    `json:"spaceIcon"`
	Slug       string    `json:"slug"`
	Title      string    `json:"title"`
	Visibility string    `json:"visibility"`
	Snippet    string    `json:"snippet"`
	UpdatedAt  time.Time `json:"updatedAt"`
}
