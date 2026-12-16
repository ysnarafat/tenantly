package services

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"errors"
	"fmt"
	"image"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
	"io"
	"log"
	"net/http"
	"os"
	"path"
	"slices"
	"strings"
	"time"

	_ "golang.org/x/image/webp"

	"github.com/ysnarafat/tenantly/internal/filesafety"
	"github.com/ysnarafat/tenantly/internal/filestorage"
	"github.com/ysnarafat/tenantly/internal/interfaces"
	"github.com/ysnarafat/tenantly/internal/models"
)

// AttachmentService coordinates record relationships and private file storage.
type AttachmentService struct {
	repo    interfaces.SharedAttachmentRepositoryInterface
	storage *filestorage.Registry
	audit   interfaces.AuditServiceInterface
	scanner filesafety.Scanner
}

func NewAttachmentService(repo interfaces.SharedAttachmentRepositoryInterface, storage *filestorage.Registry, audit ...interfaces.AuditServiceInterface) *AttachmentService {
	s := &AttachmentService{repo: repo, storage: storage}
	if len(audit) > 0 {
		s.audit = audit[0]
	}
	return s
}
func (s *AttachmentService) WithScanner(scanner filesafety.Scanner) *AttachmentService {
	s.scanner = scanner
	return s
}
func (s *AttachmentService) RequiresAttachmentScan() bool { return s.scanner != nil }

func attachmentKey() string {
	var id [16]byte
	if _, err := rand.Read(id[:]); err != nil {
		panic(err)
	}
	id[6] = (id[6] & 0x0f) | 0x40
	id[8] = (id[8] & 0x3f) | 0x80
	return fmt.Sprintf("files/%x-%x-%x-%x-%x", id[0:4], id[4:6], id[6:8], id[8:10], id[10:16])
}
func (s *AttachmentService) log(userID int, action string, id int64, details map[string]interface{}) {
	if s.audit == nil || userID <= 0 {
		return
	}
	recordID := int(id)
	_ = s.audit.LogUserAction(userID, action, "attachments", &recordID, nil, details)
}
func (s *AttachmentService) Upload(ctx context.Context, kind string, parent int, name string, data []byte, userID int) (*models.Attachment, error) {
	return s.UploadWithKey(ctx, kind, parent, name, data, userID, "")
}
func (s *AttachmentService) UploadWithKey(ctx context.Context, kind string, parent int, name string, data []byte, userID int, requestKey string) (*models.Attachment, error) {
	return s.UploadReader(ctx, kind, parent, name, bytes.NewReader(data), int64(len(data)), userID, requestKey)
}
func (s *AttachmentService) claim(ctx context.Context, id int64, token string) (*models.StoredAttachment, error) {
	ticker := time.NewTicker(100 * time.Millisecond)
	defer ticker.Stop()
	for {
		a, err := s.repo.Claim(ctx, id, token)
		if !errors.Is(err, models.ErrAttachmentBusy) {
			return a, err
		}
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-ticker.C:
		}
	}
}
func (s *AttachmentService) release(id int64, token string, abort bool) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := s.repo.Release(ctx, id, token); err != nil {
		log.Printf("Attachment operation release will expire: %v", err)
		return
	}
	if abort {
		if err := s.repo.Abort(ctx, id); err != nil {
			log.Printf("Attachment upload cleanup will retry: %v", err)
		}
	}
}

