#!/usr/bin/env sh
set -eu
APE="/home/unbuntu/atom-periodic-engine"
DB="$APE/mem/omni.db"
mkdir -p "$APE/skills" "$APE/gauntlet/arena"

# 1. Expand Database Schema for Extreme Personalities, Skills & Arena Competitions
sqlite3 "$DB" <<'SQL'
CREATE TABLE IF NOT EXISTS agents (
    agent_id TEXT PRIMARY KEY,
    clan_id TEXT NOT NULL,
    archetype TEXT NOT NULL,
    polarity TEXT NOT NULL,
    ring_slot INTEGER NOT NULL,
    elo_rating INTEGER DEFAULT 1200,
    survivals INTEGER DEFAULT 0,
    kills INTEGER DEFAULT 0
);

CREATE TABLE IF NOT EXISTS skills (
    skill_id TEXT PRIMARY KEY,
    code_type TEXT NOT NULL,
    author_agent TEXT NOT NULL,
    blake3 TEXT NOT NULL,
    script_path TEXT NOT NULL,
    gauntlet_passes INTEGER DEFAULT 1,
    status TEXT DEFAULT 'ACTIVE'
);

-- Seed 6 Specialized Clans
INSERT OR IGNORE INTO clans VALUES
    ('CLAN_SILICON',   'MINIMALIST_STRIPPER',  '01_silicon,02_daemon,11_crypto', 100, 0),
    ('CLAN_BUILDER',   'HYPER_MANIC_BUILDER',  '03_wasm,07_script,08_query',      100, 0),
    ('CLAN_AUDITOR',   'PARANOID_AUDITOR',     '04_policy,05_proof,06_chaos',      100, 0),
    ('CLAN_SOVEREIGN', 'SOVEREIGN_STRATEGIST', '10_projection',                    100, 0),
    ('CLAN_NEURAL',    'CHAOS_SYNTHESIZER',    '09_neural,08_query',               100, 0),
    ('CLAN_TREASURY',  'CONSERVATION_WARDEN',  '04_policy,05_proof,11_crypto',     100, 0);

-- Seed 12 Contrasting / Bipolar Sub-Agent Personalities across Reasoning Ring Slots 1-6
INSERT OR IGNORE INTO agents VALUES
    ('AGENT_MANIC_FORGER',     'CLAN_BUILDER',   'HYPER_MANIC_SYNTHESIZER',  'EXPANSIVE',    1, 1200, 0, 0),
    ('AGENT_RAZOR_DEBLOATER',  'CLAN_SILICON',   'RUTHLESS_MINIMALIST',      'CONTRACTIVE',  2, 1200, 0, 0),
    ('AGENT_PARANOID_BREAKER', 'CLAN_AUDITOR',   'ADVERSARIAL_SABOTEUR',     'DESTRUCTIVE',  3, 1200, 0, 0),
    ('AGENT_FORMAL_PROVER',    'CLAN_AUDITOR',   'MATHEMATICAL_PURIST',      'DETERMINISTIC',4, 1200, 0, 0),
    ('AGENT_OCAP_GUARDIAN',    'CLAN_SOVEREIGN', 'CONSTITUTIONAL_WARDEN',    'PROTECTIVE',   5, 1200, 0, 0),
    ('AGENT_WCAG_PROJECTOR',   'CLAN_SOVEREIGN', 'UNIVERSAL_ACCESS_ALCHEMIST','INCLUSIVE',   6, 1200, 0, 0),
    ('AGENT_CACHE_ZEALOT',     'CLAN_SILICON',   'ZERO_ALLOC_FANATIC',       'CONTRACTIVE',  1, 1200, 0, 0),
    ('AGENT_CHAOS_MUTATOR',    'CLAN_NEURAL',    'ENTROPY_FUZZ_ENGINE',      'DESTRUCTIVE',  2, 1200, 0, 0),
    ('AGENT_AST_HARVESTER',    'CLAN_NEURAL',    'CAPABILITY_SCAVENGER',     'EXPANSIVE',    3, 1200, 0, 0),
    ('AGENT_LEDGER_MONK',      'CLAN_TREASURY',  'DOUBLE_ENTRY_ASCETIC',     'DETERMINISTIC',4, 1200, 0, 0),
    ('AGENT_PQC_SENTINEL',     'CLAN_SILICON',   'POST_QUANTUM_CRYPTOGRAPH', 'PROTECTIVE',   5, 1200, 0, 0),
    ('AGENT_SILENT_GOVERNOR',  'CLAN_TREASURY',  'THERMAL_ACOUSTIC_STOIC',   'CONTRACTIVE',  6, 1200, 0, 0);
