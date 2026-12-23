package service

import (
	"errors"
	"fmt"

	"github.com/xuthus5/mssh/internal/model"
	"github.com/xuthus5/mssh/internal/store"
)

const syncDataChangedEvent = "sync:data-changed"

type syncLifecycle interface {
	PrepareDestructiveSync() error
}

func (s *SyncService) RestoreVersion(id int64) error {
	if id <= 0 {
		return errors.New("invalid sync version id")
	}
	if err := s.beginSyncOperation(); err != nil {
		return err
	}
	defer s.operationMu.Unlock()
	config, err := s.loadConfig()
	if err != nil {
		return err
	}
	version, err := store.GetSyncVersion(s.db, id)
	if err != nil {
		return err
	}
	if version == nil {
		return errors.New("sync version not found")
	}
	content, err := readBoundedRegularFile(s.versionFilePath(*version), "sync version", maxCloudBackupSize)
	if err != nil {
		return err
	}
	if err := s.restoreVersionData(config, content); err != nil {
		return err
	}
	s.markPending("已恢复本地版本，等待同步")
	s.recordSyncEvent("restore", config, model.SyncEventSuccess, version.ID, version.VersionNumber, "已恢复本地版本")
	s.notifyDataChanged()
	return nil
}

func (s *SyncService) restoreVersionData(config model.SyncConfig, content []byte) error {
	return withCryptoOperation(s.crypto, func() error {
		masterKey, err := s.masterKey()
		if err != nil {
			return err
		}
		artifact, err := decodeSyncArtifact(content, masterKey)
		if err != nil {
			return err
		}
		if err := validateSnapshot(s.db, artifact.Data); err != nil {
			return err
		}
		if err := s.prepareDestructiveSync(config, "pre-restore"); err != nil {
			return err
		}
		if err := s.restore(artifact.Data); err != nil {
			return err
		}
		return s.applyRestoredProxySettingsWithinCryptoOperation()
	})
}

func (s *SyncService) ResetLocalData() error {
	if err := s.beginSyncOperation(); err != nil {
		return err
	}
	defer s.operationMu.Unlock()
	config, err := s.loadConfig()
	if err != nil {
		return err
	}
	err = withCryptoOperation(s.crypto, func() error {
		if prepareErr := s.prepareDestructiveSync(config, "pre-reset"); prepareErr != nil {
			return prepareErr
		}
		return s.clearSynchronizedData()
	})
	if err != nil {
		return err
	}
	s.markPending("本地业务数据已清空，等待同步")
	s.recordSyncEvent("reset", config, model.SyncEventSuccess, 0, 0, "已清空本地业务数据")
	s.notifyDataChanged()
	return nil
}

func (s *SyncService) prepareDestructiveSync(config model.SyncConfig, source string) error {
	if s.lifecycle != nil {
		if err := s.lifecycle.PrepareDestructiveSync(); err != nil {
			return err
		}
	}
	_, err := s.saveCurrentVersion(config.Provider, source, true)
	return err
}

func (s *SyncService) clearSynchronizedData() error {
	tx, err := s.db.Begin()
	if err != nil {
		return fmt.Errorf("begin sync reset: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := tx.Exec("UPDATE session_logs SET session_id = NULL"); err != nil {
		return fmt.Errorf("detach session logs: %w", err)
	}
	for _, table := range []string{"tunnels", "session_tags", "sessions", "asset_tags", "asset_projects", "asset_environments", "ssh_keys", "session_folders", "macros", "macro_groups", "serial_ports"} {
		if _, err := tx.Exec("DELETE FROM " + table); err != nil {
			return fmt.Errorf("clear %s: %w", table, err)
		}
	}
	if _, err := tx.Exec("INSERT INTO session_folders (name, is_default) VALUES ('默认分组', 1)"); err != nil {
		return fmt.Errorf("recreate default folder: %w", err)
	}
	if _, err := tx.Exec("INSERT INTO macro_groups (name, is_default) VALUES (?, 1)", model.DefaultMacroGroupName); err != nil {
		return fmt.Errorf("recreate default macro group: %w", err)
	}
	return tx.Commit()
}

func (s *SyncService) notifyDataChanged() {
	if s.eventBus != nil {
		s.eventBus.Emit(syncDataChangedEvent, map[string]bool{"changed": true})
	}
}
