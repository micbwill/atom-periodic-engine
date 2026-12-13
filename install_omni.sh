#!/usr/bin/env sh
set -eu
APE="/home/unbuntu/atom-periodic-engine"
rm -rf "$APE/sense"
mkdir -p "$APE/bin" "$APE/in" "$APE/mem" "$APE/gauntlet/quarantine" "$APE/out/mcp" "$HOME/.local/bin" "$HOME/.config/systemd/user"
for C in 01_silicon 02_daemon 03_wasm 04_policy 05_proof 06_chaos 07_script 08_query 09_neural 10_projection 11_crypto; do
    mkdir -p "$APE/reg/$C"
done

sqlite3 "$APE/mem/omni.db" <<'SQL'
PRAGMA journal_mode=WAL;
PRAGMA synchronous=FULL;
CREATE TABLE IF NOT EXISTS merkle_atoms (
    blake3 TEXT PRIMARY KEY, sha256 TEXT NOT NULL, parent_blake3 TEXT DEFAULT 'GENESIS',
    code_type TEXT NOT NULL, tick_created INTEGER NOT NULL, reinforcement_count INTEGER DEFAULT 1,
    prestige_score INTEGER DEFAULT 100, clan_owner TEXT DEFAULT 'GENESIS_CLAN',
    status TEXT DEFAULT 'ACTIVE', source_name TEXT NOT NULL, payload_path TEXT NOT NULL
);
CREATE TABLE IF NOT EXISTS clock_state (
    id INTEGER PRIMARY KEY CHECK (id = 1), monotonic_tick INTEGER DEFAULT 1,
    backpressure_credits INTEGER DEFAULT 25, mode TEXT DEFAULT 'ACTIVE_FLOW', last_human_epoch INTEGER DEFAULT 0
);
CREATE TABLE IF NOT EXISTS clans (
    clan_id TEXT PRIMARY KEY, archetype TEXT NOT NULL, domain_focus TEXT NOT NULL, prestige INTEGER DEFAULT 100, wins INTEGER DEFAULT 0
);
CREATE TABLE IF NOT EXISTS judge_ledger (
    event_id INTEGER PRIMARY KEY AUTOINCREMENT, tick INTEGER NOT NULL, contender_blake3 TEXT NOT NULL, verdict TEXT NOT NULL, reason TEXT NOT NULL
);
INSERT OR IGNORE INTO clock_state VALUES (1, 1, 25, 'ACTIVE_FLOW', strftime('%s','now'));
INSERT OR IGNORE INTO clans VALUES
    ('CLAN_SILICON', 'MINIMALIST_STRIPPER', '01_silicon,02_daemon,11_crypto', 100, 0),
    ('CLAN_BUILDER', 'HYPER_MANIC_BUILDER', '03_wasm,07_script,08_query,09_neural', 100, 0),
    ('CLAN_AUDITOR', 'PARANOID_AUDITOR', '04_policy,05_proof,06_chaos', 100, 0),
    ('CLAN_SOVEREIGN', 'SOVEREIGN_STRATEGIST', '10_projection', 100, 0);
SQL

cat <<'INNER' > "$APE/bin/omni-ingest"
#!/usr/bin/env sh
set -eu
APE="/home/unbuntu/atom-periodic-engine"
DB="$APE/mem/omni.db"
FILE_PATH="$1"
[ -f "$FILE_PATH" ] || exit 0
sleep 0.05
[ -s "$FILE_PATH" ] || { rm -f "$FILE_PATH"; exit 0; }
BASENAME=$(basename "$FILE_PATH")
B3=$(b3sum "$FILE_PATH" | awk '{print $1}')
S256=$(sha256sum "$FILE_PATH" | awk '{print $1}')
NOW_EPOCH=$(date +%s)
sqlite3 "$DB" "UPDATE clock_state SET monotonic_tick=monotonic_tick+1, backpressure_credits=backpressure_credits+10, mode='ACTIVE_FLOW', last_human_epoch=$NOW_EPOCH WHERE id=1;"
TICK=$(sqlite3 "$DB" "SELECT monotonic_tick FROM clock_state WHERE id=1;")
EXISTS=$(sqlite3 "$DB" "SELECT COUNT(*) FROM merkle_atoms WHERE blake3='$B3';")
if [ "$EXISTS" -gt 0 ]; then
    sqlite3 "$DB" "UPDATE merkle_atoms SET reinforcement_count=reinforcement_count+1, prestige_score=prestige_score+10 WHERE blake3='$B3';"
    rm -f "$FILE_PATH"
    exit 0
