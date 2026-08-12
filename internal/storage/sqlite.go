package storage

import (
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"clipnest/internal/history"

	_ "modernc.org/sqlite"
)

type SQLiteStorage struct {
	db *sql.DB
}

func NewSQLiteStorage(dbPath string) (*SQLiteStorage, error) {
	// Ensure directory exists
	dir := filepath.Dir(dbPath)
	if err := os.MkdirAll(dir, 0700); err != nil {
		return nil, fmt.Errorf("failed to create db directory: %w", err)
	}

	db, err := sql.Open("sqlite", dbPath)
	if err != nil {
		return nil, fmt.Errorf("failed to open database: %w", err)
	}

	s := &SQLiteStorage{db: db}
	if err := s.initializeSchema(); err != nil {
		db.Close()
		return nil, fmt.Errorf("failed to initialize schema: %w", err)
	}

	return s, nil
}

func (s *SQLiteStorage) Close() error {
	return s.db.Close()
}

func (s *SQLiteStorage) initializeSchema() error {
	// Enable WAL mode and foreign keys
	_, _ = s.db.Exec("PRAGMA journal_mode=WAL;")
	_, _ = s.db.Exec("PRAGMA foreign_keys=ON;")

	historyItemsSchema := `
	CREATE TABLE IF NOT EXISTS history_items (
		id TEXT PRIMARY KEY,
		type TEXT NOT NULL,
		mime_type TEXT NOT NULL,
		content_hash TEXT UNIQUE NOT NULL,
		created_at DATETIME NOT NULL,
		last_copied_at DATETIME NOT NULL,
		last_used_at DATETIME NOT NULL,
		is_pinned INTEGER DEFAULT 0,
		size_bytes INTEGER NOT NULL
	);`

	textItemsSchema := `
	CREATE TABLE IF NOT EXISTS text_items (
		item_id TEXT PRIMARY KEY,
		text_content TEXT NOT NULL,
		character_count INTEGER NOT NULL,
		FOREIGN KEY(item_id) REFERENCES history_items(id) ON DELETE CASCADE
	);`

	imageItemsSchema := `
	CREATE TABLE IF NOT EXISTS image_items (
		item_id TEXT PRIMARY KEY,
		width INTEGER NOT NULL,
		height INTEGER NOT NULL,
		thumbnail_blob BLOB NOT NULL,
		image_blob BLOB NOT NULL,
		FOREIGN KEY(item_id) REFERENCES history_items(id) ON DELETE CASCADE
	);`

	indices := []string{
		"CREATE INDEX IF NOT EXISTS idx_history_hash ON history_items(content_hash);",
		"CREATE INDEX IF NOT EXISTS idx_history_pinned_copied ON history_items(is_pinned, last_copied_at);",
	}

	if _, err := s.db.Exec(historyItemsSchema); err != nil {
		return err
	}
	if _, err := s.db.Exec(textItemsSchema); err != nil {
		return err
	}
	if _, err := s.db.Exec(imageItemsSchema); err != nil {
		return err
	}

	for _, idx := range indices {
		if _, err := s.db.Exec(idx); err != nil {
			return err
		}
	}

	return nil
}

// GetItemByHash returns an item matching the hash if it exists.
func (s *SQLiteStorage) GetItemByHash(hash string) (*history.ClipboardItem, error) {
	row := s.db.QueryRow(`
		SELECT id, type, mime_type, content_hash, created_at, last_copied_at, last_used_at, is_pinned, size_bytes
		FROM history_items WHERE content_hash = ?`, hash)

	item := &history.ClipboardItem{}
	var createdAt, lastCopiedAt, lastUsedAt string
	var isPinnedInt int

	err := row.Scan(&item.ID, &item.Type, &item.MimeType, &item.ContentHash, &createdAt, &lastCopiedAt, &lastUsedAt, &isPinnedInt, &item.Size)
	if err == sql.ErrNoRows {
		return nil, nil
	} else if err != nil {
		return nil, err
	}

	item.CreatedAt, _ = time.Parse(time.RFC3339, createdAt)
	item.LastCopiedAt, _ = time.Parse(time.RFC3339, lastCopiedAt)
	item.LastUsedAt, _ = time.Parse(time.RFC3339, lastUsedAt)
	item.IsPinned = isPinnedInt == 1

	return item, nil
}