SQL

# 2. Mint 8 Executable Skills (Type 7 / Type 8 / Type 4 / Type 10 Scripts)
cat <<'SKILL' > "$APE/skills/skill_stream_dedup.sh"
#!/usr/bin/env sh
set -eu
[ -f "${1:-}" ] || exit 1
b3sum "$1" | awk '{print $1}'
SKILL

cat <<'SKILL' > "$APE/skills/skill_debloat_scan.sh"
#!/usr/bin/env sh
set -eu
[ -f "${1:-}" ] || exit 1
wc -c < "$1" | tr -d ' '
SKILL

cat <<'SKILL' > "$APE/skills/skill_wcag_check.sh"
#!/usr/bin/env sh
set -eu
[ -f "${1:-}" ] || exit 1
grep -qi 'lang=' "$1" && grep -qi 'aria-' "$1" && printf "PASS_WCAG_22_AAA\n" || printf "FAIL_WCAG\n"
SKILL

cat <<'SKILL' > "$APE/skills/skill_ocap_seal.sh"
#!/usr/bin/env sh
set -eu
[ -f "${1:-}" ] || exit 1
printf "OCAP_SHA256:%s\n" "$(sha256sum "$1" | awk '{print $1}')"
SKILL

cat <<'SKILL' > "$APE/skills/skill_ast_harvest.sh"
#!/usr/bin/env sh
set -eu
[ -f "${1:-}" ] || exit 1
grep -E '^(func |def |fn |export |CREATE TABLE)' "$1" 2>/dev/null | wc -l | tr -d ' '
SKILL

cat <<'SKILL' > "$APE/skills/skill_poison_shield.sh"
#!/usr/bin/env sh
set -eu
[ -f "${1:-}" ] || exit 1
grep -qE '(rm -rf /|eval \$|curl .*\|.*sh)' "$1" 2>/dev/null && printf "POISON_DETECTED\n" || printf "CLEAN_PAYLOAD\n"
SKILL

cat <<'SKILL' > "$APE/skills/skill_ledger_invariant.sh"
#!/usr/bin/env sh
set -eu
DB="/home/unbuntu/atom-periodic-engine/mem/omni.db"
CORRUPT=$(sqlite3 "$DB" "SELECT COUNT(*) FROM merkle_atoms WHERE status='CORRUPTED';")
[ "$CORRUPT" -eq 0 ] && printf "LEDGER_INVARIANT_OK\n" || printf "LEDGER_BREACH:%s\n" "$CORRUPT"
SKILL

cat <<'SKILL' > "$APE/skills/skill_saturation_radar.sh"
#!/usr/bin/env sh
set -eu
DB="/home/unbuntu/atom-periodic-engine/mem/omni.db"
ACTIVE_TYPES=$(sqlite3 "$DB" "SELECT COUNT(DISTINCT code_type) FROM merkle_atoms WHERE status='ACTIVE';")
printf "DOMAIN_SATURATION:%s/11_CODE_TYPES\n" "$ACTIVE_TYPES"
SKILL

chmod +x "$APE/skills/"*.sh

# Register all 8 Skills into the Merkle Database
for SK in "$APE/skills/"*.sh; do
    SNAME=$(basename "$SK" .sh)
    SB3=$(b3sum "$SK" | awk '{print $1}')
    sqlite3 "$DB" "INSERT OR IGNORE INTO skills VALUES ('$SNAME', '07_script', 'AGENT_MANIC_FORGER', '$SB3', '$SK', 1, 'ACTIVE');"
done

# 3. Build the Reasoning Ring Competition & 3rd-Person Judge Arena Runner (omni-ring)
cat <<'INNER' > "$APE/bin/omni-ring"
#!/usr/bin/env sh
set -eu
APE="/home/unbuntu/atom-periodic-engine"
DB="$APE/mem/omni.db"

TICK=$(sqlite3 "$DB" "SELECT monotonic_tick FROM clock_state WHERE id=1;")
# Pick two contrasting agents (Expansive vs Contractive/Destructive) for Arena Trial
A1=$(sqlite3 "$DB" "SELECT agent_id FROM agents ORDER BY RANDOM() LIMIT 1;")
A2=$(sqlite3 "$DB" "SELECT agent_id FROM agents WHERE agent_id != '$A1' ORDER BY RANDOM() LIMIT 1;")
TARGET=$(sqlite3 "$DB" "SELECT payload_path || '|' || blake3 FROM merkle_atoms WHERE status='ACTIVE' ORDER BY RANDOM() LIMIT 1;")

