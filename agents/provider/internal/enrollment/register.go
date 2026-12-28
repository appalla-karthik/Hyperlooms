package enrollment

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/appalla-karthik/Hyperlooms/agents/provider/internal/nativegpu"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"time"

	"github.com/appalla-karthik/Hyperlooms/agents/provider/internal/config"
	"github.com/appalla-karthik/Hyperlooms/agents/provider/internal/windowsdirectml"
)

// Only the commitment goes into the browser. Keep the nonce, report and key on the PC.
type Registration struct {
	Challenge                  string
	Checked                    time.Time
	Node                       string
	profile                    config.ConnectionFile
	key                        ed25519.PrivateKey
	public, nonce, body, owner string
}

type hardwareReport struct {
	Version int    `json:"version"`
	Checked int64  `json:"checked"`
	Passed  bool   `json:"passed"`
	Values  int    `json:"values"`
	GPU     string `json:"gpu"`
	Model   string `json:"model"`
	VRAM    uint64 `json:"vram"`
	Driver  string `json:"driver"`
	Runtime string `json:"runtime"`
	Digest  string `json:"digest"`
}

func BeginRegistration(node string, r windowsdirectml.SetupReport, checked time.Time, gib int) (*Registration, error) {
	native := r.RuntimeTarget == "digits" && r.RecipeDigest == nativegpu.Digest && r.VerifiedValues == nativegpu.Values && r.DirectMLVersion == "digits-v1"
	if !r.LocalGpuSmokePass || (!native && r.VerifiedValues != 256) || r.GPUUUID == "" || r.DriverVersion == "" ||
		r.TorchVersion == "" || r.DirectMLVersion == "" || (!native && r.RecipeDigest != windowsdirectml.TrialDigest(r.AdapterName)) ||
		time.Since(checked) > 15*time.Minute || time.Since(checked) < 0 ||
		r.SharedMemory != (native || r.AdapterName == windowsdirectml.Intel620Model) || r.SharedMemory != (gib == 0) || gib < 0 || gib > 64 {
		return nil, errors.New("Run a fresh GPU check and confirm dedicated memory for Radeon.")
	}
	data, err := json.Marshal(hardwareReport{1, checked.UnixMilli(), true, r.VerifiedValues, r.GPUUUID, r.AdapterName,
		uint64(gib) << 30, r.DriverVersion, r.TorchVersion + "/" + r.DirectMLVersion, r.RecipeDigest})
	if err != nil {
		return nil, ErrProfile
	}
	var nonce [32]byte
	rand.Read(nonce[:])
	reg := &Registration{Node: node, Checked: checked, nonce: fmt.Sprintf("%x", nonce), body: base64.RawURLEncoding.EncodeToString(data)}
	if node != "" {
		reg.profile, err = config.HostedProfile(node)
		if err != nil {
			return nil, ErrProfile
		}
		seed, err := readBounded(reg.profile.ClientKey)
		if err != nil || len(seed) != ed25519.SeedSize {
			return nil, ErrProfile
		}
		reg.key = ed25519.NewKeyFromSeed(seed)
	} else {
		root, err := DefaultRoot()
		if err != nil {
			return nil, ErrProfile
		}
		_, reg.key, err = ed25519.GenerateKey(rand.Reader)
		if err != nil {
			return nil, ErrProfile
		}
		dir := filepath.Join(root, "hosted-"+reg.nonce)
		reg.profile = config.ConnectionFile{SchemaVersion: 2, ClientKey: filepath.Join(dir, "device.seed"), StateDir: filepath.Join(dir, "state")}
	}
	pub, err := x509.MarshalPKIXPublicKey(reg.key.Public())
	if err != nil {
		return nil, ErrProfile
	}
	reg.public = base64.RawURLEncoding.EncodeToString(pub)
	reg.Challenge = digest([]byte(reg.public + "/" + reg.nonce))
	return reg, nil
}

type confirmation struct{ Owner, Account, NodeID string }

func (r *Registration) exchange(ctx context.Context, client *http.Client, origin, owner string) (confirmation, error) {
	var out confirmation
	res, err := devicePost(ctx, client, origin, "register", map[string]string{
		"X-HL-Key": r.public, "X-HL-Nonce": r.nonce, "X-HL-Report": r.body, "X-HL-Owner": owner,
	}, r.key, "HL3/register/"+r.Challenge+"/"+owner+"/"+r.body)
	if err != nil {
		return out, err
	}
	defer res.Body.Close()
	if res.StatusCode == 403 {
		return out, errors.New("Confirm the same account in the browser. If expired, start again with a fresh check.")
	}
	if res.StatusCode != 200 || json.NewDecoder(io.LimitReader(res.Body, 2048)).Decode(&out) != nil ||
		out.Owner == "" || out.Account == "" {
		return out, errHosted
	}
	return out, nil
}

func (r *Registration) CheckAccount(ctx context.Context) (string, error) {
	client := hostedClient()
	defer client.CloseIdleConnections()
	out, err := r.exchange(ctx, client, config.HostedOrigin, "check")
	if err != nil {
		return "", err
	}
	r.owner = out.Owner
	return out.Account, nil
}

func (r *Registration) Finish(ctx context.Context) (string, error) {
	if r.owner == "" {
		return "", errors.New("Check the account before registering.")
	}
	if r.Node == "" {
		path := r.profile.ClientKey
		if os.MkdirAll(filepath.Dir(path), 0700) != nil {
			return "", ErrProfile
		}
		if err := writeNew(path, r.key.Seed()); err != nil {
			seed, err := readBounded(path)
			if err != nil || len(seed) != ed25519.SeedSize || !ed25519.NewKeyFromSeed(seed).Equal(r.key) {
				return "", ErrProfile
			}
		}
	}
	client := hostedClient()
	defer client.CloseIdleConnections()
	out, err := r.exchange(ctx, client, config.HostedOrigin, r.owner)
	if err != nil {
		return "", err
	}
	if !nodeIDPattern.MatchString(out.NodeID) || out.Owner != r.owner || (r.Node != "" && r.Node != out.NodeID) {
		return "", ErrProfile
	}
	if r.Node == "" {
		r.profile.NodeID = out.NodeID
		data, err := json.Marshal(r.profile)
		if err != nil || config.EnsureConnectionProfile(data) != nil {
			return "", ErrProfile
		}
	}
	return out.NodeID, nil
}
