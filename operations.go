package main

import (
	"errors"
	"fmt"
	"path/filepath"
	"strings"
)

func (g installation) source(receipt string) (string, error) {
	path := g.download()
	if strings.TrimSpace(receipt) != "" {
		match := receiptPattern.FindStringSubmatch(receipt)
		if match == nil || match[3] != fmt.Sprint(phaseManifest) {
			return "", errors.New("Paste Steam’s full “Depot download complete” line for the July 25 build. Leave this field blank if the Steam manifest is cached.")
		}
		path = filepath.Clean(match[1])
	}
	if !g.isDownload(path) {
		return "", errors.New("Choose a download from one of your Steam libraries. Check the path in the completion line.")
	}
	if !exists(path) {
		return "", fmt.Errorf("Finish the download in Steam first. No Phase 2 download was found at %s", path)
	}
	return path, nil
}

func (g installation) rollback(p profile, state switchState, src, receipt string, progress progressFunc) error {
	if state != ready && state != cached {
		return errors.New("The original installation is already backed up. Use Restore Backup first.")
	}
	if g.updateGuarded() {
		return errors.New("A Steam setting is still backed up. Choose Restore Backup and restore game files first.")
	}
	policyStarted := false
	err := g.switchFiles(state, src, receipt, progress, func() error {
		progress("Backing up player files", 100)
		if _, err := p.backup(g, "Before Phase 2 rollback"); err != nil {
			return fmt.Errorf("Player backup failed before switching. %w", err)
		}
		progress("Saving Steam update preference", 100)
		policyStarted = true
		return g.protectUpdates()
	})
	if err != nil && policyStarted {
		return errors.Join(err, g.restoreUpdates())
	}
	return err
}

func (g installation) restoreGame(state switchState, progress progressFunc) error {
	if err := checkIdle(); err != nil {
		return err
	}
	actual, err := g.state()
	if err != nil {
		return err
	}
	if actual != state {
		return errors.New("The installation changed. Please rescan.")
	}
	if state == phaseActive || state == interrupted {
		progress("Restoring the game folder", 35)
		if err = g.change(state, "", "", progress); err != nil {
			return err
		}
	} else if !g.updateGuarded() {
		return errors.New("No original game backup is waiting to be restored.")
	}
	progress("Restoring Steam update preference", 95)
	if err = g.restoreUpdates(); err != nil {
		return fmt.Errorf("The original game is in place. Retry Restore Game Files to finish restoring the Steam preference. %w", err)
	}
	return nil
}