// InsertTextItem writes a text entry.
func (s *SQLiteStorage) InsertTextItem(item *history.TextClipboardItem) error {
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()

	_, err = tx.Exec(`
		INSERT INTO history_items (id, type, mime_type, content_hash, created_at, last_copied_at, last_used_at, is_pinned, size_bytes)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		item.ID, item.Type, item.MimeType, item.ContentHash,
		item.CreatedAt.Format(time.RFC3339), item.LastCopiedAt.Format(time.RFC3339), item.LastUsedAt.Format(time.RFC3339),
		b2i(item.IsPinned), item.Size)
	if err != nil {
		return err
	}

	_, err = tx.Exec(`
		INSERT INTO text_items (item_id, text_content, character_count)
		VALUES (?, ?, ?)`,
		item.ID, item.Text, item.CharacterCount)
	if err != nil {
		return err
	}

	return tx.Commit()
}

// InsertImageItem writes an image entry with scaled thumbnail data.
func (s *SQLiteStorage) InsertImageItem(item *history.ImageClipboardItem) error {
	if len(item.Thumbnail) == 0 {
		w, h, thumb, err := ProcessImage(item.ImageData, 150)
		if err == nil {
			item.Width = w
			item.Height = h
			item.Thumbnail = thumb
		} else {
			// Fallback: use raw data as thumbnail and set basic dimensions
			item.Width = 0
			item.Height = 0
			item.Thumbnail = item.ImageData
		}
	}

	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()

	_, err = tx.Exec(`
		INSERT INTO history_items (id, type, mime_type, content_hash, created_at, last_copied_at, last_used_at, is_pinned, size_bytes)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		item.ID, item.Type, item.MimeType, item.ContentHash,
		item.CreatedAt.Format(time.RFC3339), item.LastCopiedAt.Format(time.RFC3339), item.LastUsedAt.Format(time.RFC3339),
		b2i(item.IsPinned), item.Size)
	if err != nil {
		return err
	}

	_, err = tx.Exec(`
		INSERT INTO image_items (item_id, width, height, thumbnail_blob, image_blob)
		VALUES (?, ?, ?, ?, ?)`,
		item.ID, item.Width, item.Height, item.Thumbnail, item.ImageData)
	if err != nil {
		return err
	}

	return tx.Commit()
}

// UpdateItemTimestamps moves item to top by updating its copied time.
func (s *SQLiteStorage) UpdateItemTimestamps(id string, copiedAt time.Time, usedAt time.Time) error {
	_, err := s.db.Exec(`
		UPDATE history_items 
		SET last_copied_at = ?, last_used_at = ? 
		WHERE id = ?`,
		copiedAt.Format(time.RFC3339), usedAt.Format(time.RFC3339), id)
	return err
}

// UpdatePinnedState pins or unpins an item.
func (s *SQLiteStorage) UpdatePinnedState(id string, isPinned bool) error {
	_, err := s.db.Exec(`UPDATE history_items SET is_pinned = ? WHERE id = ?`, b2i(isPinned), id)
	return err
}

// DeleteItem removes a clipboard item.
func (s *SQLiteStorage) DeleteItem(id string) error {
	_, err := s.db.Exec(`DELETE FROM history_items WHERE id = ?`, id)
	return err
}

// ClearHistory clears the database entries.
func (s *SQLiteStorage) ClearHistory(clearPinned bool) error {
	if clearPinned {
		_, err := s.db.Exec(`DELETE FROM history_items`)
		return err
	}
	_, err := s.db.Exec(`DELETE FROM history_items WHERE is_pinned = 0`)
	return err
}