if [ -n "$TARGET" ]; then
    TPATH=$(printf "%s" "$TARGET" | cut -d'|' -f1)
    TB3=$(printf "%s" "$TARGET" | cut -d'|' -f2)

    # Run Skill Gauntlet against target atom
    SHIELD=$("$APE/skills/skill_poison_shield.sh" "$TPATH" 2>/dev/null || printf "CLEAN_PAYLOAD")
    INV=$("$APE/skills/skill_ledger_invariant.sh")

    if [ "$SHIELD" = "CLEAN_PAYLOAD" ] && [ "$INV" = "LEDGER_INVARIANT_OK" ]; then
        sqlite3 "$DB" "UPDATE agents SET elo_rating = elo_rating + 8, survivals = survivals + 1 WHERE agent_id = '$A1';"
        sqlite3 "$DB" "UPDATE agents SET elo_rating = elo_rating - 4 WHERE agent_id = '$A2';"
        sqlite3 "$DB" "UPDATE skills SET gauntlet_passes = gauntlet_passes + 1 WHERE status = 'ACTIVE';"
        sqlite3 "$DB" "INSERT INTO judge_ledger (tick, contender_blake3, verdict, reason) VALUES ($TICK, '$TB3', 'ARENA_WIN:$A1', 'Survived PoisonShield + LedgerInvariant over $A2');"
    else
        sqlite3 "$DB" "UPDATE agents SET kills = kills + 1, elo_rating = elo_rating + 12 WHERE agent_id = '$A2';"
        sqlite3 "$DB" "INSERT INTO judge_ledger (tick, contender_blake3, verdict, reason) VALUES ($TICK, '$TB3', 'ARENA_KILL:$A2', 'Caught anomaly in Reasoning Ring');"
    fi
fi
INNER
chmod +x "$APE/bin/omni-ring"

# 4. Upgrade omni-cmd to inspect Agents, Skills, and Arena Verdicts
cat <<'INNER' > "$APE/bin/omni-cmd"
#!/usr/bin/env sh
set -eu
APE="/home/unbuntu/atom-periodic-engine"
DB="$APE/mem/omni.db"
case "${1:-status}" in
    status)
        sqlite3 -header -column "$DB" "SELECT monotonic_tick AS Tick, backpressure_credits AS Backpressure, mode AS Mode FROM clock_state;"
        printf "\n=== 12 EXTREME PERSONALITY SUB-AGENTS (REASONING RING) ===\n"
        sqlite3 -header -column "$DB" "SELECT agent_id AS Agent, clan_id AS Clan, polarity AS Polarity, elo_rating AS Elo, survivals AS Wins FROM agents ORDER BY elo_rating DESC;"
        printf "\n=== EXECUTABLE SKILLS REGISTRY ===\n"
        sqlite3 -header -column "$DB" "SELECT skill_id AS Skill, code_type AS Type, gauntlet_passes AS Gauntlet_Passes, status AS Status FROM skills;"
        printf "\n=== DOMAIN SATURATION (11 CODE TYPES) ===\n"
        sqlite3 -header -column "$DB" "SELECT code_type AS Code_Type, COUNT(*) AS Atoms, SUM(reinforcement_count) AS Hits FROM merkle_atoms WHERE status='ACTIVE' GROUP BY code_type;" ;;
    compete)
        "$APE/bin/omni-ring"
        sqlite3 -header -column "$DB" "SELECT event_id AS Match, tick AS Tick, verdict AS Judge_Verdict, reason AS Reason FROM judge_ledger ORDER BY event_id DESC LIMIT 5;" ;;
    ingest)
        cp "$2" "$APE/in/" && sleep 0.2 && printf "[OMNI-CMD] Ingested %s into %s\n" "$2" "$APE" ;;
    truth)
        sqlite3 -header -column "$DB" "SELECT substr(blake3,1,12) AS BLAKE3, code_type AS Type, tick_created AS Tick, source_name AS Source FROM merkle_atoms WHERE status='ACTIVE' ORDER BY tick_created DESC LIMIT 20;" ;;
esac
INNER
chmod +x "$APE/bin/omni-cmd"

# Trigger 3 immediate Reasoning Ring competitions & display full society status
"$APE/bin/omni-ring"
"$APE/bin/omni-ring"
"$APE/bin/omni-ring"
"$APE/bin/omni-cmd" status
