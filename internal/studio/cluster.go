package studio

// Local addition (distributed-agent): AX_STUDIO_CONTEXT points Studio at an
// existing multi-machine cluster instead of the one `ax local` manages.

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/agentexecutor/studio/internal/kube"
)

// clusterContext is the kubeconfig context of the existing cluster, or "" for
// Studio's usual behaviour.
func clusterContext() string { return strings.TrimSpace(os.Getenv("AX_STUDIO_CONTEXT")) }

// refuseLocal answers setup, stop and delete requests in cluster mode. They run
// `ax local`, which would act on a different cluster: the one in Docker here.
func refuseLocal(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if name := clusterContext(); name != "" {
			writeError(w, http.StatusForbidden, "Studio can't set up, stop or remove "+name+". Use the Ansible playbook.")
			return
		}
		next(w, r)
	}
}

// clusterStatus reports the cluster the way `ax local status` would.
func (s *Server) clusterStatus(ctx context.Context, name string) localStatus {
	return localStatus{LocalClusterInfo: LocalClusterInfo{
		Name: name, State: stateRunning, KubeContext: name,
		SubstrateStatus: s.deploymentStatus(ctx, name, "ate-system", "ate-api-server"),
		AXStatus:        s.deploymentStatus(ctx, name, s.axNamespace, "ax-server"),
	}}
}

func (s *Server) deploymentStatus(ctx context.Context, kubeCtx, ns, name string) string {
	kubectl, err := kube.ResolveKubectl(s.runner)
	if err != nil {
		return "NotInstalled"
	}
	c, cancel := context.WithTimeout(ctx, 6*time.Second)
	defer cancel()
	res, err := s.runner.Run(c, kube.Spec{Name: kubectl, Args: []string{"--context", kubeCtx, "--request-timeout=5s", "-n", ns,
		"get", "deployment", name, "-o", "jsonpath={.status.availableReplicas}/{.spec.replicas}"}})
	if err != nil {
		return "NotInstalled"
	}
	ready := strings.TrimSpace(res.Stdout)
	if strings.HasPrefix(ready, "/") {
		ready = "0" + ready
	}
	return fmt.Sprintf("%s (%s available)", name, ready)
}

// Machine is one node with sandbox workers, and the room its tasks use.
type Machine struct {
	Name     string `json:"name"`
	Chip     string `json:"chip"`
	Ready    bool   `json:"ready"`
	Tasks    int    `json:"tasks"`
	CPUUsed  int64  `json:"cpuUsed"`
	CPUTotal int64  `json:"cpuTotal"`
	MemUsed  int64  `json:"memUsed"`
	MemTotal int64  `json:"memTotal"`
}

// Placement says where a task runs, or (Live false) which machine still holds
// its files. An empty Machine means any suitable machine can take it.
type Placement struct {
	Machine string `json:"machine"`
	Live    bool   `json:"live"`
}

type amount struct {
	Actors        int64  `json:"actors"`
	CPUMillicores string `json:"cpuMillicores"`
	MemoryBytes   string `json:"memoryBytes"`
}

func parseMachines(raw []byte) ([]Machine, error) {
	var doc struct {
		Workers []struct {
			NodeName string            `json:"nodeName"`
			Labels   map[string]string `json:"labels"`
			Status   struct {
				State     string `json:"state"`
				Capacity  amount `json:"capacity"`
				Allocated amount `json:"allocated"`
			} `json:"status"`
		} `json:"workers"`
	}
	if err := json.Unmarshal(raw, &doc); err != nil {
		return nil, err
	}
	num := func(v string) int64 { n, _ := strconv.ParseInt(v, 10, 64); return n }
	byName := map[string]*Machine{}
	for _, w := range doc.Workers {
		m := byName[w.NodeName]
		if m == nil {
			m = &Machine{Name: w.NodeName, Chip: w.Labels["chip"]}
			byName[w.NodeName] = m
		}
		if w.Status.State != "WORKER_STATE_ACTIVE" {
			continue // its room can't be used
		}
		m.Ready = true
		m.Tasks += int(w.Status.Allocated.Actors)
		m.CPUUsed += num(w.Status.Allocated.CPUMillicores)
		m.CPUTotal += num(w.Status.Capacity.CPUMillicores)
		m.MemUsed += num(w.Status.Allocated.MemoryBytes)
		m.MemTotal += num(w.Status.Capacity.MemoryBytes)
	}
	out := make([]Machine, 0, len(byName))
	for _, m := range byName {
		out = append(out, *m)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out, nil
}

// machineLabel is the worker pool label that names a pool's one machine.
const machineLabel = "machine"

func parsePlacements(raw []byte) (map[string]Placement, error) {
	var doc struct {
		Actors []struct {
			Metadata struct {
				Name string `json:"name"`
			} `json:"metadata"`
			Status struct {
				AssignedNode     string `json:"assignedNode"`
				WorkerAssignment *struct {
					NodeName string `json:"nodeName"`
				} `json:"workerAssignment"`
			} `json:"status"`
			WorkerSelector struct {
				MatchLabels map[string]string `json:"matchLabels"`
			} `json:"workerSelector"`
		} `json:"actors"`
	}
	if err := json.Unmarshal(raw, &doc); err != nil {
		return nil, err
	}
	out := map[string]Placement{}
	for _, a := range doc.Actors {
		p := Placement{Machine: a.Status.AssignedNode}
		// Substrate forgets the node of a suspended actor. One that is kept on a
		// machine by its worker selector still says which machine holds it.
		if p.Machine == "" {
			p.Machine = a.WorkerSelector.MatchLabels[machineLabel]
		}
		if w := a.Status.WorkerAssignment; w != nil && w.NodeName != "" {
			p = Placement{Machine: w.NodeName, Live: true}
		}
		out[a.Metadata.Name] = p
	}
	return out, nil
}

// handleCluster serves GET /api/cluster?atespace=: the machines, and where each task is.
func (s *Server) handleCluster(w http.ResponseWriter, r *http.Request) {
	name := clusterContext()
	if name == "" {
		writeJSON(w, http.StatusOK, map[string]any{"machines": []Machine{}, "tasks": map[string]Placement{}})
		return
	}
	_, atespace, err := taskScope(name, r.URL.Query().Get("atespace"))
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	bin := "kubectl-ate"
	if dir := kube.BinDir(); dir != "" && fileExists(dir+"/"+bin) {
		bin = dir + "/" + bin
	}
	get := func(args ...string) ([]byte, error) {
		c, cancel := context.WithTimeout(r.Context(), 10*time.Second)
		defer cancel()
		res, err := s.runner.Run(c, kube.Spec{Name: bin, Args: append([]string{"--context", name, "get", "-o", "json"}, args...)})
		if err != nil {
			return nil, fmt.Errorf("asking Substrate for %s: %s", args[0], nonEmptyStr(lastLine(res.Stderr), err.Error()))
		}
		return []byte(res.Stdout), nil
	}
	workers, err := get("workers")
	if err != nil {
		writeError(w, http.StatusBadGateway, err.Error())
		return
	}
	actors, err := get("actors", "-a", atespace)
	if err != nil {
		writeError(w, http.StatusBadGateway, err.Error())
		return
	}
	machines, err := parseMachines(workers)
	if err != nil {
		writeError(w, http.StatusBadGateway, "reading Substrate's workers: "+err.Error())
		return
	}
	places, err := parsePlacements(actors)
	if err != nil {
		writeError(w, http.StatusBadGateway, "reading Substrate's actors: "+err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"machines": machines, "tasks": places})
}