// GetRecentItems gets items sorted by Pinned state first, then LastCopied time.
func (s *SQLiteStorage) GetRecentItems(limit int) ([]history.ClipboardItem, error) {
	query := `
		SELECT id, type, mime_type, content_hash, created_at, last_copied_at, last_used_at, is_pinned, size_bytes
		FROM history_items 
		ORDER BY is_pinned DESC, last_copied_at DESC`

	if limit > 0 {
		query += fmt.Sprintf(" LIMIT %d", limit)
	}

	rows, err := s.db.Query(query)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var items []history.ClipboardItem
	for rows.Next() {
		item := history.ClipboardItem{}
		var createdAt, lastCopiedAt, lastUsedAt string
		var isPinnedInt int

		err := rows.Scan(&item.ID, &item.Type, &item.MimeType, &item.ContentHash, &createdAt, &lastCopiedAt, &lastUsedAt, &isPinnedInt, &item.Size)
		if err != nil {
			return nil, err
		}

		item.CreatedAt, _ = time.Parse(time.RFC3339, createdAt)
		item.LastCopiedAt, _ = time.Parse(time.RFC3339, lastCopiedAt)
		item.LastUsedAt, _ = time.Parse(time.RFC3339, lastUsedAt)
		item.IsPinned = isPinnedInt == 1
		items = append(items, item)
	}

	if err := rows.Err(); err != nil {
		return nil, err
	}

	return items, nil
}

// ReadTextItemDetails retrieves the string text content of an item.
func (s *SQLiteStorage) ReadTextItemDetails(id string) (string, error) {
	var text string
	err := s.db.QueryRow(`SELECT text_content FROM text_items WHERE item_id = ?`, id).Scan(&text)
	return text, err
}

// ReadImageItemDetails retrieves the full width/height, image blob, and thumbnail.
func (s *SQLiteStorage) ReadImageItemDetails(id string) (int, int, []byte, []byte, error) {
	var width, height int
	var thumbBlob, imgBlob []byte
	err := s.db.QueryRow(`
		SELECT width, height, thumbnail_blob, image_blob 
		FROM image_items WHERE item_id = ?`, id).Scan(&width, &height, &thumbBlob, &imgBlob)
	return width, height, thumbBlob, imgBlob, err
}

// PruneHistory deletes expired items and unpinned items over the cap.
func (s *SQLiteStorage) PruneHistory(maxItems int, retentionDays int) (int64, error) {
	var rowsAffected int64

	// 1. Time-based retention cleanup
	if retentionDays > 0 {
		cutoff := time.Now().AddDate(0, 0, -retentionDays).Format(time.RFC3339)
		res, err := s.db.Exec(`DELETE FROM history_items WHERE is_pinned = 0 AND last_copied_at < ?`, cutoff)
		if err == nil {
			aff, _ := res.RowsAffected()
			rowsAffected += aff
		}
	}

	// 2. Count-based cap pruning (keeps top maxItems unpinned items)
	if maxItems > 0 {
		res, err := s.db.Exec(`
			DELETE FROM history_items 
			WHERE is_pinned = 0 
			AND id NOT IN (
				SELECT id FROM history_items 
				WHERE is_pinned = 0 
				ORDER BY last_copied_at DESC 
				LIMIT ?
			)`, maxItems)
		if err == nil {
			aff, _ := res.RowsAffected()
			rowsAffected += aff
		}
	}

	return rowsAffected, nil
}

// SearchTextItems searches for text items containing the query substring.
func (s *SQLiteStorage) SearchTextItems(query string) ([]history.ClipboardItem, error) {
	rows, err := s.db.Query(`
		SELECT h.id, h.type, h.mime_type, h.content_hash, h.created_at, h.last_copied_at, h.last_used_at, h.is_pinned, h.size_bytes
		FROM history_items h
		JOIN text_items t ON h.id = t.item_id
		WHERE t.text_content LIKE ?
		ORDER BY h.is_pinned DESC, h.last_copied_at DESC`, "%"+query+"%")
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var items []history.ClipboardItem
	for rows.Next() {
		item := history.ClipboardItem{}
		var createdAt, lastCopiedAt, lastUsedAt string
		var isPinnedInt int

		err := rows.Scan(&item.ID, &item.Type, &item.MimeType, &item.ContentHash, &createdAt, &lastCopiedAt, &lastUsedAt, &isPinnedInt, &item.Size)
		if err != nil {
			return nil, err
		}

		item.CreatedAt, _ = time.Parse(time.RFC3339, createdAt)
		item.LastCopiedAt, _ = time.Parse(time.RFC3339, lastCopiedAt)
		item.LastUsedAt, _ = time.Parse(time.RFC3339, lastUsedAt)
		item.IsPinned = isPinnedInt == 1
		items = append(items, item)
	}

	if err := rows.Err(); err != nil {
		return nil, err
	}

	return items, nil
}

// Helpers
func b2i(b bool) int {
	if b {
		return 1
	}
	return 0
}