// UploadReader scans and hashes a seekable upload without allocating its full
// contents. Multipart handlers spool large files to temporary disk first.
func (s *AttachmentService) UploadReader(ctx context.Context, kind string, parent int, name string, body io.ReadSeeker, size int64, userID int, requestKey string) (*models.Attachment, error) {
	ctx, cancel := context.WithTimeout(ctx, 2*time.Minute)
	defer cancel()
	if len(requestKey) > 128 || (requestKey != "" && userID <= 0) {
		return nil, fmt.Errorf("invalid upload identifier")
	}
	if size <= 0 || size > models.MaxAttachmentFileSize {
		return nil, fmt.Errorf("file must be between 1 byte and 10 MiB")
	}
	prefix := make([]byte, 512)
	n, err := io.ReadFull(body, prefix)
	if err != nil && err != io.EOF && err != io.ErrUnexpectedEOF {
		return nil, err
	}
	contentType := http.DetectContentType(prefix[:n])
	if !slices.Contains(models.AllowedAttachmentContentTypes, contentType) {
		return nil, fmt.Errorf("only PDF and supported image files are allowed")
	}
	if _, err = body.Seek(0, io.SeekStart); err != nil {
		return nil, err
	}
	hash := sha256.New()
	actual, err := io.Copy(hash, io.LimitReader(body, models.MaxAttachmentFileSize+1))
	if err != nil {
		return nil, err
	}
	if actual != size {
		return nil, fmt.Errorf("attachment size mismatch")
	}
	if _, err = body.Seek(0, io.SeekStart); err != nil {
		return nil, err
	}
	name = path.Base(strings.ReplaceAll(name, "\\", "/"))
	name = strings.Map(func(r rune) rune {
		if r < 32 || r == 127 {
			return -1
		}
		return r
	}, name)
	if name == "" || name == "." {
		name = "attachment"
	}
	extension := strings.ToLower(path.Ext(name))
	allowedExtensions := map[string][]string{"application/pdf": {".pdf"}, "image/jpeg": {".jpg", ".jpeg"}, "image/png": {".png"}, "image/gif": {".gif"}, "image/webp": {".webp"}}
	if extension == "" {
		name += allowedExtensions[contentType][0]
	} else if !slices.Contains(allowedExtensions[contentType], extension) {
		return nil, fmt.Errorf("filename extension does not match file contents")
	}
	if strings.HasPrefix(contentType, "image/") {
		dimensions, _, decodeErr := image.DecodeConfig(body)
		if decodeErr != nil || dimensions.Width <= 0 || dimensions.Height <= 0 || int64(dimensions.Width)*int64(dimensions.Height) > 20000000 {
			return nil, fmt.Errorf("invalid image or image dimensions exceed 20 megapixels")
		}
		if _, err = body.Seek(0, io.SeekStart); err != nil {
			return nil, err
		}
	}
	if len(name) > 255 {
		return nil, fmt.Errorf("filename is too long")
	}
	if _, err = s.storage.Resolve(s.storage.Active); err != nil {
		return nil, err
	}
	checksum := fmt.Sprintf("%x", hash.Sum(nil))
	a, err := s.repo.Reserve(ctx, kind, parent, name, contentType, size, checksum, s.storage.Active, attachmentKey(), userID, requestKey)
	if err != nil {
		return nil, err
	}
	token := rand.Text()
	stored, err := s.claim(ctx, a.StorageID, token)
	if err != nil {
		return nil, err
	}
	success := false
	defer func() { s.release(a.StorageID, token, !success) }()
	if stored.Status == "ready" {
		a.Replayed = true
		success = true
		return a, nil
	}
	store, err := s.storage.Resolve(*stored.Location)
	if err != nil {
		return nil, err
	}
	if s.scanner != nil {
		if err = s.scanner.Scan(ctx, body); err != nil {
			return nil, err
		}
		if _, err = body.Seek(0, io.SeekStart); err != nil {
			return nil, err
		}
		now := time.Now().UTC()
		stored.ScannedAt = &now
	}
	if err = store.Put(ctx, *stored.Key, body, size, contentType); err != nil {
		return nil, fmt.Errorf("%w: %w", filestorage.ErrUnavailable, err)
	}
	stored.Status = "ready"
	if err = s.repo.Complete(ctx, stored, token); err != nil {
		return nil, err
	}
	success = true
	a.UploadedAt = stored.CreatedAt
	s.log(userID, "UPLOAD_ATTACHMENT", a.StorageID, map[string]interface{}{"entity_type": kind, "entity_id": parent, "file_name": name, "file_size": size})
	return a, nil
}
func (s *AttachmentService) ValidateParent(ctx context.Context, kind string, parent, orgID int) error {
	owner, err := s.repo.ParentOrg(ctx, kind, parent)
	if err != nil || owner != orgID {
		return models.ErrAttachmentNotFound
	}
	return nil
}
func (s *AttachmentService) ValidatePaymentParent(ctx context.Context, transactionID, paymentID, orgID int) error {
	return s.repo.PaymentParent(ctx, transactionID, paymentID, orgID)
}
func (s *AttachmentService) ListEntity(ctx context.Context, kind string, parent, orgID int) ([]*models.Attachment, error) {
	if err := s.ValidateParent(ctx, kind, parent, orgID); err != nil {
		return nil, err
	}
	return s.repo.List(ctx, kind, parent)
}
func (s *AttachmentService) Open(ctx context.Context, kind string, parent, id, orgID int) (io.ReadCloser, *models.Attachment, error) {
	a, internalID, err := s.repo.ByRoute(ctx, kind, id)
	if err != nil {
		return nil, nil, err
	}
	if a.EntityType != kind || a.EntityID != parent {
		return nil, nil, models.ErrAttachmentNotFound
	}
	body, err := s.openStored(ctx, internalID, orgID)
	return body, a, err
}
func (s *AttachmentService) openStored(ctx context.Context, id int64, orgID int) (io.ReadCloser, error) {
	a, err := s.repo.Stored(ctx, id)
	if err != nil {
		return nil, err
	}
	if a.Status != "ready" || (orgID > 0 && a.OrganizationID != orgID) {
		return nil, models.ErrAttachmentNotFound
	}
	if s.scanner != nil && a.ScannedAt == nil {
		return nil, filesafety.ErrUnscanned
	}
	if a.Location == nil {
		return io.NopCloser(bytes.NewReader(a.LegacyBlob)), nil
	}
	store, err := s.storage.Resolve(*a.Location)
	if err != nil {
		return nil, err
	}
	body, err := store.Open(ctx, *a.Key)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", filestorage.ErrUnavailable, err)
	}
	return body, nil
}
func (s *AttachmentService) file(kind string, id int) ([]byte, string, string, error) {
	a, _, err := s.repo.ByRoute(context.Background(), kind, id)
	if err != nil {
		return nil, "", "", err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	body, _, err := s.Open(ctx, kind, a.EntityID, id, 0)
	if err != nil {
		return nil, "", "", err
	}
	defer body.Close()
	data, err := io.ReadAll(io.LimitReader(body, models.MaxAttachmentFileSize+1))
	if err == nil && int64(len(data)) != a.FileSize {
		err = fmt.Errorf("attachment size mismatch")
	}
	return data, a.Filename, a.ContentType, err
}
func (s *AttachmentService) Unlink(ctx context.Context, kind string, parent, id, userID, orgID int) error {
	if err := s.ValidateParent(ctx, kind, parent, orgID); err != nil {
		return err
	}
	a, _, err := s.repo.ByRoute(ctx, kind, id)
	if err != nil {
		return err
	}
	if a.EntityID != parent {
		return models.ErrAttachmentNotFound
	}
	if err = s.repo.Unlink(ctx, kind, id); err != nil {
		return err
	}
	s.log(userID, "UNLINK_ATTACHMENT", a.StorageID, map[string]interface{}{"entity_type": kind, "entity_id": parent})
	return nil
}
func (s *AttachmentService) Targets(ctx context.Context, kind, search string, orgID int) ([]models.AttachmentTarget, error) {
	if len(search) > 200 {
		return nil, fmt.Errorf("search is too long")
	}
	return s.repo.Targets(ctx, kind, search, orgID)
}
func (s *AttachmentService) Documents(ctx context.Context, orgID int, filter models.DocumentFilter) ([]*models.Document, int, error) {
	if !slices.Contains([]string{"", "none", "current", "upcoming", "overdue"}, filter.Expiry) {
		return nil, 0, fmt.Errorf("invalid expiry filter")
	}
	if filter.Page < 1 {
		filter.Page = 1
	}
	if filter.PageSize < 1 || filter.PageSize > 100 {
		filter.PageSize = 20
	}
	if len(filter.Search) > 200 {
		return nil, 0, fmt.Errorf("search is too long")
	}
	if filter.EntityID > 0 {
		if err := s.ValidateParent(ctx, filter.EntityType, filter.EntityID, orgID); err != nil {
			return nil, 0, err
		}
	}
	return s.repo.Documents(ctx, orgID, filter)
}
func (s *AttachmentService) Document(ctx context.Context, id int64, orgID int) (*models.Document, error) {
	return s.repo.Document(ctx, id, orgID)
}
func (s *AttachmentService) OpenDocument(ctx context.Context, id int64, orgID int) (io.ReadCloser, *models.Document, error) {
	d, err := s.repo.Document(ctx, id, orgID)
	if err != nil {
		return nil, nil, err
	}
	body, err := s.openStored(ctx, id, orgID)
	return body, d, err
}
func (s *AttachmentService) UpdateDocument(ctx context.Context, id int64, userID, orgID int, update models.DocumentUpdate) error {
	if update.ExpiryDate != nil {
		if _, err := time.Parse("2006-01-02", *update.ExpiryDate); err != nil {
			return fmt.Errorf("invalid expiry date")
		}
	}
	if !slices.Contains([]string{"CONTRACT", "RECEIPT", "INVOICE", "PHOTO", "DOCUMENT", "OTHER"}, update.AttachmentType) || len([]rune(update.Description)) > 2000 || len([]rune(update.Tags)) > 1000 {
		return fmt.Errorf("invalid document details")
	}
	if err := s.repo.UpdateDocument(ctx, id, orgID, update); err != nil {
		return err
	}
	s.log(userID, "UPDATE_ATTACHMENT", id, map[string]interface{}{"attachment_type": update.AttachmentType})
	return nil
}
func (s *AttachmentService) DeleteDocument(ctx context.Context, id int64, userID, orgID int) error {
	if err := s.repo.DeleteDocument(ctx, id, orgID); err != nil {
		return err
	}
	s.log(userID, "DELETE_ATTACHMENT", id, nil)
	return nil
}
func (s *AttachmentService) Link(ctx context.Context, id int64, kind string, parent, userID, orgID int) (*models.Attachment, error) {
	a, err := s.repo.Link(ctx, id, orgID, kind, parent)
	if err != nil {
		return nil, err
	}
	s.log(userID, "LINK_ATTACHMENT", id, map[string]interface{}{"entity_type": kind, "entity_id": parent})
	return a, nil
}
func (s *AttachmentService) RunCleanup(ctx context.Context) {
	ticker := time.NewTicker(time.Minute)
	defer ticker.Stop()
	for {
		cleanupCtx, cancel := context.WithTimeout(ctx, 45*time.Second)
		err := s.repo.Cleanup(cleanupCtx, func(ctx context.Context, location, key string) error {
			store, err := s.storage.Resolve(location)
			if err != nil {
				return err
			}
			return store.Delete(ctx, key)
		})
		cancel()
		if err != nil && ctx.Err() == nil {
			log.Printf("Attachment cleanup will retry: %v", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

// Migrate copies and verifies each file while holding a bounded operation lease.
func (s *AttachmentService) Migrate(ctx context.Context, target string) error {
	destination, err := s.storage.Resolve(target)
	if err != nil {
		return err
	}
	var after int64
	for {
		ids, err := s.repo.MigrationIDs(ctx, target, after, 100)
		if err != nil {
			return err
		}
		if len(ids) == 0 {
			return nil
		}
		for _, id := range ids {
			err = s.migrateFile(ctx, id, target, destination)
			if err != nil && !errors.Is(err, sql.ErrNoRows) && !errors.Is(err, models.ErrAttachmentUploadRemoved) {
				return fmt.Errorf("migrate attachment %d: %w", id, err)
			}
			after = id
		}
	}
}
func (s *AttachmentService) migrateFile(ctx context.Context, id int64, target string, destination filestorage.Store) error {
	ctx, cancel := context.WithTimeout(ctx, 2*time.Minute)
	defer cancel()
	token := rand.Text()
	a, err := s.claim(ctx, id, token)
	if err != nil {
		return err
	}
	defer s.release(id, token, false)
	if a.Status != "ready" || (a.Location != nil && *a.Location == target && (s.scanner == nil || a.ScannedAt != nil)) {
		return nil
	}
	var source io.ReadCloser
	if a.Location == nil {
		source = io.NopCloser(bytes.NewReader(a.LegacyBlob))
	} else {
		store, err := s.storage.Resolve(*a.Location)
		if err != nil {
			return err
		}
		source, err = store.Open(ctx, *a.Key)
		if err != nil {
			return err
		}
	}
	defer source.Close()
	spool, err := os.CreateTemp("", "tenantly-attachment-*")
	if err != nil {
		return err
	}
	defer os.Remove(spool.Name())
	defer spool.Close()
	hash := sha256.New()
	size, err := io.Copy(io.MultiWriter(spool, hash), io.LimitReader(source, models.MaxAttachmentFileSize+1))
	if err != nil {
		return err
	}
	if size != a.FileSize {
		return fmt.Errorf("source size mismatch")
	}
	checksum := fmt.Sprintf("%x", hash.Sum(nil))
	if a.SHA256 != nil && *a.SHA256 != checksum {
		return fmt.Errorf("source checksum mismatch")
	}
	if _, err = spool.Seek(0, io.SeekStart); err != nil {
		return err
	}
	if s.scanner != nil {
		if err = s.scanner.Scan(ctx, spool); err != nil {
			return err
		}
		if _, err = spool.Seek(0, io.SeekStart); err != nil {
			return err
		}
		now := time.Now().UTC()
		a.ScannedAt = &now
	}
	if a.Location != nil && *a.Location == target {
		return s.repo.Complete(ctx, a, token)
	}
	key := attachmentKey()
	if err = s.repo.StageObject(ctx, target, key); err != nil {
		return err
	}
	if err = destination.Put(ctx, key, spool, size, a.ContentType); err != nil {
		return err
	}
	verification, err := destination.Open(ctx, key)
	if err != nil {
		return err
	}
	defer verification.Close()
	hash = sha256.New()
	verified, err := io.Copy(hash, io.LimitReader(verification, models.MaxAttachmentFileSize+1))
	if err != nil {
		return err
	}
	if verified != size || fmt.Sprintf("%x", hash.Sum(nil)) != checksum {
		return fmt.Errorf("destination verification failed")
	}
	a.Location = &target
	a.Key = &key
	a.SHA256 = &checksum
	a.LegacyBlob = nil
	return s.repo.Complete(ctx, a, token)
}

func (s *AttachmentService) CreateTenantAttachment(parent int, name, contentType string, size int, data []byte) (*models.Attachment, error) {
	return s.Upload(context.Background(), "tenant", parent, name, data, 0)
}
func (s *AttachmentService) GetTenantAttachmentByID(id int) (*models.Attachment, error) {
	a, _, err := s.repo.ByRoute(context.Background(), "tenant", id)
	return a, err
}
func (s *AttachmentService) GetAttachmentsByTenantID(id int) ([]*models.Attachment, error) {
	return s.repo.List(context.Background(), "tenant", id)
}
func (s *AttachmentService) GetTenantAttachmentFile(id int) ([]byte, string, string, error) {
	return s.file("tenant", id)
}
func (s *AttachmentService) DeleteTenantAttachment(id int) error {
	return s.repo.Unlink(context.Background(), "tenant", id)
}

func (s *AttachmentService) CreateLeaseAttachment(parent int, name, contentType string, size int, data []byte) (*models.Attachment, error) {
	return s.Upload(context.Background(), "lease", parent, name, data, 0)
}
func (s *AttachmentService) GetLeaseAttachmentByID(id int) (*models.Attachment, error) {
	a, _, err := s.repo.ByRoute(context.Background(), "lease", id)
	return a, err
}
func (s *AttachmentService) GetAttachmentsByLeaseID(id int) ([]*models.Attachment, error) {
	return s.repo.List(context.Background(), "lease", id)
}
func (s *AttachmentService) GetLeaseAttachmentFile(id int) ([]byte, string, string, error) {
	return s.file("lease", id)
}
func (s *AttachmentService) DeleteLeaseAttachment(id int) error {
	return s.repo.Unlink(context.Background(), "lease", id)
}

func (s *AttachmentService) PaymentID(ctx context.Context, id, orgID int) (int, error) {
	return s.repo.PaymentID(ctx, id, orgID)
}
