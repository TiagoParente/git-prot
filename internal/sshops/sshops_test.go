package sshops_test

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"gitprot/internal/model"
	"gitprot/internal/sshops"
)

func TestBuildSSHArgsValidation(t *testing.T) {
	args, err := sshops.BuildSSHArgs(model.ServerProfile{
		Host: "prod.exemplo.com",
		Port: 2222,
		User: "deploy",
	}, "/dev/shm/gitprot-ssh-1/id_key")
	if err != nil {
		t.Fatalf("BuildSSHArgs: %v", err)
	}
	// Ensure '--' stops flag parsing before user@host
	sepIdx := -1
	for i, a := range args {
		if a == "--" {
			sepIdx = i
		}
	}
	if sepIdx < 0 || sepIdx+1 >= len(args) || args[sepIdx+1] != "deploy@prod.exemplo.com" {
		t.Fatalf("argumentos SSH inesperados: %v", args)
	}

	if _, err := sshops.BuildSSHArgs(model.ServerProfile{Host: "-oStrictHostKeyChecking=no", User: "ubuntu", Port: 22}, ""); err == nil {
		t.Fatal("esperado erro para host começando com '-'")
	}
	if _, err := sshops.BuildSSHArgs(model.ServerProfile{Host: "10.0.0.1", User: "-root", Port: 22}, ""); err == nil {
		t.Fatal("esperado erro para user começando com '-'")
	}
	if _, err := sshops.BuildSSHArgs(model.ServerProfile{Host: "10.0.0.1", User: "ubuntu", Port: 99999}, ""); err == nil {
		t.Fatal("esperado erro para porta inválida")
	}
}

func TestMaterializeEphemeralKeyPermissions(t *testing.T) {
	dir, keyPath, err := sshops.MaterializeEphemeralKey([]byte("dummy-key"))
	if err != nil {
		t.Fatalf("MaterializeEphemeralKey: %v", err)
	}
	defer os.RemoveAll(dir)

	if filepath.Dir(keyPath) != dir {
		t.Fatalf("keyPath fora do dir efêmero: %s", keyPath)
	}
	dInfo, err := os.Stat(dir)
	if err != nil || dInfo.Mode().Perm() != 0o700 {
		t.Fatalf("permissão esperada 0700 no dir, obtido: %v %o", err, dInfo.Mode().Perm())
	}
	kInfo, err := os.Stat(keyPath)
	if err != nil || kInfo.Mode().Perm() != 0o600 {
		t.Fatalf("permissão esperada 0600 na chave, obtido: %v %o", err, kInfo.Mode().Perm())
	}
}

func TestStartDeployRejectsEmptyCmdAndBadHost(t *testing.T) {
	mgr := sshops.NewManager()
	defer mgr.Cleanup()

	if _, err := mgr.StartDeploy(
		context.Background(),
		model.ServerProfile{ID: "1", Host: "10.0.0.1", User: "ubuntu", Port: 22, DeployCmd: "   "},
		nil, "",
		func(model.DeployLogEvent) {},
		func(model.DeployDoneEvent) {},
	); err == nil {
		t.Fatal("esperado erro para deploy_cmd vazio")
	}

	if _, err := mgr.StartDeploy(
		context.Background(),
		model.ServerProfile{ID: "1", Host: "-bad", User: "ubuntu", Port: 22, DeployCmd: "echo hi"},
		nil, "",
		func(model.DeployLogEvent) {},
		func(model.DeployDoneEvent) {},
	); err == nil {
		t.Fatal("esperado erro para host inválido")
	}
}
