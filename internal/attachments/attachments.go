// Package attachments stores receipt and goal/wish images outside the database.
//
// Uploads are size limited, content-sniffed, decoded and re-encoded. Re-encoding
// drops all metadata (EXIF, GPS location, comments). Files are stored under random
// keys in a non-public directory and only served through authorized handlers.
package attachments

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"image"
	"image/jpeg"
	"image/png"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/pblumer/sackgeld/internal/audit"
	"github.com/pblumer/sackgeld/internal/authz"
	"github.com/pblumer/sackgeld/internal/platform/db"
	"github.com/pblumer/sackgeld/internal/platform/ids"
)

// Errors.
var (
	ErrTooLarge      = errors.New("file too large")
	ErrUnsupported   = errors.New("unsupported file type")
	ErrQuotaExceeded = errors.New("storage limit reached")
)

// MaxPixels limits decoded image size (decompression bomb protection).
const MaxPixels = 40_000_000

// MaxEdge is the longest edge of stored images.
const MaxEdge = 1600

// Attachment is stored image metadata.
type Attachment struct {
	ID          ids.UUID
	ChildID     ids.UUID
	TargetKind  string
	TargetID    ids.UUID
	ContentType string
	Size        int64
	CreatedAt   time.Time
}

// Service stores and serves attachments.
type Service struct {
	Pool        *pgxpool.Pool
	Dir         string
	MaxBytes    int64
	FamilyQuota int64
}

func (s *Service) path(key string) string {
	return filepath.Join(s.Dir, key[:2], key)
}

// authorizeTarget checks that the principal may attach to the target and returns the child.
func (s *Service) authorizeTarget(ctx context.Context, q db.Querier, p authz.Principal, kind string, target ids.UUID, write bool) (ids.UUID, error) {
	var child ids.UUID
	var err error
	switch kind {
	case "transaction":
		var byChild bool
		err = q.QueryRow(ctx, `SELECT child_id, entered_by_child FROM ledger_transactions WHERE family_id = $1 AND id = $2`, p.FamilyID, target).Scan(&child, &byChild)
		if err == nil && write && p.IsChild() && !byChild {
			return ids.UUID{}, authz.ErrForbidden
		}
	case "goal":
		err = q.QueryRow(ctx, `SELECT child_id FROM savings_goals WHERE family_id = $1 AND id = $2`, p.FamilyID, target).Scan(&child)
	case "wish":
		err = q.QueryRow(ctx, `SELECT child_id FROM wishes WHERE family_id = $1 AND id = $2`, p.FamilyID, target).Scan(&child)
	default:
		return ids.UUID{}, ErrUnsupported
	}
	if err != nil || !p.CanAccessChild(child) {
		return ids.UUID{}, db.ErrNotFound
	}
	if write && kind != "transaction" {
		return child, p.Require(authz.ManageSavingsOwn, child)
	}
	return child, nil
}

// Sanitize validates and re-encodes an image, returning the new bytes and content type.
func Sanitize(data []byte) ([]byte, string, error) {
	ct := http.DetectContentType(data)
	if ct != "image/jpeg" && ct != "image/png" {
		return nil, "", ErrUnsupported
	}
	cfg, _, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil || cfg.Width <= 0 || cfg.Height <= 0 || int64(cfg.Width)*int64(cfg.Height) > MaxPixels {
		return nil, "", ErrUnsupported
	}
	img, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, "", ErrUnsupported
	}
	img = downscale(img, MaxEdge)
	var buf bytes.Buffer
	if ct == "image/png" {
		err = (&png.Encoder{CompressionLevel: png.BestCompression}).Encode(&buf, img)
	} else {
		err = jpeg.Encode(&buf, img, &jpeg.Options{Quality: 85})
	}
	if err != nil {
		return nil, "", err
	}
	return buf.Bytes(), ct, nil
}

// downscale reduces the image with a box filter so that its longest edge is <= edge.
func downscale(src image.Image, edge int) image.Image {
	b := src.Bounds()
	w, h := b.Dx(), b.Dy()
	if w <= edge && h <= edge {
		return src
	}
	nw, nh := edge, h*edge/w
	if h > w {
		nw, nh = w*edge/h, edge
	}
	nw, nh = max(nw, 1), max(nh, 1)
	dst := image.NewRGBA(image.Rect(0, 0, nw, nh))
	for y := 0; y < nh; y++ {
		y0, y1 := b.Min.Y+y*h/nh, b.Min.Y+max((y+1)*h/nh, y*h/nh+1)
		for x := 0; x < nw; x++ {
			x0, x1 := b.Min.X+x*w/nw, b.Min.X+max((x+1)*w/nw, x*w/nw+1)
			var r, g, bl, a, n uint64
			for yy := y0; yy < y1; yy++ {
				for xx := x0; xx < x1; xx++ {
					cr, cg, cb, ca := src.At(xx, yy).RGBA()
					r, g, bl, a, n = r+uint64(cr), g+uint64(cg), bl+uint64(cb), a+uint64(ca), n+1
				}
			}
			i := dst.PixOffset(x, y)
			dst.Pix[i], dst.Pix[i+1], dst.Pix[i+2], dst.Pix[i+3] = uint8(r/n>>8), uint8(g/n>>8), uint8(bl/n>>8), uint8(a/n>>8)
		}
	}
	return dst
}