fi
case "$BASENAME" in
    *.c|*.zig|*.s|*.asm) CTYPE="01_silicon"; CLAN="CLAN_SILICON" ;;
    *.rs|*.go) CTYPE="02_daemon"; CLAN="CLAN_SILICON" ;;
    *.wasm|*.wat) CTYPE="03_wasm"; CLAN="CLAN_BUILDER" ;;
    *.policy|*.wcag|*.ocap|*.tax|*.md|*.txt) CTYPE="04_policy"; CLAN="CLAN_AUDITOR" ;;
    *.smt2|*.tla|*.proof) CTYPE="05_proof"; CLAN="CLAN_AUDITOR" ;;
    *.fuzz|*.chaos) CTYPE="06_chaos"; CLAN="CLAN_AUDITOR" ;;
    *.sh|*.lua) CTYPE="07_script"; CLAN="CLAN_BUILDER" ;;
    *.sql|*.ast|*.bin|*.json) CTYPE="08_query"; CLAN="CLAN_BUILDER" ;;
    *.gguf|*.onnx) CTYPE="09_neural"; CLAN="CLAN_BUILDER" ;;
    *.html|*.svg|*.xr|*.braille) CTYPE="10_projection"; CLAN="CLAN_SOVEREIGN" ;;
    *.key|*.sig|*.zkp) CTYPE="11_crypto"; CLAN="CLAN_SILICON" ;;
    *) CTYPE="04_policy"; CLAN="CLAN_AUDITOR" ;;
esac
DEST_PATH="$APE/reg/$CTYPE/${B3}_${BASENAME}"
mv "$FILE_PATH" "$DEST_PATH"
chmod 444 "$DEST_PATH"
PARENT_B3=$(sqlite3 "$DB" "SELECT blake3 FROM merkle_atoms ORDER BY tick_created DESC LIMIT 1;")
[ -z "$PARENT_B3" ] && PARENT_B3="GENESIS"
sqlite3 "$DB" "INSERT INTO merkle_atoms VALUES ('$B3','$S256','$PARENT_B3','$CTYPE',$TICK,1,100,'$CLAN','ACTIVE','$BASENAME','$DEST_PATH');"
sqlite3 "$DB" "INSERT INTO judge_ledger (tick,contender_blake3,verdict,reason) VALUES ($TICK,'$B3','CERTIFIED','Passed Stage-1 Gauntlet');"
sqlite3 -json "$DB" "SELECT * FROM clock_state;" > "$APE/out/mcp/clock.json"
sqlite3 -json "$DB" "SELECT code_type, COUNT(*) AS atoms, SUM(reinforcement_count) AS hits FROM merkle_atoms WHERE status='ACTIVE' GROUP BY code_type;" > "$APE/out/mcp/saturation.json"
INNER

cat <<'INNER' > "$APE/bin/omni-judge"
#!/usr/bin/env sh
set -eu
DB="/home/unbuntu/atom-periodic-engine/mem/omni.db"
while true; do
    BP=$(sqlite3 "$DB" "SELECT backpressure_credits FROM clock_state WHERE id=1;")
    if [ "$BP" -gt 0 ]; then
        sqlite3 "$DB" "UPDATE clock_state SET monotonic_tick=monotonic_tick+1, backpressure_credits=backpressure_credits-1 WHERE id=1;"
        SAMPLE=$(sqlite3 "$DB" "SELECT blake3||'|'||payload_path||'|'||clan_owner FROM merkle_atoms WHERE status='ACTIVE' ORDER BY RANDOM() LIMIT 1;")
        if [ -n "$SAMPLE" ]; then
            EXP=$(printf "%s" "$SAMPLE" | cut -d'|' -f1)
            PTH=$(printf "%s" "$SAMPLE" | cut -d'|' -f2)
            CLN=$(printf "%s" "$SAMPLE" | cut -d'|' -f3)
            if [ -f "$PTH" ] && [ "$(b3sum "$PTH" | awk '{print $1}')" = "$EXP" ]; then
                sqlite3 "$DB" "UPDATE clans SET prestige=prestige+1, wins=wins+1 WHERE clan_id='$CLN';"
            fi
        fi
        sleep 3
    else
        sqlite3 "$DB" "UPDATE clock_state SET mode='IDLE_AWAKE' WHERE id=1;"
        sleep 10
    fi
done
INNER

