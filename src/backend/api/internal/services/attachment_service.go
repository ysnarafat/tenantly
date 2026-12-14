package services

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"fmt"
	"io"
	"log"
	"net/http"
	"path"
	"slices"
	"strings"
	"time"

	"github.com/ysnarafat/tenantly/internal/filestorage"
	"github.com/ysnarafat/tenantly/internal/interfaces"
	"github.com/ysnarafat/tenantly/internal/models"
)

// AttachmentService coordinates metadata and private file storage for all entity types.
type AttachmentService struct {
	repo    interfaces.SharedAttachmentRepositoryInterface
	storage *filestorage.Registry
}

func NewAttachmentService(repo interfaces.SharedAttachmentRepositoryInterface, storage *filestorage.Registry) *AttachmentService {
	return &AttachmentService{repo: repo, storage: storage}
}
func attachmentKey() string {
	var id [16]byte
	if _, err := rand.Read(id[:]); err != nil {
		panic(err)
	}
	id[6] = (id[6] & 0x0f) | 0x40
	id[8] = (id[8] & 0x3f) | 0x80
	return fmt.Sprintf("files/%x-%x-%x-%x-%x", id[0:4], id[4:6], id[6:8], id[8:10], id[10:16])
}
func (s *AttachmentService) Upload(ctx context.Context, kind string, parent int, name string, data []byte, userID int) (*models.Attachment, error) {
	return s.UploadWithKey(ctx, kind, parent, name, data, userID, "")
}

func (s *AttachmentService) UploadWithKey(ctx context.Context, kind string, parent int, name string, data []byte, userID int, requestKey string) (*models.Attachment, error) {
	ctx, cancel := context.WithTimeout(ctx, 2*time.Minute)
	defer cancel()
	if len(requestKey) > 128 || (requestKey != "" && userID <= 0) {
		return nil, fmt.Errorf("invalid upload identifier")
	}
	if len(data) == 0 || len(data) > models.MaxAttachmentFileSize {
		return nil, fmt.Errorf("file must be between 1 byte and 10 MiB")
	}
	contentType := http.DetectContentType(data)
	if !slices.Contains(models.AllowedAttachmentContentTypes, contentType) {
		return nil, fmt.Errorf("only PDF and supported image files are allowed")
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
	if len(name) > 255 {
		return nil, fmt.Errorf("filename is too long")
	}
	_, err := s.storage.Resolve(s.storage.Active)
	if err != nil {
		return nil, err
	}
	sum := fmt.Sprintf("%x", sha256.Sum256(data))
	key := attachmentKey()
	a, err := s.repo.Reserve(ctx, kind, parent, name, contentType, int64(len(data)), sum, s.storage.Active, key, userID, requestKey)
	if err != nil {
		return nil, err
	}
	// Pending rows are committed before object writes, so process crashes remain recoverable.
	// The file lock prevents parent deletion/cleanup from overtaking an active write.
	internalID := a.StorageID
	err = s.repo.WithLocked(ctx, internalID, func(stored *models.StoredAttachment) error {
		if stored.Status == "ready" {
			a.Replayed = true
			return nil
		}
		if stored.Status != "pending" {
			return fmt.Errorf("attachment upload was cancelled")
		}
		store, err := s.storage.Resolve(*stored.Location)
		if err != nil {
			return err
		}
		if err := store.Put(ctx, *stored.Key, bytes.NewReader(data), int64(len(data)), contentType); err != nil {
			return fmt.Errorf("store attachment: %w", err)
		}
		stored.Status = "ready"
		a.UploadedAt = stored.CreatedAt
		return nil
	})
	if err != nil {
		cleanupCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if cleanupErr := s.repo.Abort(cleanupCtx, internalID); cleanupErr != nil {
			log.Printf("Attachment upload cleanup will retry: %v", cleanupErr)
		}
		return nil, err
	}
	return a, nil
}

func (s *AttachmentService) Open(ctx context.Context, kind string, parent, id, orgID int) (io.ReadCloser, *models.Attachment, error) {
	a, internalID, err := s.repo.ByRoute(ctx, kind, id)
	if err != nil {
		return nil, nil, err
	}
	if a.EntityType != kind || a.EntityID != parent {
		return nil, nil, fmt.Errorf("attachment not found")
	}

	var body io.ReadCloser
	err = s.repo.WithLocked(ctx, internalID, func(stored *models.StoredAttachment) error {
		if stored.Status != "ready" || (orgID > 0 && stored.OrganizationID != orgID) {
			return fmt.Errorf("attachment not found")
		}
		if stored.Location == nil {
			body = io.NopCloser(bytes.NewReader(stored.LegacyBlob))
			return nil
		}
		store, err := s.storage.Resolve(*stored.Location)
		if err != nil {
			return err
		}
		body, err = store.Open(ctx, *stored.Key)
		return err
	})
	if err != nil {
		if body != nil {
			body.Close()
		}
		return nil, nil, err
	}
	return body, a, nil
}
func (s *AttachmentService) file(kind string, id int) ([]byte, string, string, error) {
	a, _, err := s.repo.ByRoute(context.Background(), kind, id)
	if err != nil {
		return nil, "", "", err
	}
	parent := a.TenantID
	if kind == "lease" {
		parent = a.LeaseID
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	body, _, err := s.Open(ctx, kind, int(*parent), id, 0)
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

// Migrate verifies the destination bytes before atomically switching metadata.
// Old object deletion is queued in the same transaction by the repository trigger.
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
			fileCtx, cancel := context.WithTimeout(ctx, 2*time.Minute)
			err = s.repo.WithLocked(fileCtx, id, func(a *models.StoredAttachment) error {
				ctx := fileCtx
				if a.Status != "ready" || (a.Location != nil && *a.Location == target) {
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
				data, err := io.ReadAll(io.LimitReader(source, models.MaxAttachmentFileSize+1))
				source.Close()
				if err != nil {
					return err
				}
				if int64(len(data)) != a.FileSize {
					return fmt.Errorf("source size mismatch for attachment %d", id)
				}
				checksum := fmt.Sprintf("%x", sha256.Sum256(data))
				if a.SHA256 != nil && *a.SHA256 != checksum {
					return fmt.Errorf("source checksum mismatch for attachment %d", id)
				}
				// A stable migration key makes retries overwrite the same destination object.
				key := fmt.Sprintf("migrated/%d/%s", id, checksum)
				if err = s.repo.StageObject(ctx, target, key); err != nil {
					return err
				}
				if err = destination.Put(ctx, key, bytes.NewReader(data), a.FileSize, a.ContentType); err != nil {
					return err
				}
				verification, err := destination.Open(ctx, key)
				if err != nil {
					return err
				}
				hash := sha256.New()
				size, err := io.Copy(hash, io.LimitReader(verification, models.MaxAttachmentFileSize+1))
				verification.Close()
				if err != nil {
					return err
				}
				if size != a.FileSize || fmt.Sprintf("%x", hash.Sum(nil)) != checksum {
					return fmt.Errorf("destination verification failed for attachment %d", id)
				}
				a.Location = &target
				a.Key = &key
				a.SHA256 = &checksum
				a.LegacyBlob = nil
				return nil
			})
			cancel()
			if err != nil {
				return fmt.Errorf("migrate attachment %d: %w", id, err)
			}
			after = id
		}
	}
}

func (s *AttachmentService) CreateTenantAttachment(parent int, name, contentType string, size int, data []byte) (*models.Attachment, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	return s.Upload(ctx, "tenant", parent, name, data, 0)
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
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	return s.Upload(ctx, "lease", parent, name, data, 0)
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
