//go:build !demo

package main

import (
	"log"

	"gitprot/internal/github"
	"gitprot/internal/sshops"
	"gitprot/internal/updater"
	"gitprot/internal/vault"
)

// NewApp constructs the application controller with OS keyring-backed vault management.
func NewApp() *App {
	dbPath, err := vault.DefaultDBPath()
	if err != nil {
		log.Fatalf("erro ao resolver diretório de configuração do gitProt: %v", err)
	}
	return &App{
		vault:    vault.NewManager(dbPath, vault.OSKeyring{}),
		ghClient: github.NewClient(),
		ssh:      sshops.NewManager(),
		updater:  updater.NewClient(),
	}
}
