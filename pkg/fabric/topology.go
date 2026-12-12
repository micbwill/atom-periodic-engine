// Package fabric orchestrates multi-node Clusters (bonded by MoleculeSpec + Paxos quorum)
// and federated Sovereign Fabrics linking edge workbenches to Canadian data centers.
package fabric

import (
	"encoding/json"
	"fmt"
	"sort"

	"atom-periodic-engine/pkg/molecules"
)

type ClusterNodeSpec struct {
	NodeID   string `json:"node_id"`
	Host     string `json:"host"`
	Role     string `json:"role"` // "primary", "replica", "edge-workbench"
	NixFlake string `json:"nix_flake_target"`
}

type Cluster struct {
	ID           string            `json:"cluster_id"`
	Region       string            `json:"region"` // e.g., "CA-BC-BURNABY", "CA-BC-VANCOUVER"
	MoleculeID   string            `json:"molecule_id"`
	QuorumSize   int               `json:"quorum_size"`
	Nodes        []ClusterNodeSpec `json:"nodes"`
}

type FabricLink struct {
	FromClusterID string `json:"from_cluster_id"`
	ToClusterID   string `json:"to_cluster_id"`
	TransportMode string `json:"transport_mode"` // "shadow-tap", "airgap-diode", "sendmmsg-quorum"
}

type SovereignFabric struct {
	Name         string             `json:"name"`
	Jurisdiction string             `json:"jurisdiction"`
	Clusters     map[string]Cluster `json:"clusters"`
	Links        []FabricLink       `json:"links"`
}

func NewSovereignFabric(name, jurisdiction string) *SovereignFabric {
	return &SovereignFabric{
		Name:         name,
		Jurisdiction: jurisdiction,
		Clusters:     make(map[string]Cluster),
	}
}

func (f *SovereignFabric) AddCluster(syn *molecules.Synthesizer, c Cluster) error {
	if _, ok := syn.Specs[c.MoleculeID]; !ok {
		return fmt.Errorf("cluster %s references unknown molecule %s", c.ID, c.MoleculeID)
	}
	f.Clusters[c.ID] = c
	return nil
}

func (f *SovereignFabric) Connect(fromID, toID, transportMode string) error {
	if _, ok := f.Clusters[fromID]; !ok {
		return fmt.Errorf("unknown source cluster: %s", fromID)
	}
	if _, ok := f.Clusters[toID]; !ok {
		return fmt.Errorf("unknown destination cluster: %s", toID)
	}
	f.Links = append(f.Links, FabricLink{
		FromClusterID: fromID,
		ToClusterID:   toID,
		TransportMode: transportMode,
	})
	return nil
}

// BuildBritishColumbiaFabric constructs the reference Burnaby Assistive Lab <->
// Vancouver Sovereign Cloud topology.
func BuildBritishColumbiaFabric(syn *molecules.Synthesizer) (*SovereignFabric, error) {
	fab := NewSovereignFabric("BC-Sovereign-Assistive-And-Cloud-Fabric", "CA-BC")

	if err := fab.AddCluster(syn, Cluster{
		ID:         "cluster-burnaby-lab-01",
		Region:     "CA-BC-BURNABY",
		MoleculeID: "ca.epistemic/burnaby-factory-edge",
		QuorumSize: 1,
		Nodes: []ClusterNodeSpec{
			{NodeID: "burnaby-bench-01", Host: "10.10.1.10", Role: "edge-workbench", NixFlake: ".#factory-edge"},
		},
	}); err != nil {
		return nil, err
	}

	if err := fab.AddCluster(syn, Cluster{
		ID:         "cluster-vancouver-core-01",
		Region:     "CA-BC-VANCOUVER",
		MoleculeID: "ca.epistemic/sovereign-cloud-full",
		QuorumSize: 2,
		Nodes: []ClusterNodeSpec{
			{NodeID: "van-sovereign-01", Host: "10.20.0.11", Role: "primary", NixFlake: ".#sovereign-cloud"},
			{NodeID: "van-sovereign-02", Host: "10.20.0.12", Role: "replica", NixFlake: ".#sovereign-cloud"},
			{NodeID: "van-sovereign-03", Host: "10.20.0.13", Role: "replica", NixFlake: ".#sovereign-cloud"},
		},
	}); err != nil {
		return nil, err
	}

	if err := fab.AddCluster(syn, Cluster{
		ID:         "cluster-burnaby-qpu-01",
		Region:     "CA-BC-BURNABY-QPU",
		MoleculeID: "ca.epistemic/quantum-hybrid-burnaby",
		QuorumSize: 1,
		Nodes: []ClusterNodeSpec{
			{NodeID: "burnaby-qpu-bridge-01", Host: "10.30.0.10", Role: "qpu-hybrid-gateway", NixFlake: ".#sovereign-cloud"},
		},
	}); err != nil {
		return nil, err
	}
	if err := fab.Connect("cluster-burnaby-qpu-01", "cluster-vancouver-core-01", "sendmmsg-quorum"); err != nil {
		return nil, err
	}
	if err := fab.Connect("cluster-burnaby-lab-01", "cluster-vancouver-core-01", "shadow-tap"); err != nil {
		return nil, err
	}
	return fab, nil
}

func (f *SovereignFabric) TopologyJSON() ([]byte, error) {
	keys := make([]string, 0, len(f.Clusters))
	for k := range f.Clusters {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return json.MarshalIndent(f, "", "  ")
}
