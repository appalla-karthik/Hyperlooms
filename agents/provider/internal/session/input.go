package session

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"time"

	agentv1 "github.com/appalla-karthik/Hyperlooms/agents/provider/gen/hyperlooms/agent/v1"
	"google.golang.org/grpc"
)

const (
	maxRecipeInputBytes = 1 << 20
	maxInputChunks      = 64
	maxInputChunkBytes  = 32 << 10
)

type inputChunkStream interface {
	Recv() (*agentv1.ReadInputResponse, error)
}

// The signed-in control plane staged a digest of canonical manifest bytes.
// Reconstruct that exact SDK format independently of the stream metadata.
func requestManifest(data []byte) string {
	manifest := fmt.Sprintf(`{"files":[{"path":"request.json","sha256":"%x","sizeBytes":%d}],"schemaVersion":1}`, sha256.Sum256(data), len(data))
	return fmt.Sprintf("%x", sha256.Sum256([]byte(manifest)))
}

// A bounded mTLS read only. Starting work requires a fresh authorization.
func fetchInput(ctx context.Context, client agentv1.AgentArtifactServiceClient,
	journal *leaseJournal) ([]byte, error) {
	if journal == nil || journal.active == nil || journal.active.Command == nil ||
		journal.active.Command.ServerConfirmedAt == nil ||
		!journal.active.ExpiresAt.After(time.Now()) {
		return nil, fmt.Errorf("confirmed, unexpired staged command required")
	}
	lease := journal.active
	command := lease.Command
	if command.InputFileCount != 1 || command.InputTotalBytes == 0 || command.InputTotalBytes > maxRecipeInputBytes || !validSHA256(command.InputManifestSHA256) {
		return nil, fmt.Errorf("execution requires one bounded request.json manifest")
	}
	deadline := time.Now().Add(30 * time.Second)
	if lease.ExpiresAt.Before(deadline) {
		deadline = lease.ExpiresAt
	}
	readCtx, cancel := context.WithDeadline(ctx, deadline)
	defer cancel()
	stream, err := client.ReadInput(readCtx, &agentv1.ReadInputRequest{
		LeaseId: lease.LeaseID, CommandId: lease.Command.CommandID,
		FencingToken: lease.FencingToken,
	}, grpc.MaxCallRecvMsgSize(64*1024))
	if err != nil {
		return nil, fmt.Errorf("request scoped input: %w", err)
	}
	data, err := assembleInput(stream)
	if err != nil {
		return nil, err
	}
	if readCtx.Err() != nil || !lease.ExpiresAt.After(time.Now()) || journal.active != lease ||
		uint64(len(data)) != command.InputTotalBytes || requestManifest(data) != command.InputManifestSHA256 {
		clear(data)
		return nil, fmt.Errorf("input did not match the current lease and staged manifest")
	}
	return data, nil
}

func assembleInput(stream inputChunkStream) (result []byte, err error) {
	var data []byte
	defer func() {
		if err != nil {
			clear(data)
		}
	}()
	var total uint64
	var digest string
	for chunkNumber := 0; chunkNumber < maxInputChunks; chunkNumber++ {
		chunk, err := stream.Recv()
		if err == io.EOF {
			if len(data) == 0 || uint64(len(data)) != total {
				return nil, fmt.Errorf("input stream ended before declared length")
			}
			actual := sha256.Sum256(data)
			if hex.EncodeToString(actual[:]) != digest || !json.Valid(data) {
				return nil, fmt.Errorf("input digest or JSON validation failed")
			}
			return data, nil
		}
		if err != nil {
			return nil, fmt.Errorf("read input chunk: %w", err)
		}
		if chunk == nil || chunk.GetTotalBytes() == 0 ||
			chunk.GetTotalBytes() > maxRecipeInputBytes ||
			len(chunk.GetData()) == 0 || len(chunk.GetData()) > maxInputChunkBytes ||
			chunk.GetOffset() != uint64(len(data)) ||
			chunk.GetTotalBytes() < uint64(len(data)+len(chunk.GetData())) ||
			!validSHA256(chunk.GetSha256()) {
			return nil, fmt.Errorf("invalid input chunk")
		}
		if chunkNumber == 0 {
			total, digest = chunk.GetTotalBytes(), chunk.GetSha256()
			// Allocate once so a rejected stream leaves no earlier partial buffers.
			data = make([]byte, 0, total)
		} else if chunk.GetTotalBytes() != total || chunk.GetSha256() != digest {
			return nil, fmt.Errorf("input metadata changed across chunks")
		}
		data = append(data, chunk.GetData()...)
	}
	return nil, fmt.Errorf("too many input chunks")
}
