package health

import (
	"github.com/appalla-karthik/Hyperlooms/agents/provider/internal/config"
	"github.com/appalla-karthik/Hyperlooms/agents/provider/internal/status"
	"github.com/appalla-karthik/Hyperlooms/agents/provider/internal/windowsdirectml"
)

// SetupProgress is a local explanation of observed state, not an approval or
// scheduling decision. In particular, an authenticated session may have no
// qualified GPU and must never imply that sharing is enabled.
type SetupProgress struct {
	Stage string      `json:"stage"`
	Steps []SetupStep `json:"steps"`
}

type SetupStep struct {
	ID     string `json:"id"`
	State  string `json:"state"`
	Title  string `json:"title"`
	Detail string `json:"detail"`
}

func buildSetupProgress(snapshot status.Snapshot, report *windowsdirectml.SetupReport, checking bool) SetupProgress {
	progress := SetupProgress{Stage: "pairing_required", Steps: []SetupStep{
		{ID: "software", State: "complete", Title: "Agent running",
			Detail: "The local provider agent and console are running on this PC."},
		{ID: "compute", State: "pending", Title: "Local GPU check",
			Detail: "Run a local hardware and workload check. This does not approve a GPU."},
		{ID: "identity", State: "pending", Title: "Device identity",
			Detail: "Paste the pairing code from the owner dashboard."},
		{ID: "network", State: "pending", Title: "Secure connection",
			Detail: "An authenticated session has not been established."},
	}}
	if snapshot.NodeID != "" && snapshot.ControlPlane != "" {
		progress.Steps[2].State = "complete"
		progress.Steps[2].Detail = "Signed credentials are configured for this node; server authentication is separate."
		progress.Stage = "connecting"
	}
	switch snapshot.Connection {
	case "connected":
		if progress.Steps[2].State == "complete" {
			progress.Steps[3].State = "complete"
			progress.Steps[3].Detail = "The control plane accepted this device over mTLS."
			if snapshot.ControlPlane == config.HostedOrigin {
				progress.Steps[3].Detail = "The workspace verified this device's signed heartbeat."
			}
			progress.Stage = "connected"
		}
	case "connecting":
		if progress.Steps[2].State == "complete" {
			progress.Steps[3].State = "running"
			progress.Steps[3].Detail = "Waiting for an authenticated control-plane response."
		}
	case "disconnected":
		if progress.Steps[2].State == "complete" {
			progress.Steps[3].State = "attention"
			progress.Steps[3].Detail = "Connection failed or ended. Check the connection details and your network."
			progress.Stage = "connection_attention"
		}
	}
	if checking {
		progress.Steps[1].State = "running"
		progress.Steps[1].Detail = "A local compatibility check is running."
	} else if report != nil {
		if report.RuntimeRequired {
			progress.Steps[1].Detail = report.RuntimeTarget + " detected. Open Compatibility to set up DirectML."
		} else if report.LocalGpuSmokePass {
			progress.Steps[1].State = "complete"
			progress.Steps[1].Detail = "A local GPU calculation passed; operator review and job sharing are still separate."
		} else {
			progress.Steps[1].State = "attention"
			progress.Steps[1].Detail = "The local GPU calculation did not pass. See Compatibility for details."
		}
	} else if len(snapshot.GPUs) > 0 {
		progress.Steps[1].State = "observed"
		progress.Steps[1].Detail = "GPU hardware was detected, but no local workload check is recorded."
	}
	return progress
}
