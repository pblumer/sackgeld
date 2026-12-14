# ADR-0019: Attachment storage

- Status: Accepted
- Date: 2026-12-14

## Context
Receipts and goal/wish images are optional but may contain sensitive metadata (GPS).

## Decision
- Accepted formats: JPEG and PNG. The content type is sniffed from the bytes (not the filename or
  header); the image is fully decoded (dimension limits) and re-encoded, which strips EXIF/GPS and other
  metadata. Maximum upload size configurable (`SACKGELD_MAX_UPLOAD_BYTES`, default 5 MiB).
- Files are stored on the local filesystem under `SACKGELD_DATA_DIR/attachments/` with random storage keys;
  original filenames are discarded. The directory is not served statically.
- Metadata in `attachments` (family, child, target kind/id, storage key, type, size, creator). Downloads go
  through an authorized handler checking family and child access; responses use `Cache-Control: private,
  no-store` and `X-Content-Type-Options: nosniff`.
- Attachments are separate from immutable ledger postings and may be removed by authorized users; files are
  deleted with the family.
- No OCR or external analysis.

## Considered alternatives
- Storing images in PostgreSQL (bloats backups/queries), S3-compatible storage (extra service).

## Rationale
Simple local volume fits self-hosting and is included in the backup script.

## Consequences
Backups must include the data directory.

## Risks
Decoder vulnerabilities; mitigated by Go's memory-safe image decoders and size limits.

## Related decisions
ADR-0013, ADR-0015.
