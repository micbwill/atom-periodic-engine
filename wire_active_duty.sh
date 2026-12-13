#!/usr/bin/env sh
set -eu
APE="/home/unbuntu/atom-periodic-engine"
DB="$APE/mem/omni.db"

# 1. Create Automated Skill Minting Engine (omni-mint) triggered on Active Duty Ticks
cat <<'INNER' > "$APE/bin/omni-mint"
#!/usr/bin/env sh
set -eu
APE="/home/unbuntu/atom-periodic-engine"
DB="$APE/mem/omni.db"

TICK=$(sqlite3 "$DB" "SELECT monotonic_tick FROM clock_state WHERE id=1;")
# Detect any of the 11 Code Types currently at 0 active atoms (Saturation Gap)
for CTYPE in 01_silicon 02_daemon 03_wasm 04_policy 05_proof 06_chaos 07_script 08_query 09_neural 10_projection 11_crypto; do
    CNT=$(sqlite3 "$DB" "SELECT COUNT(*) FROM merkle_atoms WHERE code_type='$CTYPE' AND status='ACTIVE';")
    if [ "$CNT" -eq 0 ]; then
        SEED_FILE="$APE/in/seed_${CTYPE}.policy"
        printf "ACTIVE_DUTY_SEED | CODE_TYPE:%s | TICK:%s | INVARIANT:ZERO_BLOAT_DETERMINISTIC\n" "$CTYPE" "$TICK" > "$SEED_FILE"
        "$APE/bin/omni-ingest" "$SEED_FILE"
        sqlite3 "$DB" "INSERT INTO judge_ledger (tick, contender_blake3, verdict, reason) VALUES ($TICK, 'GAP_$CTYPE', 'ACTIVE_DUTY_MINT', 'Auto-seeded missing Code Type slot');"
        break
    fi
done
INNER
chmod +x "$APE/bin/omni-mint"

# 2. Upgrade omni-judge to Execute Active Duty Ticks (Gauntlet + Reasoning Ring + Auto-Mint)
cat <<'INNER' > "$APE/bin/omni-judge"
#!/usr/bin/env sh
set -eu
APE="/home/unbuntu/atom-periodic-engine"
DB="$APE/mem/omni.db"

while true; do
    BP=$(sqlite3 "$DB" "SELECT backpressure_credits FROM clock_state WHERE id=1;")
    LAST_HUMAN=$(sqlite3 "$DB" "SELECT last_human_epoch FROM clock_state WHERE id=1;")
    NOW_EPOCH=$(date +%s)
    IDLE_SEC=$((NOW_EPOCH - LAST_HUMAN))

    if [ "$BP" -gt 0 ]; then
        # Scale Active Duty Duty-Cycle based on Backpressure & Circadian Phase
        if [ "$BP" -gt 50 ]; then
            MODE="ACTIVE_DUTY_SURGE"
            SLEEP_SEC=1
        elif [ "$IDLE_SEC" -lt 300 ]; then
            MODE="ACTIVE_DUTY_FLOW"
            SLEEP_SEC=2
        else
            MODE="ACTIVE_DUTY_REM"
            SLEEP_SEC=4
        fi

        sqlite3 "$DB" "UPDATE clock_state SET monotonic_tick=monotonic_tick+1, backpressure_credits=backpressure_credits-1, mode='$MODE' WHERE id=1;"
        TICK=$(sqlite3 "$DB" "SELECT monotonic_tick FROM clock_state WHERE id=1;")

        # Step A: Continuous Gauntlet Bit-Rot & Hash Verification
        SAMPLE=$(sqlite3 "$DB" "SELECT blake3||'|'||payload_path||'|'||clan_owner FROM merkle_atoms WHERE status='ACTIVE' ORDER BY RANDOM() LIMIT 1;")
        if [ -n "$SAMPLE" ]; then
            EXP=$(printf "%s" "$SAMPLE" | cut -d'|' -f1)
            PTH=$(printf "%s" "$SAMPLE" | cut -d'|' -f2)
            CLN=$(printf "%s" "$SAMPLE" | cut -d'|' -f3)
            if [ -f "$PTH" ] && [ "$(b3sum "$PTH" | awk '{print $1}')" = "$EXP" ]; then
                sqlite3 "$DB" "UPDATE clans SET prestige=prestige+1, wins=wins+1 WHERE clan_id='$CLN';"
            else
                sqlite3 "$DB" "UPDATE merkle_atoms SET status='CORRUPTED' WHERE blake3='$EXP';"
                sqlite3 "$DB" "INSERT INTO judge_ledger (tick, contender_blake3, verdict, reason) VALUES ($TICK, '$EXP', 'GAUNTLET_QUARANTINE', 'Hash mismatch on Active Duty Tick');"
            fi
        fi

        # Step B: Every 2nd Active Duty Tick -> Fire Reasoning Ring Competition
        if [ $((TICK % 2)) -eq 0 ] && [ -x "$APE/bin/omni-ring" ]; then
            "$APE/bin/omni-ring"
        fi

        # Step C: Every 5th Active Duty Tick -> Auto-Fill Missing Periodic Table Slots
        if [ $((TICK % 5)) -eq 0 ] && [ -x "$APE/bin/omni-mint" ]; then
            "$APE/bin/omni-mint"
        fi

        sqlite3 -json "$DB" "SELECT * FROM clock_state;" > "$APE/out/mcp/clock.json"
        sqlite3 -json "$DB" "SELECT code_type, COUNT(*) AS atoms, SUM(reinforcement_count) AS hits FROM merkle_atoms WHERE status='ACTIVE' GROUP BY code_type;" > "$APE/out/mcp/saturation.json"
        sleep "$SLEEP_SEC"
    else
        sqlite3 "$DB" "UPDATE clock_state SET mode='IDLE_AWAKE' WHERE id=1;"
        sqlite3 -json "$DB" "SELECT * FROM clock_state;" > "$APE/out/mcp/clock.json"
        sleep 10
    fi
done
INNER
chmod +x "$APE/bin/omni-judge"

# 3. Restart Daemon & Inject Active Duty Surge Credits so the Build Self-Advances Now
systemctl --user restart omni-sense.service
sqlite3 "$DB" "UPDATE clock_state SET backpressure_credits = backpressure_credits + 30, mode = 'ACTIVE_DUTY_SURGE' WHERE id = 1;"
sleep 6
"$APE/bin/omni-cmd" status
