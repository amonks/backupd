package env

import (
	"context"
	"fmt"

	"monks.co/backupd/config"
	"monks.co/backupd/logger"
	"monks.co/backupd/model"
)

type Env struct {
	Local, Remote *ZFS

	// OnProgress, when set, receives cumulative progress for the
	// in-flight transfer: bytes piped so far and the expected total.
	// Transfers run one at a time, so a single callback suffices.
	OnProgress func(sent, total int64)
}

func New(config *config.Config) *Env {
	return &Env{
		Local: NewZFS(config.Local.Root, &LocalExecutor{Escalate: config.Local.Escalate}),
		Remote: NewZFS(
			config.Remote.Root,
			NewRemote(
				config.Remote.SSHKey,
				config.Remote.SSHHost,
			),
		),
	}
}

func (env *Env) transfer(ctx context.Context, logger *logger.Logger, dataset model.DatasetName, sizeDesc string, force bool, sendArgs ...string) error {
	if env.Local.readOnly || env.Remote.readOnly {
		panic("read only")
	}
	send := env.Local.Command(sendArgs...)
	recvArgs := []string{"zfs", "receive", "-s"}
	if force {
		recvArgs = append(recvArgs, "-F")
	}
	recvArgs = append(recvArgs, env.Remote.WithPrefix(dataset))
	recv := env.Remote.Command(recvArgs...)

	size, err := env.Local.Size(logger, sendArgs)
	if err != nil {
		return fmt.Errorf("getting size of %s: %w", sizeDesc, err)
	}
	return Pipe(ctx, logger, size, env.OnProgress, send, recv)
}

func (env *Env) Resume(ctx context.Context, logger *logger.Logger, dataset model.DatasetName, token string) error {
	return env.transfer(ctx, logger, dataset, "resume", false,
		"zfs", "send", "--raw", "-t", token)
}

// TransferInitialSnapshot sends a full snapshot into a remote dataset
// that does not exist yet. The receive creates only the leaf: a nested
// dataset's remote parent must already exist, which it does whenever
// the parent — itself a dataset under the same root — has replicated,
// and the daemon holds the child back until then. The parent is never
// created here: a plain create cannot succeed under an encrypted
// remote whose keys are never loaded, and an empty placeholder would
// collide with the parent's own initial receive.
func (env *Env) TransferInitialSnapshot(ctx context.Context, logger *logger.Logger, dataset model.DatasetName, snapshot string) error {
	return env.transfer(ctx, logger, dataset, fmt.Sprintf("transfer '%s'", snapshot), false,
		"zfs", "send", "--raw", fmt.Sprintf("%s@%s", env.Local.WithPrefix(dataset), snapshot))
}

func (env *Env) TransferSnapshot(ctx context.Context, logger *logger.Logger, dataset model.DatasetName, snapshot string) error {
	return env.transfer(ctx, logger, dataset, fmt.Sprintf("transfer '%s'", snapshot), true,
		"zfs", "send", "--raw", fmt.Sprintf("%s %s", env.Local.WithPrefix(dataset), snapshot))
}

func (env *Env) TransferSnapshotIncrementally(ctx context.Context, logger *logger.Logger, dataset model.DatasetName, from, to string) error {
	return env.transfer(ctx, logger, dataset, fmt.Sprintf("range transfer from '%s' to '%s'", from, to), true,
		"zfs", "send", "--raw", "-i",
		fmt.Sprintf("%s@%s", env.Local.WithPrefix(dataset), from),
		fmt.Sprintf("%s@%s", env.Local.WithPrefix(dataset), to))
}

// CreateSnapshotRecursively creates a recursive snapshot for the configured root
func (env *Env) CreateSnapshotRecursively(ctx context.Context, logger *logger.Logger, root string, periodicity string) error {
	if err := env.Local.CreateSnapshot(logger, root, periodicity); err != nil {
		return fmt.Errorf("creating snapshot: %w", err)
	}
	return nil
}
