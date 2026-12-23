package service

import (
	"database/sql"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/xuthus5/mssh/internal/fsutil"
)

func encodeEncryptedSnapshot(data ExportData, masterKey string) ([]byte, error) {
	fingerprint, err := snapshotFingerprint(data)
	if err != nil {
		return nil, err
	}
	metadata := syncArtifactMetadata{SnapshotFingerprint: fingerprint, CreatedAt: time.Now().UTC()}
	return encodeSyncArtifact(data, masterKey, metadata, nil)
}

// writePrivateFileAtomic writes content with mode 0600 via temp+rename.
// Parent directories are created as 0700 when missing, but existing user-chosen
// directories (e.g. Desktop CSV export) are never re-chmod'ed.
func writePrivateFileAtomic(path string, content []byte) error {
	dir := filepath.Dir(path)
	if err := ensurePrivateParentDir(dir); err != nil {
		return err
	}
	if err := fsutil.WritePrivateFileAtomic(path, content, ".mssh-backup-*.tmp"); err != nil {
		return fmt.Errorf("write private file: %w", err)
	}
	return nil
}

func ensurePrivateParentDir(dir string) error {
	info, err := os.Stat(dir)
	if err == nil {
		if !info.IsDir() {
			return fmt.Errorf("parent path is not a directory")
		}
		return nil
	}
	if !os.IsNotExist(err) {
		return fmt.Errorf("stat parent directory: %w", err)
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return fmt.Errorf("create parent directory: %w", err)
	}
	return nil
}

func (s *SyncService) writeRecoveryPoint(masterKey string) error {
	data, err := s.snapshot()
	if err != nil {
		return err
	}
	return s.writeRecoveryPointData(masterKey, data)
}

func (s *SyncService) writeRecoveryPointData(masterKey string, data ExportData) error {
	fingerprint, err := snapshotFingerprint(data)
	if err != nil {
		return err
	}
	vault, err := s.artifactVault()
	if err != nil {
		return err
	}
	content, err := encodeSyncArtifact(data, masterKey, syncArtifactMetadata{SnapshotFingerprint: fingerprint, CreatedAt: time.Now().UTC()}, vault)
	if err != nil {
		return err
	}
	path, err := s.recoveryPath()
	if err != nil {
		return err
	}
	if err := writePrivateFileAtomic(path, content); err != nil {
		return err
	}
	s.logger.Info("created pre-import recovery point", "path", path)
	return nil
}

func (s *SyncService) recoveryPath() (string, error) {
	var sequence int
	var name, databasePath string
	if err := s.db.QueryRow("PRAGMA database_list").Scan(&sequence, &name, &databasePath); err != nil {
		return "", err
	}
	if databasePath == "" {
		return "", errors.New("database path is unavailable")
	}
	return filepath.Join(filepath.Dir(databasePath), syncRecoveryFileName), nil
}

func validateSnapshot(db *sql.DB, data ExportData) error {
	for _, table := range backupTables {
		rows := data.Tables[table]
		columns, err := tableColumns(db, table)
		if err != nil {
			return err
		}
		if err := validateTableRows(table, rows, columns); err != nil {
			return err
		}
		if err := validateSnapshotTable(table, rows); err != nil {
			return err
		}
	}
	return validateSnapshotMacroReferences(data.Tables["macro_groups"], data.Tables["macros"])
}

func validateSnapshotTable(table string, rows []map[string]any) error {
	switch table {
	case "session_folders":
		return validateSnapshotFolders(rows)
	case "ssh_keys":
		return validateSnapshotSSHKeys(rows)
	case "sessions":
		return validateSnapshotSessions(rows)
	case "settings":
		return validateSnapshotSettings(rows)
	case "macro_groups":
		return validateSnapshotMacroGroups(rows)
	case "macros":
		if len(rows) == 0 {
			return nil
		}
		return validateSnapshotMacros(rows)
	default:
		return nil
	}
}

func tableColumns(db *sql.DB, table string) (map[string]struct{}, error) {
	rows, err := db.Query("PRAGMA table_info(" + table + ")")
	if err != nil {
		return nil, fmt.Errorf("inspect %s: %w", table, err)
	}
	defer func() { _ = rows.Close() }()
	columns := make(map[string]struct{})
	for rows.Next() {
		var cid, notNull, primaryKey int
		var name, columnType string
		var defaultValue any
		if err := rows.Scan(&cid, &name, &columnType, &notNull, &defaultValue, &primaryKey); err != nil {
			return nil, fmt.Errorf("inspect %s: %w", table, err)
		}
		columns[name] = struct{}{}
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("inspect %s: %w", table, err)
	}
	return columns, nil
}

func validateTableRows(table string, rows []map[string]any, columns map[string]struct{}) error {
	for index, record := range rows {
		for column := range record {
			if _, ok := columns[column]; !ok {
				return fmt.Errorf("table %s row %d contains unknown column %s", table, index, column)
			}
		}
	}
	return nil
}
