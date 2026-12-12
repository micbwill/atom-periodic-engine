package main

import (
	"fmt"
	"log"
	"net/http"
	"os"

	"atom-periodic-engine/pkg/ledger"
	"atom-periodic-engine/pkg/saas"
	"atom-periodic-engine/pkg/wal"
)

func main() {
	_ = os.MkdirAll("./saas_cold", 0755)
	eng, err := wal.OpenAtomEngineDirect("/tmp/saas_hot.wal", "./saas_cold", 1<<18, 1<<20, -1)
	if err != nil {
		log.Fatal(err)
	}
	defer eng.Close()

	l := ledger.NewLedger(65536)
	defer l.Close()

	gw := saas.NewGateway(eng, l, "./saas_cold/atoms_00000001.wal", 0x9E3779B97F4A7C15, 0xBF58476D1CE4E5B9)
	gw.ProvisionTenant(1, "Demo Enterprise Tenant", "sk_live_demo_001", 1_000_000, 10_000_000)

	fmt.Println("=== ATOM CLOUD SAAS GATEWAY (:8090) ===")
	fmt.Println("Endpoints: POST /v1/transfers | GET /v1/usage | GET /v1/balance?acct=0 | GET /v1/audit.pdf")
	fmt.Println("Test Key : Authorization: Bearer sk_live_demo_001")
	log.Fatal(http.ListenAndServe(":8090", gw.Handler()))
}