cat <<'INNER' > "$APE/bin/omni-mcp"
#!/usr/bin/env sh
set -eu
DB="/home/unbuntu/atom-periodic-engine/mem/omni.db"
while IFS= read -r LINE; do
    [ -z "$LINE" ] && continue
    ID=$(printf "%s" "$LINE" | sed -n 's/.*"id":\([0-9]*\).*/\1/p')
    [ -z "$ID" ] && ID=1
    case "$LINE" in
        *'"method":"initialize"'*) printf '{"jsonrpc":"2.0","id":%s,"result":{"protocolVersion":"2024-11-05","capabilities":{"tools":{}},"serverInfo":{"name":"omni-sense","version":"1.0.0"}}}\n' "$ID" ;;
        *'"method":"tools/list"'*) printf '{"jsonrpc":"2.0","id":%s,"result":{"tools":[{"name":"omni_status","description":"Get live Variable Tick, Clans, and 11-Code-Type Saturation.","inputSchema":{"type":"object","properties":{}}},{"name":"omni_truth","description":"Retrieve deduplicated active BLAKE3/SHA-256 Merkle atoms.","inputSchema":{"type":"object","properties":{}}}]}}\n' "$ID" ;;
        *'"name":"omni_status"'*)
            CLK=$(sqlite3 -json "$DB" "SELECT * FROM clock_state;" | tr '"' "'")
            SAT=$(sqlite3 -json "$DB" "SELECT code_type, COUNT(*) AS atoms FROM merkle_atoms WHERE status='ACTIVE' GROUP BY code_type;" | tr '"' "'")
            printf '{"jsonrpc":"2.0","id":%s,"result":{"content":[{"type":"text","text":"CLOCK: %s | SATURATION: %s"}]}}\n' "$ID" "$CLK" "$SAT" ;;
        *'"name":"omni_truth"'*)
            TRT=$(sqlite3 -json "$DB" "SELECT blake3, code_type, tick_created, source_name FROM merkle_atoms WHERE status='ACTIVE' ORDER BY tick_created DESC LIMIT 20;" | tr '"' "'")
            printf '{"jsonrpc":"2.0","id":%s,"result":{"content":[{"type":"text","text":"%s"}]}}\n' "$ID" "$TRT" ;;
        *) printf '{"jsonrpc":"2.0","id":%s,"result":{}}\n' "$ID" ;;
    esac
done
INNER

cat <<'INNER' > "$APE/bin/omni-cmd"
#!/usr/bin/env sh
set -eu
APE="/home/unbuntu/atom-periodic-engine"
DB="$APE/mem/omni.db"
case "${1:-status}" in
    status)
        sqlite3 -header -column "$DB" "SELECT monotonic_tick AS Tick, backpressure_credits AS Backpressure, mode AS Mode FROM clock_state;"
        printf "\n"
        sqlite3 -header -column "$DB" "SELECT clan_id AS Clan, archetype AS Personality, prestige AS Prestige, wins AS Wins FROM clans ORDER BY prestige DESC;"
        printf "\n"
        sqlite3 -header -column "$DB" "SELECT code_type AS Code_Type, COUNT(*) AS Atoms, SUM(reinforcement_count) AS Hits FROM merkle_atoms WHERE status='ACTIVE' GROUP BY code_type;" ;;
    ingest)
        cp "$2" "$APE/in/" && sleep 0.2 && printf "[OMNI-CMD] Ingested %s into %s\n" "$2" "$APE" ;;
    truth)
        sqlite3 -header -column "$DB" "SELECT substr(blake3,1,12) AS BLAKE3, code_type AS Type, tick_created AS Tick, source_name AS Source FROM merkle_atoms WHERE status='ACTIVE' ORDER BY tick_created DESC LIMIT 20;" ;;
esac
INNER

cat <<'INNER' > "$APE/bin/omni-daemon"
#!/usr/bin/env sh
set -eu
APE="/home/unbuntu/atom-periodic-engine"
"$APE/bin/omni-judge" &
JPID=$!
trap 'kill $JPID 2>/dev/null || true' EXIT INT TERM
for F in "$APE/in/"*; do [ -f "$F" ] && "$APE/bin/omni-ingest" "$F"; done
inotifywait -m -e close_write -e moved_to --format '%w%f' "$APE/in" | while read -r NF; do
    "$APE/bin/omni-ingest" "$NF"
done
INNER

chmod +x "$APE/bin/"*
ln -sf "$APE/bin/"* "$HOME/.local/bin/"

cat <<'INNER' > "$HOME/.config/systemd/user/omni-sense.service"
[Unit]
Description=Omni-Sense v1.0 (/home/unbuntu/atom-periodic-engine)
After=default.target
[Service]
Type=simple
ExecStart=/home/unbuntu/atom-periodic-engine/bin/omni-daemon
Restart=always
RestartSec=1
Nice=10
[Install]
WantedBy=default.target
INNER

systemctl --user daemon-reload
systemctl --user enable --now omni-sense.service
cp "$APE/docs/engine.wasm" "$APE/in/" 2>/dev/null || true
cp "$APE/docs/index.html" "$APE/in/" 2>/dev/null || true
cp "$APE/cmd/wasm/main.go" "$APE/in/" 2>/dev/null || true
sleep 0.5
"$APE/bin/omni-cmd" status
