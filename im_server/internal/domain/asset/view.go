package asset

import "agenthub/internal/shared/clock"

// URLPrefix 是上传产物的访问地址前缀。
const URLPrefix = "/api/im/artifacts/"

// 这里是附件和产物对外的 JSON 格式。

// FileView 是附件。
type FileView struct {
	ID        string        `json:"file_id"`
	OwnerID   string        `json:"owner_user_id"`
	Name      string        `json:"original_name"`
	MimeType  string        `json:"mime_type"`
	Size      int64         `json:"size"`
	SHA256    string        `json:"-"`
	Status    string        `json:"status"`
	ExpiresAt clock.Seconds `json:"expires_at"`
	CreatedAt clock.Seconds `json:"created_at"`
}

// View 返回对外的格式。
func (f *File) View() FileView { return FileView(f.data) }

// ArtifactView 是上传的产物。
type ArtifactView struct {
	ID          string        `json:"artifact_id"`
	OwnerID     string        `json:"owner_user_id"`
	Name        string        `json:"filename"`
	ContentType string        `json:"content_type"`
	Size        int64         `json:"size"`
	CreatedAt   clock.Seconds `json:"created_at"`
	URL         string        `json:"url"`
}

// View 返回对外的格式。
func (a *Artifact) View() ArtifactView {
	d := a.data
	return ArtifactView{ID: d.ID, OwnerID: d.OwnerID, Name: d.Name, ContentType: d.ContentType, Size: d.Size,
		CreatedAt: d.CreatedAt, URL: URLPrefix + d.ID}
}