// Upload validates, sanitizes and stores an image for a target. At most one
// image is kept per target; a new upload replaces the previous one.
func (s *Service) Upload(ctx context.Context, p authz.Principal, kind string, target ids.UUID, r io.Reader) (ids.UUID, error) {
	child, err := s.authorizeTarget(ctx, s.Pool, p, kind, target, true)
	if err != nil {
		return ids.UUID{}, err
	}
	data, err := io.ReadAll(io.LimitReader(r, s.MaxBytes+1))
	if err != nil {
		return ids.UUID{}, err
	}
	if int64(len(data)) > s.MaxBytes {
		return ids.UUID{}, ErrTooLarge
	}
	clean, ct, err := Sanitize(data)
	if err != nil {
		return ids.UUID{}, err
	}
	key := ids.Token(24)
	path := s.path(key)
	if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
		return ids.UUID{}, err
	}
	if err := os.WriteFile(path, clean, 0o640); err != nil {
		return ids.UUID{}, err
	}
	id := ids.New()
	var oldKeys []string
	err = db.InTx(ctx, s.Pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `SELECT 1 FROM families WHERE id = $1 FOR UPDATE`, p.FamilyID); err != nil {
			return err
		}
		var used int64
		if err := tx.QueryRow(ctx, `SELECT coalesce(sum(size_bytes), 0) FROM attachments WHERE family_id = $1`, p.FamilyID).Scan(&used); err != nil {
			return err
		}
		if s.FamilyQuota > 0 && used+int64(len(clean)) > s.FamilyQuota {
			return ErrQuotaExceeded
		}
		rows, err := tx.Query(ctx, `DELETE FROM attachments WHERE family_id = $1 AND target_kind = $2 AND target_id = $3 RETURNING storage_key`, p.FamilyID, kind, target)
		if err != nil {
			return err
		}
		oldKeys, err = pgx.CollectRows(rows, pgx.RowTo[string])
		if err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `INSERT INTO attachments (id, family_id, child_id, target_kind, target_id, storage_key, content_type, size_bytes, created_by)
			VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9)`, id, p.FamilyID, child, kind, target, key, ct, len(clean), p.UserID); err != nil {
			return err
		}
		return audit.Record(ctx, tx, audit.Event{FamilyID: p.FamilyID, ActorID: p.UserID, ActorRole: string(p.Role),
			Action: "attachment.upload", TargetType: kind, TargetID: ids.String(target)})
	})
	if err != nil {
		_ = os.Remove(path)
		return ids.UUID{}, err
	}
	s.RemoveFiles(oldKeys)
	return id, nil
}

// RemoveFiles deletes stored files by key (best effort).
func (s *Service) RemoveFiles(keys []string) {
	for _, k := range keys {
		if len(k) > 2 {
			_ = os.Remove(s.path(k))
		}
	}
}

// For returns the attachment of a target, if any.
func (s *Service) For(ctx context.Context, p authz.Principal, kind string, target ids.UUID) (*Attachment, error) {
	var a Attachment
	err := s.Pool.QueryRow(ctx, `SELECT id, child_id, target_kind, target_id, content_type, size_bytes, created_at FROM attachments
		WHERE family_id = $1 AND target_kind = $2 AND target_id = $3`, p.FamilyID, kind, target).
		Scan(&a.ID, &a.ChildID, &a.TargetKind, &a.TargetID, &a.ContentType, &a.Size, &a.CreatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if !p.CanAccessChild(a.ChildID) {
		return nil, nil
	}
	return &a, nil
}

// Open returns an authorized attachment's content.
func (s *Service) Open(ctx context.Context, p authz.Principal, id ids.UUID) (io.ReadSeekCloser, Attachment, error) {
	var a Attachment
	var key string
	err := s.Pool.QueryRow(ctx, `SELECT id, child_id, target_kind, target_id, content_type, size_bytes, created_at, storage_key FROM attachments
		WHERE family_id = $1 AND id = $2`, p.FamilyID, id).Scan(&a.ID, &a.ChildID, &a.TargetKind, &a.TargetID, &a.ContentType, &a.Size, &a.CreatedAt, &key)
	if err != nil || !p.CanAccessChild(a.ChildID) {
		return nil, Attachment{}, db.ErrNotFound
	}
	f, err := os.Open(s.path(key))
	if err != nil {
		return nil, Attachment{}, fmt.Errorf("open attachment: %w", err)
	}
	return f, a, nil
}

// Delete removes an attachment (the uploader's family members with write access to the target).
func (s *Service) Delete(ctx context.Context, p authz.Principal, id ids.UUID) error {
	var kind, key string
	var target ids.UUID
	if err := s.Pool.QueryRow(ctx, `SELECT target_kind, target_id, storage_key FROM attachments WHERE family_id = $1 AND id = $2`, p.FamilyID, id).Scan(&kind, &target, &key); err != nil {
		return db.NotFound(err)
	}
	if _, err := s.authorizeTarget(ctx, s.Pool, p, kind, target, true); err != nil {
		return err
	}
	err := db.InTx(ctx, s.Pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `DELETE FROM attachments WHERE id = $1`, id); err != nil {
			return err
		}
		return audit.Record(ctx, tx, audit.Event{FamilyID: p.FamilyID, ActorID: p.UserID, ActorRole: string(p.Role),
			Action: "attachment.delete", TargetType: kind, TargetID: ids.String(target)})
	})
	if err == nil {
		s.RemoveFiles([]string{key})
	}
	return err
}

// CleanupOrphans removes stored files without a database row older than minAge.
func (s *Service) CleanupOrphans(ctx context.Context, minAge time.Duration) (int, error) {
	removed := 0
	err := filepath.WalkDir(s.Dir, func(path string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return nil
		}
		info, err := d.Info()
		if err != nil || time.Since(info.ModTime()) < minAge {
			return nil
		}
		var exists bool
		if err := s.Pool.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM attachments WHERE storage_key = $1)`, d.Name()).Scan(&exists); err != nil {
			return err
		}
		if !exists {
			if os.Remove(path) == nil {
				removed++
			}
		}
		return nil
	})
	return removed, err
}
